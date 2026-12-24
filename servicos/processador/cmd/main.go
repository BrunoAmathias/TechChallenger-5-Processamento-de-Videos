// Comando processador: extração das imagens e geração do .zip.
package main

import (
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
)

func main() {
	servico.Principal("processador", func(cfg *config.Leitor) map[string]saude.Verificacao {
		return map[string]saude.Verificacao{
			"mensageria":    saude.RabbitMQ(cfg.Obrigatoria("RABBITMQ_URL"), "processador.pedidos"),
			"armazenamento": saude.HTTP(cfg.Obrigatoria("ARMAZENAMENTO_URL")),
		}
	})
}
