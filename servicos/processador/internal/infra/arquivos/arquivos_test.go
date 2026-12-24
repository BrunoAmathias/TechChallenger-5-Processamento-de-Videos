package arquivos

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/armazenamento"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/dominio"
)

func abrir(t *testing.T) Arquivos {
	t.Helper()
	cfg := armazenamento.Config{
		Endereco: ambienteteste.Variavel(t, "TESTE_ARMAZENAMENTO_ENDERECO"), Regiao: "us-east-1",
		Chave:   ambienteteste.Variavel(t, "TESTE_ARMAZENAMENTO_CHAVE"),
		Segredo: ambienteteste.Variavel(t, "TESTE_ARMAZENAMENTO_SEGREDO"),
	}
	videos, erroVideos := armazenamento.Abrir(cfg, "videos")
	resultados, erroResultados := armazenamento.Abrir(cfg, "resultados")
	a := Arquivos{videos, resultados}
	if err := errors.Join(erroVideos, erroResultados, a.Verificar(t.Context())); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestBaixar(t *testing.T) {
	a, chave, destino := abrir(t), uuid.New().String(), filepath.Join(t.TempDir(), "video")
	if err := a.Baixar(t.Context(), chave, destino); !errors.Is(err, dominio.ErrVideoNaoExiste) {
		t.Errorf("esperava vídeo inexistente, recebeu %v", err)
	}
	if _, err := a.Videos.Gravar(t.Context(), chave, strings.NewReader("conteúdo")); err != nil {
		t.Fatal(err)
	}
	if err := a.Baixar(t.Context(), chave, destino); err != nil {
		t.Fatal(err)
	}
	if lido, err := os.ReadFile(destino); err != nil || string(lido) != "conteúdo" {
		t.Errorf("conteúdo diferente: %q (%v)", lido, err)
	}
}

func TestGravarEncontraOResultadoDepois(t *testing.T) {
	a, chave := abrir(t), uuid.New().String()
	if _, existe, err := a.Resultado(t.Context(), chave); err != nil || existe {
		t.Fatalf("não deveria existir: %v (%v)", existe, err)
	}

	falha := errors.New("falha ao compactar")
	_, err := a.Gravar(t.Context(), chave, 7, func(destino io.Writer) error {
		_, _ = io.WriteString(destino, "pela metade")
		return falha
	})
	if !errors.Is(err, falha) {
		t.Errorf("esperava a falha, recebeu %v", err)
	}
	if _, existe, _ := a.Resultado(t.Context(), chave); existe {
		t.Error("um .zip pela metade não pode ficar guardado")
	}

	gravado, err := a.Gravar(t.Context(), chave, 7, func(destino io.Writer) error {
		_, err := io.WriteString(destino, "zip")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	lido, existe, err := a.Resultado(t.Context(), chave)
	if err != nil || !existe || lido != gravado || lido.Imagens != 7 || lido.Tamanho != 3 {
		t.Errorf("resultado diferente: gravou %+v, leu %+v (%v)", gravado, lido, err)
	}
}
