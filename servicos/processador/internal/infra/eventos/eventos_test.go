package eventos

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/mensageria"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/dominio"
)

const corpoPedido = `{"video_id":"v1","usuario_id":"u1","usuario_email":"ana@x.com","nome_arquivo":"a.mp4","chave_original":"u1/v1","enviado_em":"2026-12-24T00:00:00Z"}`

var pedido = dominio.Pedido{VideoID: "v1", UsuarioID: "u1", UsuarioEmail: "ana@x.com", NomeArquivo: "a.mp4", ChaveOriginal: "u1/v1"}

func disponivel(context.Context) error { return nil }

func TestAoReceberEntregaOPedido(t *testing.T) {
	var recebido dominio.Pedido
	tratar := AoReceber(slog.New(slog.DiscardHandler), func(_ context.Context, p dominio.Pedido) error {
		recebido = p
		return nil
	}, disponivel)
	if err := tratar(t.Context(), "", []byte(corpoPedido)); err != nil || recebido != pedido {
		t.Errorf("pedido diferente: %+v (%v)", recebido, err)
	}
	for _, corpo := range []string{"{", "{}", `{"video_id":"v1"}`} {
		recebido = dominio.Pedido{}
		if err := tratar(t.Context(), "", []byte(corpo)); err != nil || recebido != (dominio.Pedido{}) {
			t.Errorf("%s: deveria ser descartado (%v)", corpo, err)
		}
	}
}

func TestAoReceberSoContaATentativaComAsDependenciasNoAr(t *testing.T) {
	falha := errors.New("falha")
	atender := func(context.Context, dominio.Pedido) error { return falha }

	err := AoReceber(slog.New(slog.DiscardHandler), atender, disponivel)(t.Context(), "", []byte(corpoPedido))
	if !errors.Is(err, falha) || errors.Is(err, mensageria.ErrIndisponivel) {
		t.Errorf("a tentativa deveria contar: %v", err)
	}
	foraDoAr := func(context.Context) error { return errors.New("sem armazenamento") }
	err = AoReceber(slog.New(slog.DiscardHandler), atender, foraDoAr)(t.Context(), "", []byte(corpoPedido))
	if !errors.Is(err, mensageria.ErrIndisponivel) {
		t.Errorf("a tentativa não deveria contar: %v", err)
	}
}

func TestPublicador(t *testing.T) {
	publicados := map[string]map[string]any{}
	publicador := Publicador{Enviar: func(_ context.Context, tipo string, corpo []byte) error {
		var campos map[string]any
		publicados[tipo] = campos
		if err := json.Unmarshal(corpo, &campos); err != nil {
			return err
		}
		publicados[tipo] = campos
		return nil
	}}
	resultado := dominio.Resultado{Chave: "u1/v1.zip", Tamanho: 10, Imagens: 3}
	err := errors.Join(
		publicador.Processando(t.Context(), pedido),
		publicador.Concluido(t.Context(), pedido, resultado),
		publicador.Falhou(t.Context(), pedido, dominio.Explicacao{Motivo: "corrompido", Orientacao: "envie de novo"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if e := publicados["video.concluido"]; e["video_id"] != "v1" || e["chave_resultado"] != "u1/v1.zip" || e["imagens"] != 3.0 {
		t.Errorf("concluído incompleto: %v", e)
	}
	if e := publicados["video.falhou"]; e["usuario_email"] != "ana@x.com" || e["nome_arquivo"] != "a.mp4" || e["motivo"] != "corrompido" || e["orientacao"] != "envie de novo" {
		t.Errorf("falha incompleta: %v", e)
	}

	publicador.Enviar = func(context.Context, string, []byte) error { return errors.New("fora do ar") }
	if err := publicador.Processando(t.Context(), pedido); !errors.Is(err, mensageria.ErrIndisponivel) {
		t.Errorf("sem a fila, a tentativa não deveria contar: %v", err)
	}
}
