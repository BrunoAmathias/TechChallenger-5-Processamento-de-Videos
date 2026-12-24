// Package dominio contém as regras dos avisos enviados aos usuários.
package dominio

import (
	"errors"
	"uuid"
)

// ErrDestinatarioRecusado indica que o servidor de e-mail não aceita o endereço do
// usuário. Repetir o envio não resolveria.
var ErrDestinatarioRecusado = errors.New("o servidor de e-mail recusou o destinatário")

const orientacaoPadrao = "Confira se o arquivo abre no seu computador e envie-o de novo."

// Falha é um vídeo que não pôde ser processado.
type Falha struct {
	VideoID     uuid.UUID
	Email       string
	NomeArquivo string
	Motivo      string
	Orientacao  string
}

// Completar confere os dados obrigatórios e preenche a orientação, se ela faltar.
func (f Falha) Completar() (Falha, error) {
	if f.VideoID == (uuid.UUID{}) || f.Email == "" || f.NomeArquivo == "" || f.Motivo == "" {
		return Falha{}, errors.New("falha sem os dados necessários para o aviso")
	}
	if f.Orientacao == "" {
		f.Orientacao = orientacaoPadrao
	}
	return f, nil
}
