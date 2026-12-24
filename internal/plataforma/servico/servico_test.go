package servico

import (
	"context"
	"log/slog"
	"strings"
	"testing"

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
