// Package eventos liga o processador à fila de pedidos e publica o andamento.
package eventos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/mensageria"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/dominio"
)

// videoEnviado é o corpo do evento publicado pelo serviço de vídeos.
type videoEnviado struct {
	VideoID       string `json:"video_id"`
	UsuarioID     string `json:"usuario_id"`
	UsuarioEmail  string `json:"usuario_email"`
	NomeArquivo   string `json:"nome_arquivo"`
	ChaveOriginal string `json:"chave_original"`
}

type videoProcessando struct {
	VideoID string `json:"video_id"`
}

type videoConcluido struct {
	VideoID        string `json:"video_id"`
	ChaveResultado string `json:"chave_resultado"`
	Tamanho        int64  `json:"tamanho"`
	Imagens        int    `json:"imagens"`
}

// videoFalhou leva os dados do usuário para que o notificador não consulte outro serviço.
type videoFalhou struct {
	VideoID      string `json:"video_id"`
	UsuarioID    string `json:"usuario_id"`
	UsuarioEmail string `json:"usuario_email"`
	NomeArquivo  string `json:"nome_arquivo"`
	Motivo       string `json:"motivo"`
	Orientacao   string `json:"orientacao"`
}

// Publicador implementa aplicacao.Eventos.
type Publicador struct {
	Enviar func(ctx context.Context, tipo string, corpo []byte) error
}

// Processando informa que o trabalho começou.
func (p Publicador) Processando(ctx context.Context, pedido dominio.Pedido) error {
	return p.publicar(ctx, "video.processando", videoProcessando{pedido.VideoID})
}

// Concluido informa onde está o resultado.
func (p Publicador) Concluido(ctx context.Context, pedido dominio.Pedido, resultado dominio.Resultado) error {
	return p.publicar(ctx, "video.concluido", videoConcluido{pedido.VideoID, resultado.Chave, resultado.Tamanho, resultado.Imagens})
}

// Falhou informa uma falha definitiva, com a explicação para o usuário.
func (p Publicador) Falhou(ctx context.Context, pedido dominio.Pedido, explicacao dominio.Explicacao) error {
	return p.publicar(ctx, "video.falhou", videoFalhou{pedido.VideoID, pedido.UsuarioID, pedido.UsuarioEmail, pedido.NomeArquivo, explicacao.Motivo, explicacao.Orientacao})
}

func (p Publicador) publicar(ctx context.Context, tipo string, evento any) error {
	corpo, err := json.Marshal(evento)
	if err != nil {
		return err
	}
	if err := p.Enviar(ctx, tipo, corpo); err != nil {
		return fmt.Errorf("%w: %w", mensageria.ErrIndisponivel, err)
	}
	return nil
}

// AoReceber adapta um caso de uso para tratar as mensagens da fila. A função disponivel
// diz se as dependências respondem: sem elas, a falha não é do pedido.
func AoReceber(log *slog.Logger, atender func(context.Context, dominio.Pedido) error, disponivel func(context.Context) error) func(context.Context, string, []byte) error {
	return func(ctx context.Context, _ string, corpo []byte) error {
		var evento videoEnviado
		if err := json.Unmarshal(corpo, &evento); err != nil || evento.VideoID == "" || evento.UsuarioID == "" {
			// Sem saber qual é o vídeo, não há o que repetir nem a quem avisar.
			log.ErrorContext(ctx, "pedido ilegível descartado", "corpo", string(corpo), "erro", err)
			return nil
		}
		err := atender(ctx, dominio.Pedido(evento))
		if err == nil || errors.Is(err, mensageria.ErrIndisponivel) || ctx.Err() != nil {
			return err
		}
		if erroDependencia := disponivel(ctx); erroDependencia != nil {
			return fmt.Errorf("%w: %w (%w)", mensageria.ErrIndisponivel, err, erroDependencia)
		}
		return err
	}
}
