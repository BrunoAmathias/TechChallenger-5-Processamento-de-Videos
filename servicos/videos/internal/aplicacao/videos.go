// Package aplicacao contém os casos de uso do serviço de vídeos.
package aplicacao

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
)

const tempoDeLimpeza = 30 * time.Second

// Arquivos guarda o conteúdo dos vídeos.
type Arquivos interface {
	// Gravar lê o conteúdo até o fim e devolve o tamanho gravado.
	Gravar(ctx context.Context, chave string, conteudo io.Reader) (int64, error)
	Apagar(ctx context.Context, chave string) error
}

// Repositorio guarda os dados dos vídeos.
type Repositorio interface {
	// Criar grava o vídeo e o pedido de processamento em uma única transação.
	Criar(ctx context.Context, video dominio.Video) error
	// Listar devolve os vídeos do usuário, do mais novo para o mais antigo.
	Listar(ctx context.Context, usuarioID uuid.UUID, limite int) ([]dominio.Video, error)
}

// Cache guarda listas prontas por pouco tempo. Uma falha nele nunca impede a operação.
type Cache interface {
	Ler(ctx context.Context, usuarioID uuid.UUID, limite int) (videos []dominio.Video, existe bool, err error)
	Gravar(ctx context.Context, usuarioID uuid.UUID, limite int, videos []dominio.Video) error
	Descartar(ctx context.Context, usuarioID uuid.UUID) error
}

// Videos reúne os casos de uso de envio e listagem.
type Videos struct {
	Arquivos      Arquivos
	Repositorio   Repositorio
	Cache         Cache
	Log           *slog.Logger
	TamanhoMaximo int64
	// AoCriar avisa que há um pedido novo para publicar. Não pode bloquear.
	AoCriar func()
}

// Enviar guarda o arquivo e registra o pedido de processamento. Quando ela devolve
// sem erro, o vídeo e o pedido estão gravados e o usuário pode ser avisado.
func (v *Videos) Enviar(ctx context.Context, dono dominio.Dono, nomeArquivo string, conteudo io.Reader) (dominio.Video, error) {
	inicio := make([]byte, dominio.TamanhoAssinatura)
	lidos, err := io.ReadFull(conteudo, inicio)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return dominio.Video{}, fmt.Errorf("ler o arquivo: %w", err)
	}
	inicio = inicio[:lidos]

	video, err := dominio.NovoVideo(dono, nomeArquivo, inicio, time.Now().UTC())
	if err != nil {
		return dominio.Video{}, err
	}
	completo := io.MultiReader(bytes.NewReader(inicio), conteudo)
	video.Tamanho, err = v.Arquivos.Gravar(ctx, video.ChaveOriginal(), &leitorLimitado{completo, v.TamanhoMaximo})
	if err != nil {
		return dominio.Video{}, fmt.Errorf("gravar o arquivo: %w", err)
	}

	if err := v.Repositorio.Criar(ctx, video); err != nil {
		// Sem o registro, ninguém encontraria o arquivo. O contexto original pode já ter
		// sido cancelado, por isso a limpeza usa outro.
		ctxLimpeza, cancelar := context.WithTimeout(context.WithoutCancel(ctx), tempoDeLimpeza)
		defer cancelar()
		if erroLimpeza := v.Arquivos.Apagar(ctxLimpeza, video.ChaveOriginal()); erroLimpeza != nil {
			v.Log.Error("arquivo sem registro não foi apagado", "chave", video.ChaveOriginal(), "erro", erroLimpeza)
		}
		return dominio.Video{}, fmt.Errorf("registrar o vídeo: %w", err)
	}

	v.AoCriar()
	if err := v.Cache.Descartar(ctx, dono.ID); err != nil {
		v.Log.Warn("cache não descartado", "erro", err)
	}
	v.Log.Info("vídeo recebido", "video_id", video.ID, "usuario_id", dono.ID, "tamanho", video.Tamanho)
	return video, nil
}

// Listar devolve os vídeos do usuário, do mais novo para o mais antigo.
func (v *Videos) Listar(ctx context.Context, usuarioID uuid.UUID, limite int) ([]dominio.Video, error) {
	videos, existe, err := v.Cache.Ler(ctx, usuarioID, limite)
	if err != nil {
		v.Log.Warn("cache indisponível, lendo do banco", "erro", err)
	}
	if existe {
		return videos, nil
	}
	videos, err = v.Repositorio.Listar(ctx, usuarioID, limite)
	if err != nil {
		return nil, fmt.Errorf("listar os vídeos: %w", err)
	}
	if err := v.Cache.Gravar(ctx, usuarioID, limite, videos); err != nil {
		v.Log.Warn("cache não gravado", "erro", err)
	}
	return videos, nil
}

// leitorLimitado falha quando o conteúdo passa do limite, em vez de cortá-lo.
type leitorLimitado struct {
	origem   io.Reader
	restante int64
}

func (l *leitorLimitado) Read(destino []byte) (int, error) {
	lidos, err := l.origem.Read(destino)
	l.restante -= int64(lidos)
	if l.restante < 0 {
		return 0, dominio.ErrArquivoGrande
	}
	return lidos, err
}
