package eventos

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/mensageria"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/internal/dominio"
)

const corpo = `{"video_id":"0196f0a0-0000-7000-8000-000000000001","usuario_id":"u1","usuario_email":"ana@x.com",
	"nome_arquivo":"a.mp4","motivo":"Corrompido.","orientacao":"Envie de novo."}`

func TestAoReceberEntregaAFalha(t *testing.T) {
	var recebida dominio.Falha
	tratar := AoReceber(slog.New(slog.DiscardHandler), func(_ context.Context, f dominio.Falha) error {
		recebida = f
		return nil
	})
	if err := tratar(t.Context(), "", []byte(corpo)); err != nil {
		t.Fatal(err)
	}
	if recebida.Email != "ana@x.com" || recebida.NomeArquivo != "a.mp4" || recebida.Motivo != "Corrompido." || recebida.Orientacao != "Envie de novo." {
		t.Errorf("falha incompleta: %+v", recebida)
	}
}

func TestAoReceberDescartaOInvalidoEDevolveAFalhaDeEnvio(t *testing.T) {
	foraDoAr := errors.New("servidor fora do ar")
	tratar := AoReceber(slog.New(slog.DiscardHandler), func(context.Context, dominio.Falha) error { return foraDoAr })
	for _, invalido := range []string{"{", "{}", `{"video_id":"0196f0a0-0000-7000-8000-000000000001"}`} {
		if err := tratar(t.Context(), "", []byte(invalido)); err != nil {
			t.Errorf("%s: deveria ser descartado, recebeu %v", invalido, err)
		}
	}
	if err := tratar(t.Context(), "", []byte(corpo)); !errors.Is(err, mensageria.ErrIndisponivel) || !errors.Is(err, foraDoAr) {
		t.Errorf("o aviso deveria voltar para a fila: %v", err)
	}
}
