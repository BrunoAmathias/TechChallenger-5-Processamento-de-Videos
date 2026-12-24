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
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
)

func TestExecutarRecusaConfiguracaoIncompleta(t *testing.T) {
	t.Setenv("BANCO_URL", "")
	err := Executar(t.Context(), slog.New(slog.DiscardHandler), func(cfg *config.Leitor) map[string]saude.Verificacao {
		cfg.Obrigatoria("BANCO_URL")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "BANCO_URL") {
		t.Errorf("esperava erro citando BANCO_URL, recebeu %v", err)
	}
}

func TestExecutarEncerraSemErroQuandoCancelado(t *testing.T) {
	t.Setenv("ENDERECO_HTTP", "127.0.0.1:0")
	ctx, cancelar := context.WithCancel(t.Context())
	err := Executar(ctx, slog.New(slog.DiscardHandler), func(*config.Leitor) map[string]saude.Verificacao {
		cancelar()
		return nil
	})
	// O cancelamento pode chegar antes ou depois de abrir a porta.
	if err != nil && !strings.Contains(err.Error(), "canceled") {
		t.Errorf("não esperava erro, recebeu %v", err)
	}
}

func TestExecutarAtendeAsVerificacoesDeSaude(t *testing.T) {
	ouvinte, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	endereco := ouvinte.Addr().String()
	_ = ouvinte.Close()
	t.Setenv("ENDERECO_HTTP", endereco)

	ctx, cancelar := context.WithCancel(t.Context())
	fim := make(chan error, 1)
	go func() {
		fim <- Executar(ctx, slog.New(slog.DiscardHandler), func(*config.Leitor) map[string]saude.Verificacao { return nil })
	}()

	var resposta *http.Response
	for range 50 {
		if resposta, err = http.Get("http://" + endereco + "/saude/pronto"); err == nil {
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
}
