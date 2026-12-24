package aplicacao

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/internal/dominio"
)

type registroEmMemoria map[uuid.UUID]bool

func (r registroEmMemoria) UmaVez(_ context.Context, id uuid.UUID, enviar func() error) (bool, error) {
	if r[id] {
		return false, nil
	}
	err := enviar()
	r[id] = err == nil
	return true, err
}

type carteiroFalso struct {
	respostas []error
	envios    int
}

func (c *carteiroFalso) Enviar(context.Context, dominio.Falha) error {
	resposta := c.respostas[c.envios]
	c.envios++
	return resposta
}

func TestAvisarUmaVezPorVideo(t *testing.T) {
	foraDoAr := errors.New("servidor fora do ar")
	carteiro := &carteiroFalso{respostas: []error{foraDoAr, nil}}
	n := &Notificador{registroEmMemoria{}, carteiro, slog.New(slog.DiscardHandler)}
	falha := dominio.Falha{VideoID: uuid.New()}

	if err := n.Avisar(t.Context(), falha); !errors.Is(err, foraDoAr) {
		t.Errorf("a falha do servidor deveria pedir nova tentativa: %v", err)
	}
	for range 2 {
		if err := n.Avisar(t.Context(), falha); err != nil {
			t.Error(err)
		}
	}
	if carteiro.envios != 2 {
		t.Errorf("esperava uma falha e um envio, houve %d chamadas", carteiro.envios)
	}
}

func TestAvisarNaoInsisteComDestinatarioRecusado(t *testing.T) {
	carteiro := &carteiroFalso{respostas: []error{dominio.ErrDestinatarioRecusado}}
	n := &Notificador{registroEmMemoria{}, carteiro, slog.New(slog.DiscardHandler)}
	falha := dominio.Falha{VideoID: uuid.New()}
	for range 2 {
		if err := n.Avisar(t.Context(), falha); err != nil {
			t.Error(err)
		}
	}
	if carteiro.envios != 1 {
		t.Errorf("esperava uma tentativa, houve %d", carteiro.envios)
	}
}
