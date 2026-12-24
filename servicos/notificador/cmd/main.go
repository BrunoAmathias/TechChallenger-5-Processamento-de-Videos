// Comando notificador: aviso ao usuário quando um vídeo falha.
package main

import (
	"context"
	"log/slog"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
)

func main() {
	servico.Principal("notificador", func(_ context.Context, _ *slog.Logger, cfg *config.Leitor) (servico.Partes, error) {
		return servico.Partes{Verificacoes: map[string]saude.Verificacao{
			"banco":      saude.Postgres(cfg.Obrigatoria("BANCO_URL")),
			"mensageria": saude.RabbitMQ(cfg.Obrigatoria("RABBITMQ_URL"), "notificador.falhas"),
		}}, cfg.Erro()
	})
}
