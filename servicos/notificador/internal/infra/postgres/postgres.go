// Package postgres guarda no PostgreSQL os avisos já enviados.
package postgres

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Avisos implementa aplicacao.Registro.
type Avisos struct{ Conexoes *pgxpool.Pool }

// UmaVez grava o registro e envia o aviso na mesma transação. Se o envio falhar, o
// registro é desfeito. Outra cópia do serviço que tente avisar o mesmo vídeo fica
// esperando o fim desta transação.
//
// Resta um caso de aviso repetido: o serviço cair entre o envio e o fim da transação.
func (a Avisos) UmaVez(ctx context.Context, videoID uuid.UUID, enviar func() error) (bool, error) {
	chamou := false
	err := pgx.BeginFunc(ctx, a.Conexoes, func(tx pgx.Tx) error {
		resultado, err := tx.Exec(ctx, `INSERT INTO avisos (video_id) VALUES ($1) ON CONFLICT DO NOTHING`, videoID.String())
		if err != nil || resultado.RowsAffected() == 0 {
			return err
		}
		chamou = true
		return enviar()
	})
	return chamou, err
}
