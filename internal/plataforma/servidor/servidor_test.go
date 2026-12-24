package servidor

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestExecutarConcluiRequisicaoEmAndamentoAoEncerrar(t *testing.T) {
	ouvinte, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	iniciou, liberar := make(chan struct{}), make(chan struct{})
	rotas := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(iniciou)
		<-liberar
		_, _ = io.WriteString(w, "concluída")
	})

	ctx, cancelar := context.WithCancel(t.Context())
	fim := make(chan error, 1)
	go func() { fim <- Executar(ctx, slog.New(slog.DiscardHandler), ouvinte, rotas, 10*time.Second) }()

	corpo := make(chan string, 1)
	go func() {
		resposta, err := http.Get("http://" + ouvinte.Addr().String())
		if err != nil {
			corpo <- err.Error()
			return
		}
		defer resposta.Body.Close() //nolint:errcheck // teste
		conteudo, _ := io.ReadAll(resposta.Body)
		corpo <- string(conteudo)
	}()

	<-iniciou
	cancelar()
	select {
	case err := <-fim:
		t.Fatalf("encerrou antes de concluir a requisição: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(liberar)

	if got := <-corpo; got != "concluída" {
		t.Errorf("a requisição em andamento foi perdida: %q", got)
	}
	if err := <-fim; err != nil {
		t.Errorf("não esperava erro no encerramento: %v", err)
	}
}

func TestExecutarInformaFalhaDoServidor(t *testing.T) {
	ouvinte, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = ouvinte.Close()
	if err := Executar(t.Context(), slog.New(slog.DiscardHandler), ouvinte, http.NotFoundHandler(), time.Second); err == nil {
		t.Error("esperava erro com o ouvinte fechado")
	}
}
