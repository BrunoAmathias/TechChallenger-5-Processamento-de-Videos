// Package dominio contém as regras de negócio dos vídeos enviados.
package dominio

import (
	"bytes"
	"errors"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
	"uuid"
)

const tamanhoMaximoNome = 255

// TamanhoAssinatura é quantos bytes iniciais do arquivo bastam para reconhecê-lo.
const TamanhoAssinatura = 12

// Erros esperados no envio de um vídeo.
var (
	ErrFormatoNaoSuportado = errors.New("formato de vídeo não suportado")
	ErrArquivoVazio        = errors.New("arquivo vazio")
	ErrArquivoGrande       = errors.New("arquivo acima do tamanho máximo")
)

// Erros esperados no download do resultado.
var (
	ErrVideoNaoEncontrado = errors.New("vídeo não encontrado")
	ErrSemResultado       = errors.New("o vídeo ainda não tem resultado")
)

// Status é a situação de um vídeo.
type Status string

// Situações possíveis de um vídeo.
const (
	NaFila      Status = "na_fila"
	Processando Status = "processando"
	Concluido   Status = "concluido"
	Erro        Status = "erro"
)

var extensoes = []string{".mp4", ".avi", ".mov", ".mkv", ".wmv", ".flv", ".webm"}

// Dono é o usuário que enviou o vídeo.
type Dono struct {
	ID    uuid.UUID
	Email string
}

// Video é um arquivo enviado e o andamento do seu processamento.
type Video struct {
	ID           uuid.UUID
	Dono         Dono
	NomeArquivo  string
	Tamanho      int64
	Status       Status
	MotivoErro   string
	CriadoEm     time.Time
	AtualizadoEm time.Time

	// ChaveResultado e Imagens só existem em um vídeo concluído.
	ChaveResultado string
	Imagens        int
}

// NomeResultado é o nome do .zip entregue ao usuário.
func (v Video) NomeResultado() string {
	return strings.TrimSuffix(v.NomeArquivo, path.Ext(v.NomeArquivo)) + ".zip"
}

// NovoVideo confere o nome e o início do arquivo e cria um vídeo na fila. O tamanho
// é preenchido depois, quando o arquivo termina de chegar.
func NovoVideo(dono Dono, nomeArquivo string, inicio []byte, agora time.Time) (Video, error) {
	if len(inicio) == 0 {
		return Video{}, ErrArquivoVazio
	}
	extensao := strings.ToLower(path.Ext(nomeArquivo))
	if !slices.Contains(extensoes, extensao) || !pareceVideo(inicio) {
		return Video{}, ErrFormatoNaoSuportado
	}
	return Video{
		ID:           uuid.NewV7(),
		Dono:         dono,
		NomeArquivo:  limparNome(nomeArquivo),
		Status:       NaFila,
		CriadoEm:     agora,
		AtualizadoEm: agora,
	}, nil
}

// ChaveOriginal é o endereço do arquivo enviado no armazenamento.
func (v Video) ChaveOriginal() string {
	return v.Dono.ID.String() + "/" + v.ID.String()
}

// pareceVideo reconhece os formatos aceitos pelos primeiros bytes. É uma triagem: um
// arquivo corrompido pode passar por aqui e só falhar no processamento.
func pareceVideo(inicio []byte) bool {
	comeca := func(posicao int, valor string) bool {
		return len(inicio) >= posicao && bytes.HasPrefix(inicio[posicao:], []byte(valor))
	}
	switch {
	case comeca(4, "ftyp"), comeca(4, "moov"), comeca(4, "mdat"), comeca(4, "wide"), comeca(4, "free"), comeca(4, "skip"):
		return true // MP4 e MOV
	case comeca(0, "RIFF") && comeca(8, "AVI "):
		return true
	case comeca(0, "\x1a\x45\xdf\xa3"):
		return true // MKV e WebM
	case comeca(0, "\x30\x26\xb2\x75"):
		return true // WMV
	case comeca(0, "FLV"):
		return true
	}
	return false
}

// limparNome deixa o nome seguro para exibir e gravar, sem perder a extensão.
func limparNome(nome string) string {
	nome = path.Base(strings.ReplaceAll(nome, `\`, "/"))
	nome = strings.ToValidUTF8(nome, "")
	nome = strings.Map(func(letra rune) rune {
		if unicode.IsControl(letra) {
			return -1
		}
		return letra
	}, nome)
	letras := []rune(nome)
	if len(letras) <= tamanhoMaximoNome {
		return nome
	}
	extensao := []rune(path.Ext(nome))
	return string(letras[:tamanhoMaximoNome-len(extensao)]) + string(extensao)
}
