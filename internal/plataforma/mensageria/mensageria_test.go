package mensageria

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/registro"
)

const prazo = 10 * time.Second

// novaFila cria uma fila como as do projeto, com limite de duas novas tentativas, e
// devolve o nome dela, que também é o tipo de evento que ela recebe.
func novaFila(t *testing.T) (url, nome string, canal *amqp.Channel) {
	t.Helper()
	url, nome = ambienteteste.Variavel(t, "TESTE_RABBITMQ_URL"), "teste."+uuid.New().String()
	conexao, canal, err := abrir(url)
	if err != nil {
		t.Fatal(err)
	}
	_, err = canal.QueueDeclare(nome, true, false, false, false, amqp.Table{"x-queue-type": "quorum", "x-delivery-limit": 2})
	if err == nil {
		err = canal.QueueBind(nome, nome, Exchange, false, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = canal.QueueDelete(nome, false, false, false)
		_ = conexao.Close()
	})
	return url, nome, canal
}

func publicar(t *testing.T, url, tipo string, corpos ...string) {
	t.Helper()
	publicador := NovoPublicador(url)
	defer publicador.Fechar()
	for _, corpo := range corpos {
		if err := publicador.Publicar(t.Context(), tipo, []byte(corpo)); err != nil {
			t.Fatal(err)
		}
	}
}

// consumir inicia o consumidor e devolve a função que o encerra e espera o fim.
func consumir(t *testing.T, url, fila string, simultaneos int, tratar func(context.Context, string, []byte) error) (encerrar func()) {
	t.Helper()
	consumidor := &Consumidor{
		URL: url, Fila: fila, Simultaneos: simultaneos, Tratar: tratar,
		PrazoParaTerminar: prazo, Log: slog.New(slog.DiscardHandler), esperaMinima: 10 * time.Millisecond,
	}
	ctx, cancelar := context.WithCancel(t.Context())
	fim := make(chan struct{})
	go func() {
		defer close(fim)
		consumidor.Executar(ctx)
	}()
	encerrar = sync.OnceFunc(func() { cancelar(); <-fim })
	t.Cleanup(encerrar)
	return encerrar
}

func aguardar(t *testing.T, descricao string, condicao func() bool) {
	t.Helper()
	for limite := time.Now().Add(prazo); time.Now().Before(limite); time.Sleep(10 * time.Millisecond) {
		if condicao() {
			return
		}
	}
	t.Fatalf("tempo esgotado: %s", descricao)
}

