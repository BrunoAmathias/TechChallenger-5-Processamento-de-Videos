// Package mensageria publica no RabbitMQ os eventos gravados no banco.
package mensageria

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	exchange         = "fiapx.videos"
	tamanhoDoLote    = 50
	tempoDeConexao   = 5 * time.Second
	tempoDeConfirmar = 10 * time.Second
)

// Pendentes entrega os eventos ainda não publicados e apaga os que forem aceitos.
type Pendentes interface {
	Publicar(ctx context.Context, limite int, publicar func(tipo string, corpo []byte) error) (int, error)
}

// Publicador leva os eventos do banco para o RabbitMQ. Enquanto a fila estiver fora do
// ar, os eventos continuam no banco e ele tenta de novo a cada intervalo.
type Publicador struct {
	url       string
	pendentes Pendentes
	intervalo time.Duration
	log       *slog.Logger
	aviso     chan struct{}

	conexao    *amqp.Connection
	canal      *amqp.Channel
	devolvidas chan amqp.Return
}

// NovoPublicador prepara o publicador, sem conectar.
func NovoPublicador(url string, pendentes Pendentes, intervalo time.Duration, log *slog.Logger) *Publicador {
	return &Publicador{url: url, pendentes: pendentes, intervalo: intervalo, log: log, aviso: make(chan struct{}, 1)}
}

// Avisar pede uma publicação imediata, sem esperar o intervalo. Não bloqueia.
func (p *Publicador) Avisar() {
	select {
	case p.aviso <- struct{}{}:
	default: // já há um aviso pendente, que incluirá este evento
	}
}

// Executar publica até o contexto ser cancelado.
func (p *Publicador) Executar(ctx context.Context) {
	defer p.desconectar()
	relogio := time.NewTicker(p.intervalo)
	defer relogio.Stop()

	falhando := false
	for {
		err := p.esvaziar(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			p.desconectar()
			if !falhando { // registra a mudança de estado, não cada tentativa
				p.log.Error("publicação interrompida, os eventos continuam no banco", "erro", err)
			}
		case falhando:
			p.log.Info("publicação retomada")
		}
		falhando = err != nil

		aviso := p.aviso
		if falhando {
			aviso = nil // espera o intervalo, para não insistir a cada envio
		}
		select {
		case <-ctx.Done():
			return
		case <-aviso:
		case <-relogio.C:
		}
	}
}

func (p *Publicador) esvaziar(ctx context.Context) error {
	for {
		publicados, err := p.pendentes.Publicar(ctx, tamanhoDoLote, func(tipo string, corpo []byte) error {
			return p.publicar(ctx, tipo, corpo)
		})
		if err != nil {
			return err
		}
		if publicados < tamanhoDoLote {
			return nil
		}
	}
}

// publicar só devolve nil quando o RabbitMQ confirma que guardou a mensagem em uma fila.
func (p *Publicador) publicar(ctx context.Context, tipo string, corpo []byte) error {
	if err := p.conectar(); err != nil {
		return err
	}
	ctx, cancelar := context.WithTimeout(ctx, tempoDeConfirmar)
	defer cancelar()

	const obrigatoria = true // sem fila de destino, o RabbitMQ devolve a mensagem
	confirmacao, err := p.canal.PublishWithDeferredConfirmWithContext(ctx, exchange, tipo, obrigatoria, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Type:         tipo,
		Timestamp:    time.Now(),
		Body:         corpo,
	})
	if err != nil {
		return fmt.Errorf("publicar %s: %w", tipo, err)
	}
	aceita, err := confirmacao.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("esperar a confirmação de %s: %w", tipo, err)
	}
	if !aceita {
		return fmt.Errorf("o RabbitMQ recusou %s", tipo)
	}
	select {
	case <-p.devolvidas: // a devolução sempre chega antes da confirmação
		return fmt.Errorf("nenhuma fila recebe %s", tipo)
	default:
		return nil
	}
}

func (p *Publicador) conectar() error {
	if p.canal != nil && !p.canal.IsClosed() {
		return nil
	}
	p.desconectar()
	conexao, err := amqp.DialConfig(p.url, amqp.Config{Dial: amqp.DefaultDial(tempoDeConexao)})
	if err != nil {
		return fmt.Errorf("conectar ao RabbitMQ: %w", err)
	}
	canal, err := conexao.Channel()
	if err == nil {
		err = canal.Confirm(false)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("abrir canal no RabbitMQ: %w", err), conexao.Close())
	}
	p.conexao, p.canal = conexao, canal
	p.devolvidas = canal.NotifyReturn(make(chan amqp.Return, 1))
	return nil
}

func (p *Publicador) desconectar() {
	if p.conexao != nil {
		_ = p.conexao.Close() // pode já ter caído
	}
	p.conexao, p.canal = nil, nil
}
