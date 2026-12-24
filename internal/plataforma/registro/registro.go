// Package registro padroniza os logs estruturados (JSON) dos serviços.
package registro

import (
	"context"
	"io"
	"log/slog"
)

// Novo cria um logger JSON que identifica o serviço em todas as linhas. As escritas com
// um contexto de ComVideo levam também o campo video_id.
func Novo(saida io.Writer, servico string) *slog.Logger {
	return slog.New(comContexto{slog.NewJSONHandler(saida, nil)}).With("servico", servico)
}

type chaveDoVideo struct{}

// ComVideo associa o vídeo ao contexto. O mesmo video_id acompanha o vídeo em todos os
// serviços, então filtrar os logs por ele mostra o caminho completo.
func ComVideo(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, chaveDoVideo{}, id)
}

// comContexto acrescenta a cada linha o que ComVideo guardou no contexto.
type comContexto struct{ slog.Handler }

func (h comContexto) Handle(ctx context.Context, linha slog.Record) error {
	if id, _ := ctx.Value(chaveDoVideo{}).(string); id != "" {
		linha.AddAttrs(slog.String("video_id", id))
	}
	return h.Handler.Handle(ctx, linha)
}

func (h comContexto) WithAttrs(campos []slog.Attr) slog.Handler {
	return comContexto{h.Handler.WithAttrs(campos)}
}

func (h comContexto) WithGroup(nome string) slog.Handler {
	return comContexto{h.Handler.WithGroup(nome)}
}