func naFila(t *testing.T, canal *amqp.Channel, fila string) int {
	t.Helper()
	estado, err := canal.QueueDeclarePassive(fila, true, false, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	return estado.Messages
}

func TestPublicarFalhaSemFilaDeDestinoESeRecupera(t *testing.T) {
	url, fila, canal := novaFila(t)
	publicador := NovoPublicador(url)
	defer publicador.Fechar()

	if err := publicador.Publicar(t.Context(), "teste.sem_fila", nil); err == nil {
		t.Error("esperava erro sem fila de destino")
	}
	if err := publicador.Publicar(t.Context(), fila, []byte("a")); err != nil {
		t.Errorf("a falha anterior não deveria afetar este evento: %v", err)
	}
	mensagem, existe, err := canal.Get(fila, true)
	if err != nil || !existe || mensagem.DeliveryMode != amqp.Persistent {
		t.Errorf("a mensagem deveria estar na fila e ser persistente (%v, %v)", existe, err)
	}
	if err := NovoPublicador("amqp://127.0.0.1:1/").Publicar(t.Context(), fila, nil); err == nil {
		t.Error("esperava erro com o RabbitMQ fora do ar")
	}
}

func TestConsumidorTrataVariasMensagensAoMesmoTempo(t *testing.T) {
	url, fila, _ := novaFila(t)
	publicar(t, url, fila, "a", "b", "c")
	var ativos, maximo, total atomic.Int32
	liberar := make(chan struct{})
	consumir(t, url, fila, 2, func(context.Context, string, []byte) error {
		if agora := ativos.Add(1); agora > maximo.Load() {
			maximo.Store(agora)
		}
		<-liberar
		ativos.Add(-1)
		total.Add(1)
		return nil
	})
	aguardar(t, "duas mensagens juntas", func() bool { return ativos.Load() == 2 })
	time.Sleep(100 * time.Millisecond) // tempo para uma terceira aparecer, se o limite falhasse
	close(liberar)
	aguardar(t, "todas tratadas", func() bool { return total.Load() == 3 })
	if maximo.Load() != 2 {
		t.Errorf("esperava no máximo 2 simultâneas, houve %d", maximo.Load())
	}
}

func TestConsumidorSoContaFalhasDaPropriaMensagem(t *testing.T) {
	url, fila, _ := novaFila(t)
	var trava sync.Mutex
	vezes := map[string]int{}
	contar := func(corpo string) int {
		trava.Lock()
		defer trava.Unlock()
		return vezes[corpo]
	}
	consumir(t, url, fila, 2, func(_ context.Context, _ string, corpo []byte) error {
		trava.Lock()
		defer trava.Unlock()
		vezes[string(corpo)]++
		if string(corpo) == "defeituosa" {
			return errors.New("falha dela")
		}
		if vezes[string(corpo)] < 6 {
			return ErrIndisponivel
		}
		return nil
	})
	publicar(t, url, fila, "defeituosa", "azarada")

	aguardar(t, "a dependência voltar", func() bool { return contar("azarada") == 6 })
	aguardar(t, "as tentativas acabarem", func() bool { return contar("defeituosa") == 3 })
	time.Sleep(200 * time.Millisecond)
	if n := contar("defeituosa"); n != 3 {
		t.Errorf("esperava a primeira entrega e duas tentativas, houve %d", n)
	}
}

func TestTratarIdentificaOVideoNosLogs(t *testing.T) {
	var saida bytes.Buffer
	log := registro.Novo(&saida, "teste")
	c := &Consumidor{Log: log, Tratar: func(ctx context.Context, _ string, _ []byte) error {
		log.InfoContext(ctx, "tratando")
		return errors.New("falhou")
	}}
	// Sem conexão, a resposta também falha: são três linhas, todas do mesmo vídeo.
	c.tratar(t.Context(), t.Context(), amqp.Delivery{Body: []byte(`{"video_id":"v1"}`)})
	if linhas, com := strings.Count(saida.String(), "\n"), strings.Count(saida.String(), `"video_id":"v1"`); linhas != 3 || com != 3 {
		t.Errorf("esperava 3 linhas com o vídeo, recebeu:\n%s", saida.String())
	}
}

func TestConsumidorTerminaOQueEstaEmAndamentoAoEncerrar(t *testing.T) {
	url, fila, canal := novaFila(t)
	publicar(t, url, fila, "em andamento", "esperando")
	iniciou, terminou := make(chan struct{}), atomic.Bool{}
	encerrar := consumir(t, url, fila, 1, func(ctx context.Context, _ string, _ []byte) error {
		close(iniciou)
		time.Sleep(300 * time.Millisecond)
		terminou.Store(ctx.Err() == nil)
		return nil
	})
	<-iniciou
	encerrar()
	if !terminou.Load() {
		t.Error("o trabalho em andamento deveria terminar")
	}
	aguardar(t, "a outra mensagem continuar na fila", func() bool { return naFila(t, canal, fila) == 1 })
}

func TestConsumidorVoltaDepoisDePerderAConexao(t *testing.T) {
	url, fila, _ := novaFila(t)
	var vezes atomic.Int32
	interrompida := make(chan struct{})
	consumidor := &Consumidor{
		URL: url, Fila: fila, Simultaneos: 1, Log: slog.New(slog.DiscardHandler), esperaMinima: 10 * time.Millisecond,
	}
	outroCanal := make(chan struct{})
	consumidor.Tratar = func(ctx context.Context, _ string, _ []byte) error {
		if vezes.Add(1) == 1 {
			close(outroCanal)
			<-ctx.Done() // só acontece se o consumidor perceber a queda
			close(interrompida)
			return ctx.Err()
		}
		return nil
	}
	ctx, cancelar := context.WithCancel(t.Context())
	fim := make(chan struct{})
	go func() { defer close(fim); consumidor.Executar(ctx) }()
	defer func() { cancelar(); <-fim }()

	publicar(t, url, fila, "a")
	<-outroCanal
	// Apagar a fila encerra o consumo, como faria uma queda do servidor.
	_, canal, err := abrir(url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := canal.QueueDelete(fila, false, false, false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-interrompida:
	case <-time.After(prazo):
		t.Fatal("o trabalho deveria ser interrompido")
	}
	if _, err := canal.QueueDeclare(fila, true, false, false, false, amqp.Table{"x-queue-type": "quorum", "x-delivery-limit": 2}); err != nil {
		t.Fatal(err)
	}
	if err := canal.QueueBind(fila, fila, Exchange, false, nil); err != nil {
		t.Fatal(err)
	}
	publicar(t, url, fila, "b")
	aguardar(t, "consumo retomado", func() bool { return vezes.Load() == 2 })
}

func TestEsperaDobraAteOMaximo(t *testing.T) {
	c := Consumidor{esperaMinima: esperaMinima}
	for falhas, esperado := range map[int]time.Duration{0: 2 * time.Second, 1: 4 * time.Second, 3: 16 * time.Second, 5: time.Minute, 100: time.Minute} {
		if obtido := c.espera(falhas); obtido != esperado {
			t.Errorf("%d falhas: esperava %s, recebeu %s", falhas, esperado, obtido)
		}
	}
}
