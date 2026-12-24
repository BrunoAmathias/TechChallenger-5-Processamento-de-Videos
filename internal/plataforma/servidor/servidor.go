// Package servidor executa o servidor HTTP dos serviços com encerramento gracioso.
package servidor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const tempoDeEncerramento = 10 * time.Second

// Executar atende em ouvinte até o contexto ser cancelado. Depois disso, espera as
// requisições em andamento terminarem antes de devolver o controle.
func Executar(ctx context.Context, log *slog.Logger, ouvinte net.Listener, rotas http.Handler) error {
	servidor := &http.Server{Handler: rotas, ReadHeaderTimeout: 5 * time.Second}

	falha := make(chan error, 1)
	go func() { falha <- servidor.Serve(ouvinte) }()
	log.Info("serviço iniciado", "endereco", ouvinte.Addr().String())

	select {
	case err := <-falha:
		return fmt.Errorf("servidor HTTP: %w", err)
	case <-ctx.Done():
	}

	log.Info("encerrando o serviço")
	// O contexto original já foi cancelado; o encerramento precisa de um prazo próprio.
	ctxFinal, cancelar := context.WithTimeout(context.WithoutCancel(ctx), tempoDeEncerramento)
	defer cancelar()
	if err := servidor.Shutdown(ctxFinal); err != nil {
		return fmt.Errorf("encerrar servidor HTTP: %w", err)
	}
	if err := <-falha; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("servidor HTTP: %w", err)
	}
	return nil
}
