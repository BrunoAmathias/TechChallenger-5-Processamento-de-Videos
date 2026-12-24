package postgres

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/banco"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/migracoes"
)

func abrir(t *testing.T) Avisos {
	t.Helper()
	conexoes, err := banco.Abrir(t.Context(), ambienteteste.Postgres(t), migracoes.Arquivos)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conexoes.Close)
	return Avisos{conexoes}
}

func TestUmaVezSoRegistraOQueFoiEnviado(t *testing.T) {
	avisos, id, falha := abrir(t), uuid.New(), errors.New("servidor fora do ar")
	if _, err := avisos.UmaVez(t.Context(), id, func() error { return falha }); !errors.Is(err, falha) {
		t.Fatalf("esperava a falha do envio, recebeu %v", err)
	}
	for i, esperado := range []bool{true, false} {
		chamou, err := avisos.UmaVez(t.Context(), id, func() error { return nil })
		if err != nil || chamou != esperado {
			t.Errorf("chamada %d: esperava %v, recebeu %v (%v)", i, esperado, chamou, err)
		}
	}
}

func TestUmaVezComCopiasSimultaneas(t *testing.T) {
	avisos, id := abrir(t), uuid.New()
	var envios atomic.Int32
	var grupo sync.WaitGroup
	for range 4 {
		grupo.Go(func() {
			_, err := avisos.UmaVez(t.Context(), id, func() error {
				time.Sleep(50 * time.Millisecond)
				envios.Add(1)
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	grupo.Wait()
	if envios.Load() != 1 {
		t.Errorf("esperava 1 envio, houve %d", envios.Load())
	}
}
