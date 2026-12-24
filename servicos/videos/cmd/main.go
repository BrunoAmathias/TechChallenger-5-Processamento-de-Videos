// Comando videos: envio, status e download dos vídeos.
package main

import (
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
)

func main() {
	servico.Principal("videos", func(cfg *config.Leitor) map[string]saude.Verificacao {
		return map[string]saude.Verificacao{
			"banco":         saude.Postgres(cfg.Obrigatoria("BANCO_URL")),
			"cache":         saude.Redis(cfg.Obrigatoria("REDIS_ENDERECO")),
			"mensageria":    saude.RabbitMQ(cfg.Obrigatoria("RABBITMQ_URL"), "videos.resultados"),
			"armazenamento": saude.HTTP(cfg.Obrigatoria("ARMAZENAMENTO_URL")),
		}
	})
}
