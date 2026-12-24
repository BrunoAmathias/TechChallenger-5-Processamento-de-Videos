package eventos

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/mensageria"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
)

const id = "0196f0a0-0000-7000-8000-000000000001"

func TestAoReceberTraduzOsEventosDoProcessador(t *testing.T) {
	video, err := uuid.Parse(id)
	if err != nil {
		t.Fatal(err)
	}
	casos := map[string]struct {
		corpo    string
		esperado dominio.Andamento
	}{
		"video.processando": {`{"video_id":"` + id + `"}`, dominio.Andamento{VideoID: video, Status: dominio.Processando}},
		"video.concluido": {
			`{"video_id":"` + id + `","chave_resultado":"a/b.zip","imagens":3,"tamanho":10}`,
			dominio.Andamento{VideoID: video, Status: dominio.Concluido, ChaveResultado: "a/b.zip", Imagens: 3},
		},
		"video.falhou": {
			`{"video_id":"` + id + `","usuario_email":"a@x.com","motivo":"Corrompido.","orientacao":"Envie de novo."}`,
			dominio.Andamento{VideoID: video, Status: dominio.Erro, MotivoErro: "Corrompido. Envie de novo."},
		},
	}
	for tipo, caso := range casos {
		var recebido dominio.Andamento
		tratar := AoReceber(slog.New(slog.DiscardHandler), func(_ context.Context, a dominio.Andamento) error {
			recebido = a
			return nil
		})
		if err := tratar(t.Context(), tipo, []byte(caso.corpo)); err != nil || recebido != caso.esperado {
			t.Errorf("%s: esperava %+v, recebeu %+v (%v)", tipo, caso.esperado, recebido, err)
		}
	}
}

func TestAoReceberDescartaOInvalidoERepeteAFalhaDoBanco(t *testing.T) {
	falha := errors.New("banco fora do ar")
	tratar := AoReceber(slog.New(slog.DiscardHandler), func(context.Context, dominio.Andamento) error { return falha })

	for tipo, corpo := range map[string]string{
		"video.concluido":   `{"video_id":"` + id + `"}`, // sem resultado
		"video.falhou":      `{`,
		"video.processando": `{"video_id":"1"}`,
		"video.outro":       `{"video_id":"` + id + `"}`,
	} {
		if err := tratar(t.Context(), tipo, []byte(corpo)); err != nil {
			t.Errorf("%s: deveria ser descartado, recebeu %v", tipo, err)
		}
	}
	err := tratar(t.Context(), "video.processando", []byte(`{"video_id":"`+id+`"}`))
	if !errors.Is(err, mensageria.ErrIndisponivel) || !errors.Is(err, falha) {
		t.Errorf("a falha do banco deveria devolver a mensagem à fila: %v", err)
	}
}
