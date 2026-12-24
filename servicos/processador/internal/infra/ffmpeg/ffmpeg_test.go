package ffmpeg

import (
	"context"
	"errors"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/dominio"
)

// gerarVideo cria um vídeo de teste com a duração informada.
func gerarVideo(t *testing.T, nome, duracao string) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg não instalado")
	}
	caminho := filepath.Join(t.TempDir(), nome)
	saida, err := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x120:duration="+duracao, caminho).CombinedOutput()
	if err != nil {
		t.Fatalf("gerar vídeo: %v: %s", err, saida)
	}
	return caminho
}

func TestExtrairUmaImagemPorSegundo(t *testing.T) {
	for _, caso := range []struct {
		nome, duracao string
		imagens       int
	}{{"a.mp4", "3", 3}, {"a.avi", "2", 2}, {"curto.mkv", "0.2", 1}} {
		t.Run(caso.nome, func(t *testing.T) {
			imagens, err := Extrator{}.Extrair(t.Context(), gerarVideo(t, caso.nome, caso.duracao), t.TempDir())
			if err != nil || len(imagens) != caso.imagens {
				t.Fatalf("esperava %d imagens, recebeu %v (%v)", caso.imagens, imagens, err)
			}
			arquivo, err := os.Open(imagens[0])
			if err != nil {
				t.Fatal(err)
			}
			defer arquivo.Close() //nolint:errcheck // teste
			if imagem, err := png.DecodeConfig(arquivo); err != nil || imagem.Width != 160 {
				t.Errorf("imagem inválida: %+v (%v)", imagem, err)
			}
		})
	}
}

func TestExtrairReconheceVideoCorrompido(t *testing.T) {
	inteiro := gerarVideo(t, "a.mp4", "2")
	conteudo, err := os.ReadFile(inteiro)
	if err != nil {
		t.Fatal(err)
	}
	cortado := filepath.Join(t.TempDir(), "cortado.mp4")
	if err := os.WriteFile(cortado, conteudo[:len(conteudo)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (Extrator{}).Extrair(t.Context(), cortado, t.TempDir()); !errors.Is(err, dominio.ErrVideoIlegivel) {
		t.Errorf("esperava vídeo ilegível, recebeu %v", err)
	}
}

func TestExtrairNaoCulpaOVideoPorProblemaDoAmbiente(t *testing.T) {
	video := gerarVideo(t, "a.mp4", "1")

	ctx, cancelar := context.WithTimeout(t.Context(), time.Nanosecond)
	defer cancelar()
	if _, err := (Extrator{}).Extrair(ctx, video, t.TempDir()); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("esperava o prazo esgotado, recebeu %v", err)
	}

	t.Setenv("PATH", t.TempDir())
	if _, err := (Extrator{}).Extrair(t.Context(), video, t.TempDir()); err == nil || errors.Is(err, dominio.ErrVideoIlegivel) {
		t.Errorf("sem o ffmpeg, o vídeo não é o culpado: %v", err)
	}
}

func TestFimDaSaidaGuardaSoOFinal(t *testing.T) {
	var saida fimDaSaida
	for range 1000 {
		if _, err := saida.Write([]byte("aviso repetido\n")); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = saida.Write([]byte("motivo real\n"))
	if texto := saida.String(); len(texto) > limiteDoErro || !strings.HasSuffix(texto, "motivo real") {
		t.Errorf("saída inesperada, com %d bytes", len(texto))
	}
}
