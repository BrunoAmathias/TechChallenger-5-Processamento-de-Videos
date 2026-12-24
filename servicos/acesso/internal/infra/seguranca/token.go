package seguranca

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/aplicacao"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/dominio"
)

const (
	emissor            = "fiapx-acesso"
	tamanhoMinimoChave = 32
)

type dadosDoToken struct {
	Nome  string `json:"nome"`
	Email string `json:"email"`
	jwt.RegisteredClaims
}

// JWT implementa aplicacao.Tokens. Só o serviço de acesso conhece a chave.
type JWT struct {
	chave    []byte
	validade time.Duration
	agora    func() time.Time
}

// NovoJWT exige uma chave de pelo menos 32 bytes, o tamanho da saída do SHA-256.
func NovoJWT(chave string, validade time.Duration) (*JWT, error) {
	if len(chave) < tamanhoMinimoChave {
		return nil, errors.New("a chave do token precisa ter pelo menos 32 caracteres")
	}
	return &JWT{chave: []byte(chave), validade: validade, agora: time.Now}, nil
}

// Emitir gera um token assinado com os dados do usuário.
func (j *JWT) Emitir(usuario dominio.Usuario) (aplicacao.Token, error) {
	agora := j.agora()
	expiraEm := agora.Add(j.validade)
	valor, err := jwt.NewWithClaims(jwt.SigningMethodHS256, dadosDoToken{
		Nome:  usuario.Nome,
		Email: usuario.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    emissor,
			Subject:   usuario.ID,
			IssuedAt:  jwt.NewNumericDate(agora),
			ExpiresAt: jwt.NewNumericDate(expiraEm),
		},
	}).SignedString(j.chave)
	return aplicacao.Token{Valor: valor, ExpiraEm: expiraEm}, err
}

// Validar confere assinatura, algoritmo, emissor e validade.
func (j *JWT) Validar(valor string) (dominio.Usuario, error) {
	var dados dadosDoToken
	_, err := jwt.ParseWithClaims(valor, &dados,
		func(*jwt.Token) (any, error) { return j.chave, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(emissor),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(j.agora),
	)
	if err != nil || dados.Subject == "" {
		return dominio.Usuario{}, dominio.ErrTokenInvalido
	}
	return dominio.Usuario{ID: dados.Subject, Nome: dados.Nome, Email: dados.Email}, nil
}
