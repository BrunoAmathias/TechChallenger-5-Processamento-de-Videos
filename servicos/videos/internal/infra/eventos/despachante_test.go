package eventos

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"
)

// filaFalsa é a origem e o destino dos eventos.
type filaFalsa struct {
	sync.Mutex
	pendentes, enviados []string
	foraDoAr            bool
	tentativas          int
}

func (f *filaFalsa) Publicar(_ context.Context, limite int, publicar func(string, []byte) error) (int, error) {
	f.Lock()
	defer f.Unlock()
	total := 0
	for total < limite && len(f.pendentes) > 0 {
		if err := publicar("teste", []byte(f.pendentes[0])); err != nil {
			return total, err
		}
		f.pendentes = f.pendentes[1:]
		total++
	}
	return total, nil
}

// enviar só é chamada dentro de Publicar, que já tem a trava.
func (f *filaFalsa) enviar(_ context.Context, _ string, corpo []byte) error {
	f.tentativas++
	if f.foraDoAr {
		return errors.New("fora do ar")
	}
	f.enviados = append(f.enviados, string(corpo))
	return nil
}

func (f *filaFalsa) alterar(mudar func()) {
	f.Lock()
	defer f.Unlock()
	mudar()
}

func (f *filaFalsa) aguardar(t *testing.T, descricao string, condicao func() bool) {
	t.Helper()
	for limite := time.Now().Add(5 * time.Second); time.Now().Before(limite); time.Sleep(5 * time.Millisecond) {
		f.Lock()
		pronto := condicao()
		f.Unlock()
		if pronto {
			return
		}
	}
	t.Fatalf("tempo esgotado: %s", descricao)
}

func despachar(t *testing.T, fila *filaFalsa, intervalo time.Duration) *Despachante {
	t.Helper()
	despachante := NovoDespachante(fila, fila.enviar, intervalo, slog.New(slog.DiscardHandler))
	ctx, cancelar := context.WithCancel(t.Context())
	fim := make(chan struct{})
	go func() {
		defer close(fim)
		despachante.Executar(ctx)
	}()
	t.Cleanup(func() { cancelar(); <-fim })
	return despachante
}

func TestDespachanteEsvaziaTudoAssimQueEAvisado(t *testing.T) {
	fila := &filaFalsa{}
	despachante := despachar(t, fila, time.Hour) // o intervalo não vai ajudar
	total := 2*tamanhoDoLote + 1
	fila.alterar(func() {
		for n := range total {
			fila.pendentes = append(fila.pendentes, fmt.Sprint(n))
		}
	})
	despachante.Avisar()
	despachante.Avisar() // não bloqueia
	fila.aguardar(t, "todos enviados", func() bool { return len(fila.enviados) == total })
}

func TestDespachanteEsperaAFilaVoltar(t *testing.T) {
	fila := &filaFalsa{pendentes: []string{"a"}, foraDoAr: true}
	despachar(t, fila, 10*time.Millisecond)
	fila.aguardar(t, "algumas tentativas", func() bool { return fila.tentativas >= 3 })
	fila.alterar(func() {
		if len(fila.pendentes) != 1 {
			t.Error("o evento deveria continuar pendente")
		}
		fila.foraDoAr = false
	})
	fila.aguardar(t, "evento enviado", func() bool { return len(fila.enviados) == 1 })
}
