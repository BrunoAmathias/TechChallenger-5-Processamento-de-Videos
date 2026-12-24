// Package bancoteste cria bancos PostgreSQL descartáveis para os testes de integração.
package bancoteste

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Variavel indica o servidor PostgreSQL usado nos testes. O script testar.sh a define.
const Variavel = "TESTE_POSTGRES_URL"

// URL cria um banco vazio, removido ao fim do teste, e devolve seu endereço.
// Sem um servidor configurado, o teste é pulado.
func URL(t *testing.T) string {
	t.Helper()
	servidor := os.Getenv(Variavel)
	if servidor == "" {
		t.Skipf("teste de integração: use ./scripts/testar.sh ou defina %s", Variavel)
	}
	endereco, err := url.Parse(servidor)
	if err != nil {
		t.Fatalf("%s inválida: %v", Variavel, err)
	}

	nome := "teste_" + strings.ToLower(rand.Text())
	executar(t, servidor, "CREATE DATABASE "+nome)
	t.Cleanup(func() { executar(t, servidor, "DROP DATABASE "+nome+" WITH (FORCE)") })

	endereco.Path = "/" + nome
	return endereco.String()
}

func executar(t *testing.T, servidor, sql string) {
	t.Helper()
	ctx := context.Background() // o contexto do teste já terminou quando a limpeza roda
	conexao, err := pgx.Connect(ctx, servidor)
	if err != nil {
		t.Fatalf("conectar ao PostgreSQL de teste: %v", err)
	}
	defer conexao.Close(ctx) //nolint:errcheck // conexão descartável
	if _, err := conexao.Exec(ctx, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}
