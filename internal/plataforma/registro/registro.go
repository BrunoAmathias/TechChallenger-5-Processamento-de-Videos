// Package registro padroniza os logs estruturados (JSON) dos serviços.
package registro

import (
	"io"
	"log/slog"
)

// Novo cria um logger JSON que identifica o serviço em todas as linhas.
func Novo(saida io.Writer, servico string) *slog.Logger {
	return slog.New(slog.NewJSONHandler(saida, nil)).With("servico", servico)
}
