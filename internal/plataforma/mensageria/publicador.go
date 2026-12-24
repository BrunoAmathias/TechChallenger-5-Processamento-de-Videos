// Package mensageria publica e consome eventos no RabbitMQ sem perder mensagens.
package mensageria

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Exchange recebe todos os eventos de vídeos.
const Exchange = "fiapx.videos"

const (
	tempoDeConexao   = 5 * time.Second
	tempoDeConfirmar = 10 * time.Second
)

// Publicador envia eventos e espera a confirmação de cada um. Conecta no primeiro uso e
// reconecta depois de uma falha. Pode ser usado por várias goroutines.
type Publicador struct {
	url string

	trava      sync.Mutex
	conexao    *amqp.Connection
	canal      *amqp.Channel
	devolvidas chan amqp.Return
}

// NovoPublicador prepara o publicador, sem conectar.
func NovoPublicador(url string) *Publicador { return &Publicador{url: url} }

// Publicar só devolve nil quando o RabbitMQ confirma que guardou o evento em uma fila.
func (p *Publicador) Publicar(ctx context.Context, tipo string, corpo []byte) error {
	p.trava.Lock()
	defer p.trava.Unlock()
	if err := p.publicar(ctx, tipo, corpo); err != nil {
		p.desconectar() // uma confirmação atrasada não pode valer para o próximo evento
		return fmt.Errorf("publicar %s: %w", tipo, err)
	}
	return nil
}

func (p *Publicador) publicar(ctx context.Context, tipo string, corpo []byte) error {
	if err := p.conectar(); err != nil {
		return err
	}
	ctx, cancelar := context.WithTimeout(ctx, tempoDeConfirmar)
	defer cancelar()

	const obrigatoria = true // sem fila de destino, o RabbitMQ devolve a mensagem
	confirmacao, err := p.canal.PublishWithDeferredConfirmWithContext(ctx, Exchange, tipo, obrigatoria, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Type:         tipo,
		Timestamp:    time.Now(),
		Body:         corpo,
	})
	if err != nil {
		return err
	}
	aceita, err := confirmacao.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("esperar a confirmação: %w", err)
	}
	if !aceita {
		return errors.New("o RabbitMQ recusou o evento")
	}
	select {
	case <-p.devolvidas: // a devolução sempre chega antes da confirmação
		return errors.New("nenhuma fila recebe este evento")
	default:
		return nil
	}
}

func (p *Publicador) conectar() error {
	if p.canal != nil && !p.canal.IsClosed() {
		return nil
	}
	p.desconectar()
	conexao, canal, err := abrir(p.url)
	if err != nil {
		return err
	}
	p.conexao, p.canal = conexao, canal
	p.devolvidas = canal.NotifyReturn(make(chan amqp.Return, 1))
	if err := canal.Confirm(false); err != nil {
		return fmt.Errorf("ativar confirmações: %w", err)
	}
	return nil
}

func (p *Publicador) desconectar() {
	if p.conexao != nil {
		_ = p.conexao.Close() // pode já ter caído
	}
	p.conexao, p.canal = nil, nil
}

// Fechar encerra a conexão.
func (p *Publicador) Fechar() {
	p.trava.Lock()
	defer p.trava.Unlock()
	p.desconectar()
}

func abrir(url string) (*amqp.Connection, *amqp.Channel, error) {
	conexao, err := amqp.DialConfig(url, amqp.Config{Dial: amqp.DefaultDial(tempoDeConexao)})
	if err != nil {
		return nil, nil, fmt.Errorf("conectar ao RabbitMQ: %w", err)
	}
	canal, err := conexao.Channel()
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("abrir canal no RabbitMQ: %w", err), conexao.Close())
	}
	return conexao, canal, nil
}
