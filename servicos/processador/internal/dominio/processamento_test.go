package dominio

import (
	"errors"
	"fmt"
	"testing"
)

func TestExplicarDefinitiva(t *testing.T) {
	for _, falha := range []error{ErrVideoIlegivel, ErrTempoEsgotado, ErrVideoNaoExiste} {
		if explicacao, definitivo := ExplicarDefinitiva(fmt.Errorf("contexto: %w", falha)); !definitivo || explicacao.Motivo == "" || explicacao.Orientacao == "" {
			t.Errorf("%v deveria ser definitiva e ter explicação", falha)
		}
	}
	for _, falha := range []error{nil, errors.New("disco cheio")} {
		if _, definitivo := ExplicarDefinitiva(falha); definitivo {
			t.Errorf("%v não deveria ser definitiva", falha)
		}
	}
}
