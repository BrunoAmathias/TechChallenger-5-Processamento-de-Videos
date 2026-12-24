package armazenamento

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
)

func abrir(t *testing.T, nome string) *Balde {
	t.Helper()
	for _, variavel := range []string{"ENDERECO", "CHAVE", "SEGREDO"} {
		t.Setenv("ARMAZENAMENTO_"+variavel, ambienteteste.Variavel(t, "TESTE_ARMAZENAMENTO_"+variavel))
	}
	t.Setenv("ARMAZENAMENTO_SEGURO", "nao")
	var leitor config.Leitor
	balde, err := Abrir(LerConfig(&leitor), nome)
	if err := errors.Join(err, leitor.Erro()); err != nil {
		t.Fatal(err)
	}
	return balde
}

func TestGravarLerEApagar(t *testing.T) {
	balde := abrir(t, "videos")
	chave := uuid.New().String()
	conteudo := bytes.Repeat([]byte("0123456789abcdef"), (tamanhoDaParte+1024)/16) // mais de uma parte

	tamanho, err := balde.GravarComDados(t.Context(), chave, bytes.NewReader(conteudo), map[string]string{"imagens": "12"})
	if err != nil || tamanho != int64(len(conteudo)) {
		t.Fatalf("esperava %d bytes, gravou %d (%v)", len(conteudo), tamanho, err)
	}
	info, err := balde.Consultar(t.Context(), chave)
	if err != nil || info.Tamanho != tamanho || info.Dados["imagens"] != "12" {
		t.Errorf("descrição inesperada: %+v (%v)", info, err)
	}
	arquivo, err := balde.Ler(t.Context(), chave)
	if err != nil {
		t.Fatal(err)
	}
	defer arquivo.Close() //nolint:errcheck // teste
	if lido, err := io.ReadAll(arquivo); err != nil || !bytes.Equal(lido, conteudo) {
		t.Errorf("conteúdo lido diferente do gravado (%v)", err)
	}

	for range 2 { // apagar de novo não é erro
		if err := balde.Apagar(t.Context(), chave); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := balde.Consultar(t.Context(), chave); !errors.Is(err, ErrNaoExiste) {
		t.Errorf("consultar: esperava ErrNaoExiste, recebeu %v", err)
	}
	if _, err := balde.Ler(t.Context(), chave); !errors.Is(err, ErrNaoExiste) {
		t.Errorf("ler: esperava ErrNaoExiste, recebeu %v", err)
	}
}

func TestGravarNaoDeixaArquivoPelaMetade(t *testing.T) {
	balde := abrir(t, "videos")
	chave, falha := uuid.New().String(), errors.New("conexão perdida")
	conteudo := io.MultiReader(bytes.NewReader(make([]byte, tamanhoDaParte+1)), iotest.ErrReader(falha))

	if _, err := balde.Gravar(t.Context(), chave, conteudo); !errors.Is(err, falha) {
		t.Fatalf("esperava a falha de leitura, recebeu %v", err)
	}
	if _, err := balde.Consultar(t.Context(), chave); !errors.Is(err, ErrNaoExiste) {
		t.Errorf("não deveria existir arquivo: %v", err)
	}
}

func TestVerificar(t *testing.T) {
	if err := abrir(t, "videos").Verificar(t.Context()); err != nil {
		t.Errorf("não esperava erro: %v", err)
	}
	if err := abrir(t, "inexistente").Verificar(t.Context()); err == nil {
		t.Error("esperava erro com balde inexistente")
	}
}
