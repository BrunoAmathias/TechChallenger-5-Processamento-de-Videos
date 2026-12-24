// Package postgres guarda usuários e tentativas de login no PostgreSQL.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/dominio"
)

const violacaoDeUnicidade = "23505"

// Usuarios implementa aplicacao.Usuarios.
type Usuarios struct{ Conexoes *pgxpool.Pool }

// Criar grava o usuário e devolve o registro com o identificador gerado pelo banco.
func (u Usuarios) Criar(ctx context.Context, usuario dominio.Usuario) (dominio.Usuario, error) {
	err := u.Conexoes.QueryRow(ctx,
		`INSERT INTO usuarios (nome, email, senha_hash) VALUES ($1, $2, $3) RETURNING id::text, criado_em`,
		usuario.Nome, usuario.Email, usuario.SenhaHash,
	).Scan(&usuario.ID, &usuario.CriadoEm)

	var erroDoBanco *pgconn.PgError
	if errors.As(err, &erroDoBanco) && erroDoBanco.Code == violacaoDeUnicidade {
		return dominio.Usuario{}, dominio.ErrEmailJaCadastrado
	}
	if err != nil {
		return dominio.Usuario{}, err
	}
	return usuario, nil
}

// BuscarPorEmail localiza o usuário pelo e-mail já normalizado.
func (u Usuarios) BuscarPorEmail(ctx context.Context, email string) (dominio.Usuario, error) {
	usuario := dominio.Usuario{Email: email}
	err := u.Conexoes.QueryRow(ctx,
		`SELECT id::text, nome, senha_hash, criado_em FROM usuarios WHERE email = $1`, email,
	).Scan(&usuario.ID, &usuario.Nome, &usuario.SenhaHash, &usuario.CriadoEm)
	if errors.Is(err, pgx.ErrNoRows) {
		return dominio.Usuario{}, dominio.ErrUsuarioNaoEncontrado
	}
	if err != nil {
		return dominio.Usuario{}, err
	}
	return usuario, nil
}

// Tentativas implementa aplicacao.Tentativas.
type Tentativas struct{ Conexoes *pgxpool.Pool }

// Registrar soma uma tentativa. A janela começa na primeira e não é prorrogada.
func (t Tentativas) Registrar(ctx context.Context, email, origem string, janela time.Duration) (int, error) {
	// Aproveita a escrita para descartar contagens antigas de outros endereços.
	if _, err := t.Conexoes.Exec(ctx, `DELETE FROM tentativas_login WHERE expira_em <= now()`); err != nil {
		return 0, err
	}
	var total int
	err := t.Conexoes.QueryRow(ctx,
		`INSERT INTO tentativas_login AS atual (email, origem, quantidade, expira_em)
		 VALUES ($1, $2, 1, now() + $3)
		 ON CONFLICT (email, origem) DO UPDATE SET quantidade = atual.quantidade + 1
		 RETURNING quantidade`,
		email, origem, janela,
	).Scan(&total)
	return total, err
}

// Limpar esquece as tentativas após um login correto.
func (t Tentativas) Limpar(ctx context.Context, email, origem string) error {
	_, err := t.Conexoes.Exec(ctx, `DELETE FROM tentativas_login WHERE email = $1 AND origem = $2`, email, origem)
	return err
}
