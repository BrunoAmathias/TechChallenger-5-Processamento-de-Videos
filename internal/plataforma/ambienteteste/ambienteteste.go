// Package ambienteteste dá aos testes de integração acesso a serviços reais e
// descartáveis. O script testar.sh inicia os serviços e define as variáveis.
package ambienteteste

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Variavel devolve o valor de uma variável do ambiente de teste. Sem ela, o teste é pulado.
func Variavel(t *testing.T, nome string) string {
	t.Helper()
	valor := os.Getenv(nome)
	if valor == "" {
		t.Skipf("teste de integração: use ./scripts/testar.sh ou defina %s", nome)
	}
	return valor
}

// Postgres cria um banco vazio, removido ao fim do teste, e devolve seu endereço.
func Postgres(t *testing.T) string {
	t.Helper()
	servidor := Variavel(t, "TESTE_POSTGRES_URL")
	endereco, err := url.Parse(servidor)
	if err != nil {
		t.Fatalf("TESTE_POSTGRES_URL inválida: %v", err)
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
