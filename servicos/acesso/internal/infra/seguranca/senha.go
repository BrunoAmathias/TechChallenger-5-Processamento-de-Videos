// Package seguranca implementa o hash das senhas e os tokens de acesso.
package seguranca

import "golang.org/x/crypto/bcrypt"

// Bcrypt implementa aplicacao.Senhas.
type Bcrypt struct{ Custo int }

// Gerar devolve o hash, com sal aleatório.
func (b Bcrypt) Gerar(senha string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(senha), b.Custo)
	return string(hash), err
}

// Conferir compara a senha com o hash em tempo constante.
func (Bcrypt) Conferir(hash, senha string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(senha)) == nil
}
