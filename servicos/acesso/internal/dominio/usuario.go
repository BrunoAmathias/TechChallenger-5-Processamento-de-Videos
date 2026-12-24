// Package dominio contém as regras de negócio de usuários e acesso.
package dominio

import (
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	tamanhoMaximoNome  = 100
	tamanhoMaximoEmail = 254
	tamanhoMinimoSenha = 8
	// O bcrypt considera no máximo 72 bytes. Recusar é melhor do que ignorar o excedente.
	tamanhoMaximoSenha = 72
)

// Erros esperados pelas regras de acesso.
var (
	ErrEmailJaCadastrado    = errors.New("e-mail já cadastrado")
	ErrCredenciaisInvalidas = errors.New("e-mail ou senha incorretos")
	ErrMuitasTentativas     = errors.New("muitas tentativas de login")
	ErrTokenInvalido        = errors.New("token inválido ou vencido")
	ErrUsuarioNaoEncontrado = errors.New("usuário não encontrado")
)

// ErroDeValidacao informa, por campo, o que precisa ser corrigido.
type ErroDeValidacao struct {
	Campos map[string]string
}

func (e *ErroDeValidacao) Error() string { return "dados inválidos" }

// Usuario é quem envia vídeos e consulta os próprios resultados.
type Usuario struct {
	ID        string
	Nome      string
	Email     string
	SenhaHash string
	CriadoEm  time.Time
}

// NormalizarEmail deixa o e-mail na forma em que ele é gravado e comparado.
func NormalizarEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// NovoUsuario valida os dados do cadastro. A senha é conferida aqui, mas não fica
// no usuário: quem chama deve preencher SenhaHash.
func NovoUsuario(nome, email, senha string) (Usuario, error) {
	usuario := Usuario{Nome: strings.TrimSpace(nome), Email: NormalizarEmail(email)}
	campos := map[string]string{}

	switch {
	case usuario.Nome == "":
		campos["nome"] = "Informe o nome."
	case utf8.RuneCountInString(usuario.Nome) > tamanhoMaximoNome:
		campos["nome"] = "Use no máximo 100 caracteres."
	case strings.ContainsFunc(usuario.Nome, unicode.IsControl):
		campos["nome"] = "Retire os caracteres inválidos."
	}
	if !EmailValido(usuario.Email) {
		campos["email"] = "Informe um e-mail válido."
	}
	switch {
	case utf8.RuneCountInString(senha) < tamanhoMinimoSenha:
		campos["senha"] = "Use pelo menos 8 caracteres."
	case len(senha) > tamanhoMaximoSenha:
		campos["senha"] = "Use uma senha mais curta, de até 72 caracteres sem acento."
	}

	if len(campos) > 0 {
		return Usuario{}, &ErroDeValidacao{Campos: campos}
	}
	return usuario, nil
}

// EmailValido confere um e-mail já normalizado.
func EmailValido(email string) bool {
	if len(email) > tamanhoMaximoEmail {
		return false
	}
	for _, letra := range email {
		// O e-mail segue em cabeçalhos HTTP até os outros serviços.
		if letra <= ' ' || letra > '~' {
			return false
		}
	}
	endereco, err := mail.ParseAddress(email)
	if err != nil || endereco.Address != email {
		return false
	}
	_, dominio, _ := strings.Cut(email, "@")
	return strings.Contains(dominio, ".")
}
