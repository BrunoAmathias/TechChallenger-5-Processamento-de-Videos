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
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/metricas"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/registro"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servidor"
)

// Partes é o que cada serviço fornece. Todos os campos são opcionais.
type Partes struct {
	Rotas        func(mux *http.ServeMux)
	Verificacoes map[string]saude.Verificacao
	// Encerrar libera os recursos depois que o servidor para de atender.
	Encerrar func()
}

// Montar lê a configuração e prepara o serviço.
type Montar func(ctx context.Context, log *slog.Logger, cfg *config.Leitor) (Partes, error)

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
	// Um envio grande pode levar mais que o padrão para terminar. O prazo para o container
	// parar precisa ser maior que este.
	prazo := time.Duration(cfg.Numero("ENCERRAMENTO_SEGUNDOS", 10)) * time.Second
	// Aberta antes de tudo para continuar atendendo enquanto o serviço encerra.
	encerrarMetricas, err := metricas.Atender(ctx, cfg.Opcional("ENDERECO_METRICAS", ":9090"))
	if err != nil {
		return err
	}
	defer encerrarMetricas()

	partes, err := montar(ctx, log, &cfg)
	if err != nil {
		return err
	}
	if partes.Encerrar != nil {
		defer partes.Encerrar()
	}

	ouvinte, err := (&net.ListenConfig{}).Listen(ctx, "tcp", endereco)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	saude.Registrar(mux, log, partes.Verificacoes)
	if partes.Rotas != nil {
		partes.Rotas(mux)
	}
	return servidor.Executar(ctx, log, ouvinte, metricas.MedirHTTP(mux), prazo)
}
