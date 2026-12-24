// Comando processador: extração das imagens e geração do .zip.
package main

import (
	"context"
	"log/slog"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
)

func main() {
	servico.Principal("processador", func(_ context.Context, _ *slog.Logger, cfg *config.Leitor) (servico.Partes, error) {
		return servico.Partes{Verificacoes: map[string]saude.Verificacao{
			"mensageria":    saude.RabbitMQ(cfg.Obrigatoria("RABBITMQ_URL"), "processador.pedidos"),
			"armazenamento": saude.HTTP(cfg.Obrigatoria("ARMAZENAMENTO_URL")),
		}}, cfg.Erro()
	})
}
