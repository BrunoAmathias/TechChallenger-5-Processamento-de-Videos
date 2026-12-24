// Package dominio contém as regras do processamento de vídeos.
package dominio

import "errors"

// Falhas definitivas: repetir o processamento daria o mesmo resultado.
var (
	ErrVideoIlegivel  = errors.New("vídeo ilegível")
	ErrTempoEsgotado  = errors.New("tempo máximo de processamento esgotado")
	ErrVideoNaoExiste = errors.New("o vídeo enviado não está no armazenamento")
)

// MotivoTentativasEsgotadas é o texto mostrado quando o processamento falhou repetidas
// vezes por um problema que não é do vídeo.
const MotivoTentativasEsgotadas = "Não conseguimos processar este vídeo. Envie-o de novo."

// Pedido é um vídeo a processar.
type Pedido struct {
	VideoID       string
	UsuarioID     string
	UsuarioEmail  string
	NomeArquivo   string
	ChaveOriginal string
}

// Resultado é o .zip com as imagens de um vídeo.
type Resultado struct {
	Chave   string
	Tamanho int64
	Imagens int
}

// ChaveResultado é o endereço do .zip no armazenamento. É sempre o mesmo para um vídeo,
// então um pedido repetido nunca gera um segundo arquivo.
func (p Pedido) ChaveResultado() string {
	return p.UsuarioID + "/" + p.VideoID + ".zip"
}

// MotivoDefinitivo explica ao usuário uma falha que não adianta repetir. Devolve falso
// para as demais falhas.
func MotivoDefinitivo(err error) (string, bool) {
	switch {
	case errors.Is(err, ErrVideoIlegivel):
		return "Não foi possível ler este vídeo. O arquivo pode estar corrompido.", true
	case errors.Is(err, ErrTempoEsgotado):
		return "O vídeo demorou mais do que o permitido para ser processado. Envie um trecho menor.", true
	case errors.Is(err, ErrVideoNaoExiste):
		return MotivoTentativasEsgotadas, true
	}
	return "", false
}
