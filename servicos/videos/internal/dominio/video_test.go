package dominio

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
	"uuid"
)

const mp4 = "\x00\x00\x00\x20ftypisom"

func TestNovoVideoReconheceOsFormatosAceitos(t *testing.T) {
	for nome, inicio := range map[string]string{
		"a.mp4": mp4, "a.MOV": "\x00\x00\x00\x08wide", "a.avi": "RIFF\x00\x00\x00\x00AVI ",
		"a.mkv": "\x1a\x45\xdf\xa3", "a.webm": "\x1a\x45\xdf\xa3", "a.wmv": "\x30\x26\xb2\x75", "a.flv": "FLV\x01",
	} {
		video, err := NovoVideo(Dono{}, nome, []byte(inicio), time.Now())
		if err != nil {
			t.Errorf("%s: %v", nome, err)
			continue
		}
		if video.Status != NaFila || video.ID == uuid.Nil() {
			t.Errorf("%s: vídeo incompleto: %+v", nome, video)
		}
	}
}

func TestNovoVideoRecusaOQueNaoEVideo(t *testing.T) {
	casos := map[string]struct {
		nome, inicio string
		esperado     error
	}{
		"vazio":               {"a.mp4", "", ErrArquivoVazio},
		"extensão errada":     {"a.exe", mp4, ErrFormatoNaoSuportado},
		"sem extensão":        {"video", mp4, ErrFormatoNaoSuportado},
		"texto renomeado":     {"a.mp4", "isto não é vídeo", ErrFormatoNaoSuportado},
		"áudio WAV renomeado": {"a.avi", "RIFF\x00\x00\x00\x00WAVE", ErrFormatoNaoSuportado},
		"curto demais":        {"a.mp4", "\x00", ErrFormatoNaoSuportado},
	}
	for nome, caso := range casos {
		if _, err := NovoVideo(Dono{}, caso.nome, []byte(caso.inicio), time.Now()); !errors.Is(err, caso.esperado) {
			t.Errorf("%s: esperava %v, recebeu %v", nome, caso.esperado, err)
		}
	}
}

func TestLimparNome(t *testing.T) {
	for entrada, esperado := range map[string]string{
		"férias.mp4":              "férias.mp4",
		`C:\Videos\praia.mp4`:     "praia.mp4",
		"../../etc/passwd.mp4":    "passwd.mp4",
		"quebra\r\nlinha\x00.mp4": "quebralinha.mp4",
		"inv\xfflido.mp4":         "invlido.mp4",
	} {
		if got := limparNome(entrada); got != esperado {
			t.Errorf("%q: esperava %q, recebeu %q", entrada, esperado, got)
		}
	}
	longo := limparNome(strings.Repeat("é", 400) + ".mp4")
	if utf8.RuneCountInString(longo) != tamanhoMaximoNome || !strings.HasSuffix(longo, ".mp4") {
		t.Errorf("nome longo mal cortado: %d letras", utf8.RuneCountInString(longo))
	}
}
