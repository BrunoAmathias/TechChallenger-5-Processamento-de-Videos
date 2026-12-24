package mensageria

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/registro"
)

// ErrIndisponivel indica que o trabalho falhou porque uma dependência está fora do ar. A
// mensagem volta para a fila sem gastar uma das tentativas dela.
var ErrIndisponivel = errors.New("dependência indisponível")

const (
	esperaMinima = 2 * time.Second
	esperaMaxima = time.Minute
)

// Consumidor lê uma fila e confirma cada mensagem só depois que Tratar termina.
type Consumidor struct {
	URL  string
	Fila string
	// Simultaneos é quantas mensagens são tratadas ao mesmo tempo.
	Simultaneos int
	// Tratar devolve nil para confirmar a mensagem. Com qualquer erro, ela volta para a
	// fila. O limite de tentativas da fila só conta os erros que não são ErrIndisponivel.
	Tratar func(ctx context.Context, tipo string, corpo []byte) error
	// PrazoParaTerminar é quanto Executar espera, ao encerrar, pelo que está em andamento.
	PrazoParaTerminar time.Duration
	Log               *slog.Logger

	esperaMinima time.Duration // só os testes mudam
}

// Executar consome a fila até o contexto ser cancelado, reconectando quando preciso. Ao
// encerrar, deixa de receber mensagens e espera as que estão em andamento.
func (c *Consumidor) Executar(ctx context.Context) {
	if c.esperaMinima == 0 {
		c.esperaMinima = esperaMinima
	}
	for falhas := 0; ctx.Err() == nil; falhas++ {
		consumiu, err := c.consumir(ctx)
		if err == nil {
			return
		}
		if consumiu {
			falhas = 0
		}
		if falhas == 0 { // registra a queda, não cada tentativa de voltar
			c.Log.Error("consumo interrompido, tentando reconectar", "fila", c.Fila, "erro", err)
		}
		esperar(ctx, c.espera(falhas), nil)
	}
}

// consumir só devolve nil quando o contexto é cancelado.
func (c *Consumidor) consumir(ctx context.Context) (consumiu bool, err error) {
	conexao, canal, err := abrir(c.URL)
	if err != nil {
		return false, err
	}
	defer conexao.Close() //nolint:errcheck // pode já ter caído
	if err := canal.Qos(c.Simultaneos, 0, false); err != nil {
		return false, fmt.Errorf("limitar mensagens simultâneas: %w", err)
	}
	const nome = "consumidor" // vale só dentro deste canal
	entregas, err := canal.Consume(c.Fila, nome, false, false, false, false, nil)
	if err != nil {
		return false, fmt.Errorf("consumir %s: %w", c.Fila, err)
	}
	c.Log.Info("consumindo", "fila", c.Fila, "simultaneos", c.Simultaneos)

	// O trabalho continua por um tempo depois do pedido de encerramento, mas para na hora
	// se a conexão cair: nesse caso, a mensagem já foi entregue a outro.
	ctxTrabalho, interromper := context.WithCancel(context.WithoutCancel(ctx))
	defer interromper()
	var emAndamento sync.WaitGroup
	for {
		select {
		case entrega, aberta := <-entregas:
			if !aberta {
				interromper()
				emAndamento.Wait()
				return true, errors.New("o RabbitMQ encerrou o consumo")
			}
			emAndamento.Go(func() { c.tratar(ctx, ctxTrabalho, entrega) })
		case <-ctx.Done():
			// Os erros abaixo só indicam que a conexão caiu, e então as mensagens voltam
			// sozinhas para a fila.
			_ = canal.Cancel(nome, false)
			for entrega := range entregas { // recebidas, mas ainda não iniciadas
				_ = entrega.Nack(false, true)
			}
			relogio := time.AfterFunc(c.PrazoParaTerminar, interromper)
			defer relogio.Stop()
			emAndamento.Wait()
			return true, nil
		}
	}
}

func (c *Consumidor) tratar(ctx, ctxTrabalho context.Context, entrega amqp.Delivery) {
	ctxTrabalho = registro.ComVideo(ctxTrabalho, videoDe(entrega.Body))
	err := c.Tratar(ctxTrabalho, entrega.RoutingKey, entrega.Body)
	switch {
	case err == nil:
		err = entrega.Ack(false)
	case ctxTrabalho.Err() != nil:
		// Interrompida pelo encerramento, e não por um problema dela.
		err = entrega.Nack(false, true)
	default:
		anteriores, _ := entrega.Headers["x-acquired-count"].(int64)
		c.Log.WarnContext(ctxTrabalho, "mensagem volta para a fila", "fila", c.Fila, "entregas_anteriores", anteriores, "erro", err)
		esperar(ctx, c.espera(int(anteriores)), ctxTrabalho.Done())
		if errors.Is(err, ErrIndisponivel) {
			err = entrega.Nack(false, true)
		} else {
			// Nas filas quorum, só o reject conta para o limite de tentativas.
			err = entrega.Reject(true)
		}
	}
	if err != nil {
		c.Log.WarnContext(ctxTrabalho, "resposta não enviada, a mensagem será entregue de novo", "fila", c.Fila, "erro", err)
	}
}

// videoDe lê o identificador que todo evento leva, ou devolve vazio se não houver.
func videoDe(corpo []byte) string {
	var evento struct {
		VideoID string `json:"video_id"`
	}
	_ = json.Unmarshal(corpo, &evento) // quem trata a mensagem é que confere o conteúdo
	return evento.VideoID
}

// espera dobra a cada falha, até o máximo.
func (c *Consumidor) espera(falhas int) time.Duration {
	tempo := c.esperaMinima
	for range falhas {
		if tempo *= 2; tempo >= esperaMaxima {
			return esperaMaxima
		}
	}
	return tempo
}

func esperar(ctx context.Context, tempo time.Duration, interrompido <-chan struct{}) {
	select {
	case <-ctx.Done():
	case <-interrompido:
	case <-time.After(tempo):
	}
}
