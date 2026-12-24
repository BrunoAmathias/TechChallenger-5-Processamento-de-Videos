// Package dominio contém as regras do processamento de vídeos.
package dominio

import "errors"

// Falhas definitivas: repetir o processamento daria o mesmo resultado.
var (
	ErrVideoIlegivel  = errors.New("vídeo ilegível")
	ErrTempoEsgotado  = errors.New("tempo máximo de processamento esgotado")
	ErrVideoNaoExiste = errors.New("o vídeo enviado não está no armazenamento")
)

// Explicacao conta ao usuário, em linguagem simples, por que o vídeo falhou.
type Explicacao struct {
	Motivo     string
	Orientacao string // o que fazer
}

// TentativasEsgotadas é usada quando o processamento falhou repetidas vezes por um
// problema que não é do vídeo.
var TentativasEsgotadas = Explicacao{"Tivemos um problema ao processar este vídeo.", "Envie-o de novo."}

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

// ExplicarDefinitiva explica uma falha que não adianta repetir. Devolve falso para as
// demais falhas.
func ExplicarDefinitiva(err error) (Explicacao, bool) {
	switch {
	case errors.Is(err, ErrVideoIlegivel):
		return Explicacao{
			"Não foi possível ler este vídeo. O arquivo pode estar corrompido.",
			"Confira se ele abre no seu computador e envie-o de novo.",
		}, true
	case errors.Is(err, ErrTempoEsgotado):
		return Explicacao{"O vídeo demorou mais do que o permitido para ser processado.", "Envie um trecho menor."}, true
	case errors.Is(err, ErrVideoNaoExiste):
		return TentativasEsgotadas, true
	}
	return Explicacao{}, false
}
