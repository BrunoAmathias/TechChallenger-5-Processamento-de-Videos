package servico

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
)

func TestExecutarRecusaConfiguracaoIncompleta(t *testing.T) {
	t.Setenv("BANCO_URL", "")
	t.Setenv("ENDERECO_METRICAS", "127.0.0.1:0")
	err := Executar(t.Context(), slog.New(slog.DiscardHandler), func(_ context.Context, _ *slog.Logger, cfg *config.Leitor) (Partes, error) {
		cfg.Obrigatoria("BANCO_URL")
		return Partes{}, cfg.Erro()
	})
	if err == nil || !strings.Contains(err.Error(), "BANCO_URL") {
		t.Errorf("esperava erro citando BANCO_URL, recebeu %v", err)
	}
}

func TestExecutarEncerraSemErroQuandoCancelado(t *testing.T) {
	t.Setenv("ENDERECO_METRICAS", "127.0.0.1:0")
	t.Setenv("ENDERECO_HTTP", "127.0.0.1:0")
	ctx, cancelar := context.WithCancel(t.Context())
	err := Executar(ctx, slog.New(slog.DiscardHandler), func(context.Context, *slog.Logger, *config.Leitor) (Partes, error) {
		cancelar()
		return Partes{}, nil
	})
	// O cancelamento pode chegar antes ou depois de abrir a porta.
	if err != nil && !strings.Contains(err.Error(), "canceled") {
		t.Errorf("não esperava erro, recebeu %v", err)
	}
}

func TestExecutarAtendeAsRotasELiberaOsRecursos(t *testing.T) {
	ouvinte, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	endereco := ouvinte.Addr().String()
	_ = ouvinte.Close()
	t.Setenv("ENDERECO_METRICAS", "127.0.0.1:0")
	t.Setenv("ENDERECO_HTTP", endereco)

	ctx, cancelar := context.WithCancel(t.Context())
	encerrou := false
	fim := make(chan error, 1)
	go func() {
		fim <- Executar(ctx, slog.New(slog.DiscardHandler), func(context.Context, *slog.Logger, *config.Leitor) (Partes, error) {
			return Partes{
				Rotas: func(mux *http.ServeMux) {
					mux.HandleFunc("GET /ola", func(http.ResponseWriter, *http.Request) {})
				},
				Encerrar: func() { encerrou = true },
			}, nil
		})
	}()

	var resposta *http.Response
	for range 50 {
		if resposta, err = http.Get("http://" + endereco + "/ola"); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("o serviço não respondeu: %v", err)
	}
	_ = resposta.Body.Close()
	if resposta.StatusCode != http.StatusOK {
		t.Errorf("esperava 200, recebeu %d", resposta.StatusCode)
	}

	cancelar()
	if err := <-fim; err != nil {
		t.Errorf("não esperava erro ao encerrar: %v", err)
	}
	if !encerrou {
		t.Error("os recursos deveriam ser liberados")
	}
}
