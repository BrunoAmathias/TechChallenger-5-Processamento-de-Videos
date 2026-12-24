package dominio

import (
	"errors"
	"fmt"
	"testing"
)

func TestMotivoDefinitivo(t *testing.T) {
	for _, falha := range []error{ErrVideoIlegivel, ErrTempoEsgotado, ErrVideoNaoExiste} {
		if motivo, definitivo := MotivoDefinitivo(fmt.Errorf("contexto: %w", falha)); !definitivo || motivo == "" {
			t.Errorf("%v deveria ser definitiva e ter motivo", falha)
		}
	}
	for _, falha := range []error{nil, errors.New("disco cheio")} {
		if _, definitivo := MotivoDefinitivo(falha); definitivo {
			t.Errorf("%v não deveria ser definitiva", falha)
		}
	}
}
