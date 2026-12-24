// Package banco abre a conexão com o PostgreSQL e aplica as migrações dos serviços.
package banco

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// travaDeMigracao impede que duas cópias do mesmo serviço migrem o banco ao mesmo tempo.
const travaDeMigracao = 5_2026

// Abrir conecta ao banco e aplica as migrações pendentes.
func Abrir(ctx context.Context, url string, migracoes fs.FS) (*pgxpool.Pool, error) {
	conexoes, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("configurar o PostgreSQL: %w", err)
	}
	if err := migrar(ctx, conexoes, migracoes); err != nil {
		conexoes.Close()
		return nil, err
	}
	return conexoes, nil
}

// migrar aplica, em uma única transação, os arquivos .sql ainda não registrados.
func migrar(ctx context.Context, conexoes *pgxpool.Pool, migracoes fs.FS) error {
	arquivos, err := fs.Glob(migracoes, "*.sql") // já em ordem alfabética
	if err != nil {
		return fmt.Errorf("listar migrações: %w", err)
	}
	return pgx.BeginFunc(ctx, conexoes, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", travaDeMigracao); err != nil {
			return fmt.Errorf("obter a trava de migração: %w", err)
		}
		_, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS migracoes (
			arquivo     text        PRIMARY KEY,
			aplicada_em timestamptz NOT NULL DEFAULT now()
		)`)
		if err != nil {
			return fmt.Errorf("criar a tabela de migrações: %w", err)
		}
		for _, arquivo := range arquivos {
			if err := aplicar(ctx, tx, migracoes, arquivo); err != nil {
				return fmt.Errorf("migração %s: %w", arquivo, err)
			}
		}
		return nil
	})
}

func aplicar(ctx context.Context, tx pgx.Tx, migracoes fs.FS, arquivo string) error {
	registro, err := tx.Exec(ctx, "INSERT INTO migracoes (arquivo) VALUES ($1) ON CONFLICT DO NOTHING", arquivo)
	if err != nil {
		return err
	}
	if registro.RowsAffected() == 0 {
		return nil // já aplicada
	}
	sql, err := fs.ReadFile(migracoes, arquivo)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, string(sql))
	return err
}
