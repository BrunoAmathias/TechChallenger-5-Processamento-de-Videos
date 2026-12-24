// Package eventos troca eventos com os outros serviços pelo RabbitMQ.
package eventos

import (
	"context"
	"log/slog"
	"time"
)

const tamanhoDoLote = 50

// Pendentes entrega os eventos ainda não publicados e apaga os que forem aceitos.
type Pendentes interface {
	Publicar(ctx context.Context, limite int, publicar func(tipo string, corpo []byte) error) (int, error)
}

// Despachante leva os eventos do banco para o RabbitMQ. Enquanto a fila estiver fora do
// ar, os eventos continuam no banco e ele tenta de novo a cada intervalo.
type Despachante struct {
	pendentes Pendentes
	enviar    func(ctx context.Context, tipo string, corpo []byte) error
	intervalo time.Duration
	log       *slog.Logger
	aviso     chan struct{}
}

// NovoDespachante prepara o despachante. A função enviar só pode devolver nil quando o
// evento estiver guardado em uma fila.
func NovoDespachante(pendentes Pendentes, enviar func(ctx context.Context, tipo string, corpo []byte) error, intervalo time.Duration, log *slog.Logger) *Despachante {
	return &Despachante{pendentes, enviar, intervalo, log, make(chan struct{}, 1)}
}

// Avisar pede uma publicação imediata, sem esperar o intervalo. Não bloqueia.
func (d *Despachante) Avisar() {
	select {
	case d.aviso <- struct{}{}:
	default: // já há um aviso pendente, que incluirá este evento
	}
}

// Executar publica até o contexto ser cancelado.
func (d *Despachante) Executar(ctx context.Context) {
	relogio := time.NewTicker(d.intervalo)
	defer relogio.Stop()

	falhando := false
	for {
		err := d.esvaziar(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil && !falhando: // registra a mudança de estado, não cada tentativa
			d.log.Error("publicação interrompida, os eventos continuam no banco", "erro", err)
		case err == nil && falhando:
			d.log.Info("publicação retomada")
		}
		falhando = err != nil

		aviso := d.aviso
		if falhando {
			aviso = nil // espera o intervalo, para não insistir a cada envio
		}
		select {
		case <-ctx.Done():
			return
		case <-aviso:
		case <-relogio.C:
		}
	}
}

func (d *Despachante) esvaziar(ctx context.Context) error {
	for {
		publicados, err := d.pendentes.Publicar(ctx, tamanhoDoLote, func(tipo string, corpo []byte) error {
			return d.enviar(ctx, tipo, corpo)
		})
		if err != nil {
			return err
		}
		if publicados < tamanhoDoLote {
			return nil
		}
	}
}
