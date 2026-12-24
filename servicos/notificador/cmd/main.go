// Comando notificador: aviso ao usuário quando um vídeo falha.
package main

import (
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
)

func main() {
	servico.Principal("notificador", func(cfg *config.Leitor) map[string]saude.Verificacao {
		return map[string]saude.Verificacao{
			"banco":      saude.Postgres(cfg.Obrigatoria("BANCO_URL")),
			"mensageria": saude.RabbitMQ(cfg.Obrigatoria("RABBITMQ_URL"), "notificador.falhas"),
		}
	})
}
