// Comando web: páginas usadas pelo navegador.
package main

import (
	"context"
	"log/slog"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/web/internal/paginas"
)

func main() {
	servico.Principal("web", func(context.Context, *slog.Logger, *config.Leitor) (servico.Partes, error) {
		return servico.Partes{Rotas: paginas.Registrar}, nil
	})
}
