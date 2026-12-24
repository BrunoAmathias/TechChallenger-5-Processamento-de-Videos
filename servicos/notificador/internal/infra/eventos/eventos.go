// Package eventos liga o notificador à fila de falhas.
package eventos

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/mensageria"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/internal/dominio"
)

// videoFalhou é o corpo do evento publicado pelo processador.
type videoFalhou struct {
	VideoID      string `json:"video_id"`
	UsuarioEmail string `json:"usuario_email"`
	NomeArquivo  string `json:"nome_arquivo"`
	Motivo       string `json:"motivo"`
	Orientacao   string `json:"orientacao"`
}

// AoReceber adapta o caso de uso para tratar as mensagens da fila.
func AoReceber(log *slog.Logger, avisar func(context.Context, dominio.Falha) error) func(context.Context, string, []byte) error {
	return func(ctx context.Context, _ string, corpo []byte) error {
		falha, err := ler(corpo)
		if err != nil {
			// Repetir não mudaria o conteúdo. O corpo não vai para o log porque tem o e-mail.
			log.Error("evento inválido descartado", "video_id", falha.VideoID, "erro", err)
			return nil
		}
		if err := avisar(ctx, falha); err != nil {
			// Banco ou servidor de e-mail fora do ar: o aviso espera na fila.
			return fmt.Errorf("%w: %w", mensageria.ErrIndisponivel, err)
		}
		return nil
	}
}

func ler(corpo []byte) (dominio.Falha, error) {
	var evento videoFalhou
	if err := json.Unmarshal(corpo, &evento); err != nil {
		return dominio.Falha{}, err
	}
	id, err := uuid.Parse(evento.VideoID)
	if err != nil {
		return dominio.Falha{}, err
	}
	return dominio.Falha{
		VideoID: id, Email: evento.UsuarioEmail, NomeArquivo: evento.NomeArquivo,
		Motivo: evento.Motivo, Orientacao: evento.Orientacao,
	}.Completar()
}
