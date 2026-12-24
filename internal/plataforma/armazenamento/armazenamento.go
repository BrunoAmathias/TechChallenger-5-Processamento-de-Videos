// Package armazenamento guarda arquivos em um serviço compatível com S3.
package armazenamento

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
)

// O tamanho do arquivo não é conhecido de antemão, então o envio é feito em partes. Cada
// envio em andamento ocupa uma parte de memória. Com 16 MiB, o máximo é de 156 GiB.
const tamanhoDaParte = 16 << 20

// ErrNaoExiste indica que não há arquivo com a chave pedida.
var ErrNaoExiste = errors.New("o arquivo não existe no armazenamento")

// Config são os dados de acesso ao armazenamento.
type Config struct {
	Endereco string // máquina e porta, sem protocolo
	Seguro   bool   // usa HTTPS
	Regiao   string
	Chave    string
	Segredo  string
}

// LerConfig lê as variáveis ARMAZENAMENTO_*.
func LerConfig(cfg *config.Leitor) Config {
	return Config{
		Endereco: cfg.Obrigatoria("ARMAZENAMENTO_ENDERECO"),
		Seguro:   cfg.Opcional("ARMAZENAMENTO_SEGURO", "sim") != "nao",
		Regiao:   cfg.Opcional("ARMAZENAMENTO_REGIAO", "us-east-1"),
		Chave:    cfg.Obrigatoria("ARMAZENAMENTO_CHAVE"),
		Segredo:  cfg.Obrigatoria("ARMAZENAMENTO_SEGREDO"),
	}
}

// Balde dá acesso aos arquivos de um balde.
type Balde struct {
	cliente *minio.Client
	nome    string
}

// Info descreve um arquivo guardado.
type Info struct {
	Tamanho int64
	// Dados são informações curtas gravadas com o arquivo.
	Dados map[string]string
}

// Abrir prepara o acesso ao balde, sem conectar.
func Abrir(cfg Config, balde string) (*Balde, error) {
	cliente, err := minio.New(cfg.Endereco, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.Chave, cfg.Segredo, ""),
		Secure: cfg.Seguro,
		Region: cfg.Regiao,
	})
	if err != nil {
		return nil, fmt.Errorf("configurar o armazenamento: %w", err)
	}
	return &Balde{cliente, balde}, nil
}

// Gravar envia o conteúdo e devolve o tamanho gravado. Se a leitura falhar no meio, nada
// fica gravado. Se a chave já existir, o arquivo é substituído.
func (b *Balde) Gravar(ctx context.Context, chave string, conteudo io.Reader) (int64, error) {
	return b.GravarComDados(ctx, chave, conteudo, nil)
}

// GravarComDados faz o mesmo que Gravar e guarda informações junto com o arquivo. Os
// nomes devem ter só letras minúsculas e números.
func (b *Balde) GravarComDados(ctx context.Context, chave string, conteudo io.Reader, dados map[string]string) (int64, error) {
	info, err := b.cliente.PutObject(ctx, b.nome, chave, conteudo, -1, minio.PutObjectOptions{
		PartSize:     tamanhoDaParte,
		ContentType:  "application/octet-stream",
		UserMetadata: dados,
	})
	return info.Size, err
}

// Consultar devolve a descrição do arquivo, ou ErrNaoExiste.
func (b *Balde) Consultar(ctx context.Context, chave string) (Info, error) {
	objeto, err := b.cliente.StatObject(ctx, b.nome, chave, minio.StatObjectOptions{})
	if err != nil {
		return Info{}, traduzir(err)
	}
	dados := make(map[string]string, len(objeto.UserMetadata))
	for nome, valor := range objeto.UserMetadata {
		dados[strings.ToLower(nome)] = valor // os nomes viajam em cabeçalhos HTTP
	}
	return Info{Tamanho: objeto.Size, Dados: dados}, nil
}

// Ler abre o arquivo para leitura, ou devolve ErrNaoExiste. Quem chama deve fechá-lo.
func (b *Balde) Ler(ctx context.Context, chave string) (io.ReadSeekCloser, error) {
	objeto, err := b.cliente.GetObject(ctx, b.nome, chave, minio.GetObjectOptions{})
	if err != nil {
		return nil, traduzir(err)
	}
	// GetObject só faz a chamada na primeira leitura. Stat antecipa os erros.
	if _, err := objeto.Stat(); err != nil {
		return nil, errors.Join(traduzir(err), objeto.Close())
	}
	return objeto, nil
}

// Apagar remove o arquivo. Apagar o que não existe não é erro.
func (b *Balde) Apagar(ctx context.Context, chave string) error {
	return b.cliente.RemoveObject(ctx, b.nome, chave, minio.RemoveObjectOptions{})
}

// Verificar confirma que o balde existe e que as credenciais são aceitas.
func (b *Balde) Verificar(ctx context.Context) error {
	existe, err := b.cliente.BucketExists(ctx, b.nome)
	if err != nil {
		return err
	}
	if !existe {
		return fmt.Errorf("o balde %q não existe", b.nome)
	}
	return nil
}

func traduzir(err error) error {
	if minio.ToErrorResponse(err).Code == "NoSuchKey" {
		return ErrNaoExiste
	}
	return err
}
