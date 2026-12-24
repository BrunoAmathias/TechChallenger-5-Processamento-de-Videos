package eventos

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/mensageria"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
)

// resultado reúne os campos dos eventos publicados pelo processador.
type resultado struct {
	VideoID        string `json:"video_id"`
	ChaveResultado string `json:"chave_resultado"`
	Imagens        int    `json:"imagens"`
	Motivo         string `json:"motivo"`
	Orientacao     string `json:"orientacao"`
}

var statusDoEvento = map[string]dominio.Status{
	"video.processando": dominio.Processando,
	"video.concluido":   dominio.Concluido,
	"video.falhou":      dominio.Erro,
}

// AoReceber adapta o caso de uso para tratar as mensagens da fila de resultados.
func AoReceber(log *slog.Logger, atualizar func(context.Context, dominio.Andamento) error) func(context.Context, string, []byte) error {
	return func(ctx context.Context, tipo string, corpo []byte) error {
		andamento, err := ler(tipo, corpo)
		if err != nil {
			// Repetir não mudaria o conteúdo.
			log.ErrorContext(ctx, "evento inválido descartado", "tipo", tipo, "corpo", string(corpo), "erro", err)
			return nil
		}
		if err := atualizar(ctx, andamento); err != nil {
			// Só o banco pode falhar aqui, e o status não pode se perder.
			return fmt.Errorf("%w: %w", mensageria.ErrIndisponivel, err)
		}
		return nil
	}
}

func ler(tipo string, corpo []byte) (dominio.Andamento, error) {
	var evento resultado
	if err := json.Unmarshal(corpo, &evento); err != nil {
		return dominio.Andamento{}, err
	}
	id, err := uuid.Parse(evento.VideoID)
	if err != nil {
		return dominio.Andamento{}, err
	}
	andamento := dominio.Andamento{
		VideoID: id, Status: statusDoEvento[tipo],
		ChaveResultado: evento.ChaveResultado, Imagens: evento.Imagens, MotivoErro: strings.TrimSpace(evento.Motivo + " " + evento.Orientacao),
	}
	return andamento, andamento.Validar()
}
