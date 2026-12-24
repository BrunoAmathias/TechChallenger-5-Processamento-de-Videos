package cache

import (
	"testing"
	"time"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
)

func TestRedisGuardaEDescartaPorUsuario(t *testing.T) {
	cache := Novo(ambienteteste.Variavel(t, "TESTE_REDIS_ENDERECO"))
	defer cache.Fechar() //nolint:errcheck // teste
	ana, bia := uuid.New(), uuid.New()
	video, err := dominio.NovoVideo(dominio.Dono{ID: ana, Email: "ana@x.com"}, "a.flv", []byte("FLV"), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	if _, existe, err := cache.Ler(t.Context(), ana, 10); err != nil || existe {
		t.Fatalf("não deveria existir lista: %v (%v)", existe, err)
	}
	for _, usuario := range []uuid.UUID{ana, bia} {
		if err := cache.Gravar(t.Context(), usuario, 10, []dominio.Video{video}); err != nil {
			t.Fatal(err)
		}
	}
	videos, existe, err := cache.Ler(t.Context(), ana, 10)
	if err != nil || !existe || len(videos) != 1 || videos[0] != video {
		t.Fatalf("lista diferente da gravada: %+v (%v, %v)", videos, existe, err)
	}
	if prazo := cache.cliente.TTL(t.Context(), chave(ana)).Val(); prazo <= 0 || prazo > validade {
		t.Errorf("a lista deveria vencer em até %s: %s", validade, prazo)
	}

	if err := cache.Descartar(t.Context(), ana); err != nil {
		t.Fatal(err)
	}
	if _, existe, _ := cache.Ler(t.Context(), ana, 10); existe {
		t.Error("a lista da Ana deveria ter sido descartada")
	}
	if _, existe, _ := cache.Ler(t.Context(), bia, 10); !existe {
		t.Error("a lista da Bia não deveria mudar")
	}
}

func TestRedisForaDoArFalhaRapido(t *testing.T) {
	cache := Novo("127.0.0.1:1")
	defer cache.Fechar() //nolint:errcheck // teste
	inicio := time.Now()
	if _, _, err := cache.Ler(t.Context(), uuid.New(), 10); err == nil {
		t.Error("esperava erro")
	}
	if demora := time.Since(inicio); demora > 2*time.Second {
		t.Errorf("demorou %s", demora)
	}
}
