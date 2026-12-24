// Package aplicacao contém os casos de uso do processador.
package aplicacao

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/dominio"
)

// Arquivos dá acesso aos vídeos enviados e aos .zip gerados.
type Arquivos interface {
	// Baixar copia o vídeo para o caminho informado, ou devolve dominio.ErrVideoNaoExiste.
	Baixar(ctx context.Context, chave, destino string) error
	// Gravar guarda o .zip à medida que ele é escrito. Se escrever falhar, nada fica guardado.
	Gravar(ctx context.Context, chave string, imagens int, escrever func(io.Writer) error) (dominio.Resultado, error)
	// Resultado procura um .zip já gerado.
	Resultado(ctx context.Context, chave string) (resultado dominio.Resultado, existe bool, err error)
}

// Extrator tira as imagens de um vídeo.
type Extrator interface {
	// Extrair grava as imagens na pasta e devolve os caminhos, em ordem. Devolve
	// dominio.ErrVideoIlegivel se o problema for do vídeo.
	Extrair(ctx context.Context, video, pasta string) ([]string, error)
}

// Eventos informa o andamento aos outros serviços.
type Eventos interface {
	Processando(ctx context.Context, pedido dominio.Pedido) error
	Concluido(ctx context.Context, pedido dominio.Pedido, resultado dominio.Resultado) error
	Falhou(ctx context.Context, pedido dominio.Pedido, explicacao dominio.Explicacao) error
}

// Processador transforma um vídeo em um .zip com as imagens dele.
type Processador struct {
	Arquivos Arquivos
	Extrator Extrator
	Eventos  Eventos
	Log      *slog.Logger
	// Pasta guarda os arquivos temporários.
	Pasta string
	// TempoMaximo limita a extração das imagens de cada vídeo.
	TempoMaximo time.Duration
	// Medir recebe o tempo gasto em cada vídeo concluído.
	Medir func(time.Duration)
}

// Processar atende um pedido. Quando devolve sem erro, o resultado ou a falha definitiva
// já foi informado. Com erro, o pedido deve ser repetido, e repetir é seguro.
func (p *Processador) Processar(ctx context.Context, pedido dominio.Pedido) error {
	inicio := time.Now()
	pronto, err := p.concluirSePronto(ctx, pedido)
	if pronto || err != nil {
		return err
	}
	if err := p.Eventos.Processando(ctx, pedido); err != nil {
		return err
	}
	p.Log.InfoContext(ctx, "processamento iniciado")

	resultado, err := p.gerar(ctx, pedido)
	if explicacao, definitivo := dominio.ExplicarDefinitiva(err); definitivo {
		p.Log.WarnContext(ctx, "vídeo com falha definitiva", "erro", err)
		return p.Eventos.Falhou(ctx, pedido, explicacao)
	}
	if err != nil {
		return err
	}
	duracao := time.Since(inicio)
	p.Medir(duracao)
	p.Log.InfoContext(ctx, "processamento concluído", "imagens", resultado.Imagens, "tamanho", resultado.Tamanho, "duracao", duracao.String())
	return p.Eventos.Concluido(ctx, pedido, resultado)
}

// Desistir atende um pedido que esgotou as tentativas.
func (p *Processador) Desistir(ctx context.Context, pedido dominio.Pedido) error {
	// O .zip pode ter ficado pronto, e só o aviso ter falhado.
	pronto, err := p.concluirSePronto(ctx, pedido)
	if pronto || err != nil {
		return err
	}
	p.Log.ErrorContext(ctx, "tentativas esgotadas")
	return p.Eventos.Falhou(ctx, pedido, dominio.TentativasEsgotadas)
}

func (p *Processador) concluirSePronto(ctx context.Context, pedido dominio.Pedido) (bool, error) {
	resultado, existe, err := p.Arquivos.Resultado(ctx, pedido.ChaveResultado())
	if err != nil {
		return false, fmt.Errorf("procurar o resultado: %w", err)
	}
	if !existe {
		return false, nil
	}
	return true, p.Eventos.Concluido(ctx, pedido, resultado)
}

func (p *Processador) gerar(ctx context.Context, pedido dominio.Pedido) (dominio.Resultado, error) {
	pasta, err := os.MkdirTemp(p.Pasta, "video-")
	if err != nil {
		return dominio.Resultado{}, err
	}
	defer func() {
		if err := os.RemoveAll(pasta); err != nil {
			p.Log.ErrorContext(ctx, "arquivos temporários não apagados", "pasta", pasta, "erro", err)
		}
	}()

	video, pastaImagens := filepath.Join(pasta, "original"), filepath.Join(pasta, "imagens")
	if err := os.Mkdir(pastaImagens, 0o700); err != nil {
		return dominio.Resultado{}, err
	}
	if err := p.Arquivos.Baixar(ctx, pedido.ChaveOriginal, video); err != nil {
		return dominio.Resultado{}, fmt.Errorf("baixar o vídeo: %w", err)
	}
	imagens, err := p.extrair(ctx, video, pastaImagens)
	if err != nil {
		return dominio.Resultado{}, fmt.Errorf("extrair as imagens: %w", err)
	}
	resultado, err := p.Arquivos.Gravar(ctx, pedido.ChaveResultado(), len(imagens), func(destino io.Writer) error {
		return compactar(destino, imagens)
	})
	if err != nil {
		return dominio.Resultado{}, fmt.Errorf("gravar o .zip: %w", err)
	}
	return resultado, nil
}

func (p *Processador) extrair(ctx context.Context, video, pasta string) ([]string, error) {
	ctxExtracao, cancelar := context.WithTimeout(ctx, p.TempoMaximo)
	defer cancelar()
	imagens, err := p.Extrator.Extrair(ctxExtracao, video, pasta)
	// Se o contexto de fora também acabou, foi o serviço que parou, e não o vídeo que demorou.
	if err != nil && errors.Is(ctxExtracao.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return nil, dominio.ErrTempoEsgotado
	}
	return imagens, err
}

func compactar(destino io.Writer, arquivos []string) error {
	compactado := zip.NewWriter(destino)
	for _, caminho := range arquivos {
		if err := acrescentar(compactado, caminho); err != nil {
			return err
		}
	}
	return compactado.Close()
}

func acrescentar(compactado *zip.Writer, caminho string) error {
	arquivo, err := os.Open(caminho) //nolint:gosec // caminho criado pelo próprio serviço
	if err != nil {
		return err
	}
	defer arquivo.Close() //nolint:errcheck // aberto só para leitura
	// O PNG já é compactado: tentar de novo só gastaria CPU.
	entrada, err := compactado.CreateHeader(&zip.FileHeader{Name: filepath.Base(caminho), Method: zip.Store, Modified: time.Now()})
	if err != nil {
		return err
	}
	_, err = io.Copy(entrada, arquivo)
	return err
}
