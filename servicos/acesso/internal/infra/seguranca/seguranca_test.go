package seguranca

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/dominio"
)

var (
	chaveDeTeste = strings.Repeat("k", 32)
	ana          = dominio.Usuario{ID: "1", Nome: "Ana", Email: "ana@exemplo.com"}
)

func novoJWT(t *testing.T, chave string) *JWT {
	t.Helper()
	tokens, err := NovoJWT(chave, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return tokens
}

func TestBcrypt(t *testing.T) {
	senhas := Bcrypt{Custo: bcrypt.MinCost}
	hash, err := senhas.Gerar("senha-boa")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(hash, "senha-boa") {
		t.Error("o hash contém a senha")
	}
	if !senhas.Conferir(hash, "senha-boa") || senhas.Conferir(hash, "senha-ruim") {
		t.Error("a conferência aceitou a senha errada ou recusou a certa")
	}
}

func TestJWTDevolveOUsuario(t *testing.T) {
	tokens := novoJWT(t, chaveDeTeste)
	token, err := tokens.Emitir(ana)
	if err != nil {
		t.Fatal(err)
	}
	if usuario, err := tokens.Validar(token.Valor); err != nil || usuario != ana {
		t.Errorf("esperava %+v, recebeu %+v (%v)", ana, usuario, err)
	}
}

func TestJWTRecusaTokenVencido(t *testing.T) {
	tokens := novoJWT(t, chaveDeTeste)
	token, err := tokens.Emitir(ana)
	if err != nil {
		t.Fatal(err)
	}
	tokens.agora = func() time.Time { return token.ExpiraEm.Add(time.Second) }
	if _, err := tokens.Validar(token.Valor); !errors.Is(err, dominio.ErrTokenInvalido) {
		t.Errorf("esperava token inválido, recebeu %v", err)
	}
}

func TestJWTRecusaTokenForjado(t *testing.T) {
	tokens := novoJWT(t, chaveDeTeste)
	outraChave, err := novoJWT(t, strings.Repeat("x", 32)).Emitir(ana)
	if err != nil {
		t.Fatal(err)
	}
	dados := jwt.MapClaims{"sub": "1", "iss": emissor, "exp": time.Now().Add(time.Hour).Unix()}
	semAssinatura, err := jwt.NewWithClaims(jwt.SigningMethodNone, dados).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	semValidade, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": "1", "iss": emissor}).SignedString([]byte(chaveDeTeste))
	if err != nil {
		t.Fatal(err)
	}

	for nome, valor := range map[string]string{
		"vazio": "", "texto qualquer": "abc", "outra chave": outraChave.Valor,
		"sem assinatura": semAssinatura, "sem validade": semValidade,
	} {
		if _, err := tokens.Validar(valor); !errors.Is(err, dominio.ErrTokenInvalido) {
			t.Errorf("%s: esperava token inválido, recebeu %v", nome, err)
		}
	}
}

func TestNovoJWTRecusaChaveCurta(t *testing.T) {
	if _, err := NovoJWT("curta", time.Hour); err == nil {
		t.Error("esperava erro com chave curta")
	}
}
