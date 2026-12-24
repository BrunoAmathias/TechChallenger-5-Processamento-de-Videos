// Package ffmpeg extrai imagens de vídeos com o programa ffmpeg.
package ffmpeg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/dominio"
)

const (
	umaPorSegundo = "fps=1"
	limiteDoErro  = 2 << 10
)

// Extrator implementa aplicacao.Extrator.
type Extrator struct{}

// Extrair grava uma imagem PNG por segundo de vídeo. De um vídeo curto demais para isso,
// grava a primeira imagem.
func (Extrator) Extrair(ctx context.Context, video, pasta string) ([]string, error) {
	imagens, err := executar(ctx, video, pasta, "-vf", umaPorSegundo)
	if err == nil && len(imagens) == 0 {
		imagens, err = executar(ctx, video, pasta, "-frames:v", "1")
	}
	if err != nil {
		return nil, err
	}
	if len(imagens) == 0 {
		return nil, fmt.Errorf("%w: nenhuma imagem encontrada", dominio.ErrVideoIlegivel)
	}
	return imagens, nil
}

func executar(ctx context.Context, video, pasta string, selecao ...string) ([]string, error) {
	// Só arquivos locais: um vídeo malicioso não pode fazer o ffmpeg acessar a rede.
	argumentos := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-protocol_whitelist", "file", "-i", "file:" + video}
	argumentos = append(argumentos, selecao...)
	argumentos = append(argumentos, filepath.Join(pasta, "frame_%04d.png"))

	comando := exec.CommandContext(ctx, "ffmpeg", argumentos...) //nolint:gosec // sem shell, e os caminhos são criados pelo serviço
	comando.WaitDelay = 5 * time.Second
	saida := &fimDaSaida{}
	comando.Stderr = saida
	if err := comando.Run(); err != nil {
		return nil, classificar(ctx, err, saida.String())
	}
	imagens, err := filepath.Glob(filepath.Join(pasta, "*.png"))
	if err != nil {
		return nil, err
	}
	// A partir da imagem 10000 o nome cresce, e a ordem alfabética deixa de servir.
	slices.SortFunc(imagens, func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	return imagens, nil
}

// classificar separa o defeito do vídeo, que é definitivo, dos problemas do ambiente.
func classificar(ctx context.Context, err error, saida string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var encerrado *exec.ExitError
	naoTerminou := !errors.As(err, &encerrado) || encerrado.ExitCode() < 0 // não iniciou ou foi morto
	if naoTerminou || strings.Contains(saida, "No space left on device") {
		return fmt.Errorf("ffmpeg interrompido: %w: %s", err, saida)
	}
	return fmt.Errorf("%w: %w: %s", dominio.ErrVideoIlegivel, err, saida)
}

// fimDaSaida guarda só o final do que o ffmpeg escreve, porque um vídeo corrompido pode
// gerar uma mensagem por quadro.
type fimDaSaida struct{ bytes []byte }

func (f *fimDaSaida) Write(trecho []byte) (int, error) {
	f.bytes = append(f.bytes, trecho...)
	if sobra := len(f.bytes) - limiteDoErro; sobra > 0 {
		f.bytes = append(f.bytes[:0], f.bytes[sobra:]...)
	}
	return len(trecho), nil
}

func (f *fimDaSaida) String() string { return string(bytes.TrimSpace(f.bytes)) }
