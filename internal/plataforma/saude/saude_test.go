package saude

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func ok(context.Context) error { return nil }

func consultar(verificacoes map[string]Verificacao, caminho string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	Registrar(mux, slog.New(slog.DiscardHandler), verificacoes)
	resposta := httptest.NewRecorder()
	mux.ServeHTTP(resposta, httptest.NewRequest(http.MethodGet, caminho, nil))
	return resposta
}

func TestVivoNaoDependeDasDependencias(t *testing.T) {
	falha := func(context.Context) error { return errors.New("fora do ar") }
	if r := consultar(map[string]Verificacao{"banco": falha}, "/saude/vivo"); r.Code != http.StatusOK {
		t.Errorf("esperava 200, recebeu %d", r.Code)
	}
}

func TestProntoComTodasAsDependencias(t *testing.T) {
	r := consultar(map[string]Verificacao{"banco": ok, "fila": ok}, "/saude/pronto")
	if r.Code != http.StatusOK {
		t.Errorf("esperava 200, recebeu %d: %s", r.Code, r.Body)
	}
}

func TestProntoIndicaFalhaSemExporDetalhes(t *testing.T) {
	falha := func(context.Context) error { return errors.New("senha-secreta recusada") }
	r := consultar(map[string]Verificacao{"banco": falha, "fila": ok}, "/saude/pronto")

	if r.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503, recebeu %d", r.Code)
	}
	corpo := r.Body.String()
	if !strings.Contains(corpo, `"banco":"indisponivel"`) || !strings.Contains(corpo, `"fila":"ok"`) {
		t.Errorf("situação das dependências incorreta: %s", corpo)
	}
	if strings.Contains(corpo, "senha-secreta") {
		t.Errorf("a resposta expõe o erro interno: %s", corpo)
	}
}
