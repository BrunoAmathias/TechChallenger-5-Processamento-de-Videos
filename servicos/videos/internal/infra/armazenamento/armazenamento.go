// Package armazenamento guarda os vídeos em um serviço compatível com S3.
package armazenamento

import (
	"context"
	"fmt"
	"io"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// O tamanho do vídeo não é conhecido de antemão, então o envio é feito em partes. Cada
// envio em andamento ocupa uma parte de memória. Com 16 MiB, o máximo é de 156 GiB.
const tamanhoDaParte = 16 << 20

// S3 implementa aplicacao.Arquivos.
type S3 struct {
	cliente *minio.Client
	balde   string
}

// Config são os dados de acesso ao armazenamento.
type Config struct {
	Endereco string // máquina e porta, sem protocolo
	Seguro   bool   // usa HTTPS
	Regiao   string
	Chave    string
	Segredo  string
	Balde    string
}

// Novo prepara o cliente, sem conectar.
func Novo(cfg Config) (*S3, error) {
	cliente, err := minio.New(cfg.Endereco, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.Chave, cfg.Segredo, ""),
		Secure: cfg.Seguro,
		Region: cfg.Regiao,
	})
	if err != nil {
		return nil, fmt.Errorf("configurar o armazenamento: %w", err)
	}
	return &S3{cliente, cfg.Balde}, nil
}

// Gravar envia o conteúdo. Se a leitura falhar no meio, nada fica gravado.
func (s *S3) Gravar(ctx context.Context, chave string, conteudo io.Reader) (int64, error) {
	info, err := s.cliente.PutObject(ctx, s.balde, chave, conteudo, -1, minio.PutObjectOptions{
		PartSize:    tamanhoDaParte,
		ContentType: "application/octet-stream",
	})
	return info.Size, err
}

// Apagar remove o arquivo. Apagar o que não existe não é erro.
func (s *S3) Apagar(ctx context.Context, chave string) error {
	return s.cliente.RemoveObject(ctx, s.balde, chave, minio.RemoveObjectOptions{})
}

// Verificar confirma que o balde existe e que as credenciais são aceitas.
func (s *S3) Verificar(ctx context.Context) error {
	existe, err := s.cliente.BucketExists(ctx, s.balde)
	if err != nil {
		return err
	}
	if !existe {
		return fmt.Errorf("o balde %q não existe", s.balde)
	}
	return nil
}
