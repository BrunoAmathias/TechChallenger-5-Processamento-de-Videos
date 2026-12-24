package dominio

import (
	"errors"
	"strings"
	"testing"
)

func TestNovoUsuarioNormalizaOsDados(t *testing.T) {
	usuario, err := NovoUsuario("  Ana Lima ", " Ana@Exemplo.COM ", "senha-boa")
	if err != nil {
		t.Fatal(err)
	}
	if usuario.Nome != "Ana Lima" || usuario.Email != "ana@exemplo.com" {
		t.Errorf("dados não normalizados: %+v", usuario)
	}
}

func TestNovoUsuarioValidaCadaCampo(t *testing.T) {
	casos := map[string]struct {
		nome, email, senha string
		campo              string
	}{
		"nome vazio":              {" ", "ana@exemplo.com", "senha-boa", "nome"},
		"nome longo":              {strings.Repeat("a", 101), "ana@exemplo.com", "senha-boa", "nome"},
		"nome com nulo":           {"A\x00na", "ana@exemplo.com", "senha-boa", "nome"},
		"e-mail sem arroba":       {"Ana", "exemplo.com", "senha-boa", "email"},
		"e-mail sem domínio":      {"Ana", "ana@localhost", "senha-boa", "email"},
		"e-mail com nome":         {"Ana", "Ana <ana@exemplo.com>", "senha-boa", "email"},
		"e-mail com quebra":       {"Ana", "ana@exemplo.com\r\nX: y", "senha-boa", "email"},
		"e-mail longo":            {"Ana", strings.Repeat("a", 250) + "@exemplo.com", "senha-boa", "email"},
		"senha curta":             {"Ana", "ana@exemplo.com", "1234567", "senha"},
		"senha longa para bcrypt": {"Ana", "ana@exemplo.com", strings.Repeat("a", 73), "senha"},
	}
	for nome, caso := range casos {
		t.Run(nome, func(t *testing.T) {
			_, err := NovoUsuario(caso.nome, caso.email, caso.senha)
			var validacao *ErroDeValidacao
			if !errors.As(err, &validacao) {
				t.Fatalf("esperava erro de validação, recebeu %v", err)
			}
			if len(validacao.Campos) != 1 || validacao.Campos[caso.campo] == "" {
				t.Errorf("esperava erro só em %s: %v", caso.campo, validacao.Campos)
			}
		})
	}
}
