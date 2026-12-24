// Package aplicacao contém os casos de uso do notificador.
package aplicacao

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/internal/dominio"
)

// Registro lembra quais vídeos já foram avisados.
type Registro interface {
	// UmaVez chama enviar se o vídeo ainda não foi avisado, e só o registra se enviar não
	// falhar. Chamadas simultâneas para o mesmo vídeo esperam umas pelas outras.
	UmaVez(ctx context.Context, videoID uuid.UUID, enviar func() error) (chamou bool, err error)
}

// Carteiro entrega o aviso ao usuário.
type Carteiro interface {
	// Enviar devolve dominio.ErrDestinatarioRecusado se o endereço não puder receber.
	Enviar(ctx context.Context, falha dominio.Falha) error
}

// Notificador avisa o usuário sobre vídeos que falharam.
type Notificador struct {
	Registro Registro
	Carteiro Carteiro
	Log      *slog.Logger
}

// Avisar envia um único aviso por vídeo. Com erro, deve ser chamado de novo.
func (n *Notificador) Avisar(ctx context.Context, falha dominio.Falha) error {
	log := n.Log.With("video_id", falha.VideoID)
	chamou, err := n.Registro.UmaVez(ctx, falha.VideoID, func() error {
		err := n.Carteiro.Enviar(ctx, falha)
		if errors.Is(err, dominio.ErrDestinatarioRecusado) {
			log.Error("aviso não entregue", "erro", err)
			return nil // registra, para não tentar de novo
		}
		if err == nil {
			log.Info("aviso enviado")
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("avisar o usuário: %w", err)
	}
	if !chamou {
		log.Info("aviso repetido ignorado")
	}
	return nil
}
