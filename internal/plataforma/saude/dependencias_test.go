package saude

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPAvaliaOCodigoDaResposta(t *testing.T) {
	casos := map[string]struct {
		codigo int
		falha  bool
	}{
		"sucesso":          {http.StatusOK, false},
		"acesso negado":    {http.StatusForbidden, false}, // respondeu, portanto está no ar
		"erro do servidor": {http.StatusInternalServerError, true},
	}
	for nome, caso := range casos {
		t.Run(nome, func(t *testing.T) {
			servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(caso.codigo)
			}))
			defer servidor.Close()
			if err := HTTP(servidor.URL)(t.Context()); (err != nil) != caso.falha {
				t.Errorf("resultado inesperado: %v", err)
			}
		})
	}
}

func TestDependenciaForaDoArRetornaErro(t *testing.T) {
	ouvinte, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	endereco := ouvinte.Addr().String()
	_ = ouvinte.Close() // porta livre: ninguém responde

	verificacoes := map[string]Verificacao{
		"postgres": Postgres("postgres://u:s@" + endereco + "/b?sslmode=disable"),
		"redis":    Redis(endereco),
		"rabbitmq": RabbitMQ("amqp://u:s@"+endereco+"/", "fila"),
		"http":     HTTP("http://" + endereco),
	}
	for nome, verificar := range verificacoes {
		t.Run(nome, func(t *testing.T) {
			ctx, cancelar := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancelar()
			if err := verificar(ctx); err == nil {
				t.Error("esperava erro com a dependência fora do ar")
			}
		})
	}
}
