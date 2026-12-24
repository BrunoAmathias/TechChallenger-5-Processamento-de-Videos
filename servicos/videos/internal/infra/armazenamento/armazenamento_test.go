package armazenamento

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"
	"uuid"

	"github.com/minio/minio-go/v7"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
)

func abrir(t *testing.T, balde string) *S3 {
	t.Helper()
	s3, err := Novo(Config{
		Endereco: ambienteteste.Variavel(t, "TESTE_ARMAZENAMENTO_ENDERECO"), Regiao: "us-east-1",
		Chave:   ambienteteste.Variavel(t, "TESTE_ARMAZENAMENTO_CHAVE"),
		Segredo: ambienteteste.Variavel(t, "TESTE_ARMAZENAMENTO_SEGREDO"), Balde: balde,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s3
}

func TestGravarEApagar(t *testing.T) {
	s3 := abrir(t, "videos")
	chave := uuid.New().String()
	conteudo := bytes.Repeat([]byte("0123456789abcdef"), (tamanhoDaParte+1024)/16) // mais de uma parte

	tamanho, err := s3.Gravar(t.Context(), chave, bytes.NewReader(conteudo))
	if err != nil || tamanho != int64(len(conteudo)) {
		t.Fatalf("esperava %d bytes, gravou %d (%v)", len(conteudo), tamanho, err)
	}
	objeto, err := s3.cliente.GetObject(t.Context(), "videos", chave, minio.GetObjectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if lido, err := io.ReadAll(objeto); err != nil || !bytes.Equal(lido, conteudo) {
		t.Errorf("conteúdo lido diferente do gravado (%v)", err)
	}

	for range 2 { // apagar de novo não é erro
		if err := s3.Apagar(t.Context(), chave); err != nil {
			t.Fatal(err)
		}
	}
	if existe(t, s3, chave) {
		t.Error("o arquivo deveria ter sido apagado")
	}
}

func TestGravarNaoDeixaArquivoPelaMetade(t *testing.T) {
	s3 := abrir(t, "videos")
	chave, falha := uuid.New().String(), errors.New("conexão perdida")
	conteudo := io.MultiReader(bytes.NewReader(make([]byte, tamanhoDaParte+1)), iotest.ErrReader(falha))

	if _, err := s3.Gravar(t.Context(), chave, conteudo); !errors.Is(err, falha) {
		t.Fatalf("esperava a falha de leitura, recebeu %v", err)
	}
	if existe(t, s3, chave) {
		t.Error("não deveria existir arquivo")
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

func existe(t *testing.T, s3 *S3, chave string) bool {
	t.Helper()
	_, err := s3.cliente.StatObject(t.Context(), s3.balde, chave, minio.StatObjectOptions{})
	if err != nil && minio.ToErrorResponse(err).Code != "NoSuchKey" {
		t.Fatal(err)
	}
	return err == nil
}
