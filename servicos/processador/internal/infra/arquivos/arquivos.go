// Package arquivos liga o processador ao armazenamento de vídeos e resultados.
package arquivos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/armazenamento"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/dominio"
)

const dadoImagens = "imagens" // quantidade de imagens, gravada junto com o .zip

// Arquivos implementa aplicacao.Arquivos.
type Arquivos struct {
	Videos     *armazenamento.Balde
	Resultados *armazenamento.Balde
}

// Baixar copia o vídeo para o caminho informado.
func (a Arquivos) Baixar(ctx context.Context, chave, destino string) (err error) {
	origem, err := a.Videos.Ler(ctx, chave)
	if errors.Is(err, armazenamento.ErrNaoExiste) {
		return dominio.ErrVideoNaoExiste
	}
	if err != nil {
		return err
	}
	defer origem.Close()                                                           //nolint:errcheck // aberto só para leitura
	arquivo, err := os.OpenFile(destino, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // caminho criado pelo próprio serviço
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, arquivo.Close()) }()
	_, err = io.Copy(arquivo, origem)
	return err
}

// Gravar envia o .zip enquanto ele é escrito, sem ocupar disco com uma cópia inteira.
func (a Arquivos) Gravar(ctx context.Context, chave string, imagens int, escrever func(io.Writer) error) (dominio.Resultado, error) {
	leitura, escrita := io.Pipe()
	go func() { escrita.CloseWithError(escrever(escrita)) }()
	tamanho, err := a.Resultados.GravarComDados(ctx, chave, leitura, map[string]string{dadoImagens: strconv.Itoa(imagens)})
	_ = leitura.CloseWithError(err) // libera quem escreve, se o envio parou antes do fim
	return dominio.Resultado{Chave: chave, Tamanho: tamanho, Imagens: imagens}, err
}

// Resultado procura um .zip já gerado.
func (a Arquivos) Resultado(ctx context.Context, chave string) (dominio.Resultado, bool, error) {
	info, err := a.Resultados.Consultar(ctx, chave)
	if errors.Is(err, armazenamento.ErrNaoExiste) {
		return dominio.Resultado{}, false, nil
	}
	if err != nil {
		return dominio.Resultado{}, false, err
	}
	imagens, err := strconv.Atoi(info.Dados[dadoImagens])
	if err != nil {
		return dominio.Resultado{}, false, fmt.Errorf("quantidade de imagens de %s: %w", chave, err)
	}
	return dominio.Resultado{Chave: chave, Tamanho: info.Tamanho, Imagens: imagens}, true, nil
}

// Verificar confirma o acesso aos dois baldes.
func (a Arquivos) Verificar(ctx context.Context) error {
	return errors.Join(a.Videos.Verificar(ctx), a.Resultados.Verificar(ctx))
}
