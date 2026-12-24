// Comando acesso: cadastro, login e emissão do token de acesso.
package main

import (
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
)

func main() {
	servico.Principal("acesso", func(cfg *config.Leitor) map[string]saude.Verificacao {
		return map[string]saude.Verificacao{
			"banco": saude.Postgres(cfg.Obrigatoria("BANCO_URL")),
		}
	})
}
