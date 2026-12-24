package mensageria

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
)

type evento struct{ tipo, corpo string }

type pendentesEmMemoria struct {
	sync.Mutex
	eventos []evento
}

func (p *pendentesEmMemoria) Publicar(_ context.Context, limite int, publicar func(string, []byte) error) (int, error) {
	p.Lock()
	defer p.Unlock()
	total := 0
	for total < limite && len(p.eventos) > 0 {
		if err := publicar(p.eventos[0].tipo, []byte(p.eventos[0].corpo)); err != nil {
			return total, err
		}
		p.eventos = p.eventos[1:]
		total++
	}
	return total, nil
}

func (p *pendentesEmMemoria) acrescentar(e evento) {
	p.Lock()
	defer p.Unlock()
	p.eventos = append(p.eventos, e)
}

func (p *pendentesEmMemoria) restantes() int {
	p.Lock()
	defer p.Unlock()
	return len(p.eventos)
}

func iniciar(t *testing.T, url string, pendentes Pendentes, intervalo time.Duration) *Publicador {
	t.Helper()
	publicador := NovoPublicador(url, pendentes, intervalo, slog.New(slog.DiscardHandler))
	ctx, cancelar := context.WithCancel(t.Context())
	fim := make(chan struct{})
	go func() {
		defer close(fim)
		publicador.Executar(ctx)
	}()
	t.Cleanup(func() { cancelar(); <-fim })
	return publicador
}

func esperar(t *testing.T, descricao string, condicao func() bool) {
	t.Helper()
	for limite := time.Now().Add(10 * time.Second); time.Now().Before(limite); time.Sleep(10 * time.Millisecond) {
		if condicao() {
			return
		}
	}
	t.Fatalf("tempo esgotado: %s", descricao)
}

// filaDeTeste cria uma fila temporária ligada ao tipo de evento informado.
func filaDeTeste(t *testing.T, url, tipo string) <-chan amqp.Delivery {
	t.Helper()
	conexao, err := amqp.Dial(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conexao.Close() })
	canal, err := conexao.Channel()
	if err != nil {
		t.Fatal(err)
	}
	fila, err := canal.QueueDeclare("", false, true, true, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := canal.QueueBind(fila.Name, tipo, exchange, false, nil); err != nil {
		t.Fatal(err)
	}
	mensagens, err := canal.Consume(fila.Name, "", true, true, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	return mensagens
}

func TestPublicadorEntregaAssimQueEAvisado(t *testing.T) {
	url := ambienteteste.Variavel(t, "TESTE_RABBITMQ_URL")
	mensagens := filaDeTeste(t, url, "teste.aviso")
	pendentes := &pendentesEmMemoria{}
	publicador := iniciar(t, url, pendentes, time.Hour) // o intervalo não vai ajudar

	pendentes.acrescentar(evento{"teste.aviso", `{"n":1}`})
	publicador.Avisar()

	select {
	case mensagem := <-mensagens:
		if string(mensagem.Body) != `{"n":1}` || mensagem.DeliveryMode != amqp.Persistent {
			t.Errorf("mensagem inesperada: %s", mensagem.Body)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a mensagem não chegou")
	}
	esperar(t, "evento apagado", func() bool { return pendentes.restantes() == 0 })
}

func TestPublicadorNaoPerdeEventoSemFilaDeDestino(t *testing.T) {
	url := ambienteteste.Variavel(t, "TESTE_RABBITMQ_URL")
	pendentes := &pendentesEmMemoria{eventos: []evento{{"teste.sem_fila", "{}"}}}
	iniciar(t, url, pendentes, 50*time.Millisecond)

	time.Sleep(300 * time.Millisecond)
	if pendentes.restantes() != 1 {
		t.Fatal("o evento deveria continuar pendente")
	}
	mensagens := filaDeTeste(t, url, "teste.sem_fila")
	select {
	case <-mensagens:
	case <-time.After(10 * time.Second):
		t.Fatal("o evento deveria ser publicado quando a fila surgisse")
	}
}

func TestPublicadorEsperaOServidorVoltar(t *testing.T) {
	pendentes := &pendentesEmMemoria{eventos: []evento{{"teste.fora", "{}"}}}
	iniciar(t, "amqp://127.0.0.1:1/", pendentes, 20*time.Millisecond)
	time.Sleep(100 * time.Millisecond)
	if pendentes.restantes() != 1 {
		t.Error("o evento deveria continuar pendente com o RabbitMQ fora do ar")
	}
}
