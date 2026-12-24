// Package servico reúne a inicialização comum a todos os microsserviços.
package servico

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/registro"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servidor"
)

// Montar lê a configuração do serviço e devolve as verificações das dependências.
type Montar func(cfg *config.Leitor) map[string]saude.Verificacao

// Principal inicia o serviço e encerra o processo com código 1 em caso de falha.
func Principal(nome string, montar Montar) {
	log := registro.Novo(os.Stdout, nome)
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := Executar(ctx, log, montar)
	parar()
	if err != nil {
		log.Error("serviço interrompido", "erro", err)
		os.Exit(1)
	}
}

// Executar monta e atende o serviço até o contexto ser cancelado.
func Executar(ctx context.Context, log *slog.Logger, montar Montar) error {
	var cfg config.Leitor
	endereco := cfg.Opcional("ENDERECO_HTTP", ":8080")
	verificacoes := montar(&cfg)
	if err := cfg.Erro(); err != nil {
		return err
	}

	ouvinte, err := (&net.ListenConfig{}).Listen(ctx, "tcp", endereco)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	saude.Registrar(mux, log, verificacoes)
	return servidor.Executar(ctx, log, ouvinte, mux)
}
