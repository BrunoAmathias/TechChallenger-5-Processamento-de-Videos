package metricas

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestMedirHTTPSeparaPorRotaECodigo(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{id}/zip", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusConflict) })
	mux.HandleFunc("GET /texto", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "oi") })
	mux.HandleFunc("GET /saude/vivo", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("POST /{$}", func(http.ResponseWriter, *http.Request) {})
	medido := MedirHTTP(mux)

	cancelado, cancelar := context.WithCancel(t.Context())
	cancelar()
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/a/zip", nil),
		httptest.NewRequest(http.MethodGet, "/b/zip", nil),
		httptest.NewRequest(http.MethodGet, "/texto", nil),
		httptest.NewRequest(http.MethodGet, "/saude/vivo", nil),
		httptest.NewRequest(http.MethodGet, "/nao/existe", nil),
		httptest.NewRequestWithContext(cancelado, http.MethodPost, "/", nil),
	} {
		medido.ServeHTTP(httptest.NewRecorder(), r)
	}

	texto := expostas(t)
	for _, esperada := range []string{
		`fiapx_http_segundos_count{codigo="409",rota="GET /{id}/zip"} 2`,
		`fiapx_http_segundos_count{codigo="200",rota="GET /texto"} 1`,
		`fiapx_http_segundos_count{codigo="404",rota="desconhecida"} 1`,
		`fiapx_http_segundos_count{codigo="499",rota="POST /{$}"} 1`,
	} {
		if !strings.Contains(texto, esperada) {
			t.Errorf("faltou %s", esperada)
		}
	}
	if total := testutil.CollectAndCount(requisicoes); total != 4 {
		t.Errorf("esperava 4 séries, sem as de saúde, recebeu %d", total)
	}
}

func expostas(t *testing.T) string {
	t.Helper()
	const endereco = "127.0.0.1:39090"
	encerrar, err := Atender(t.Context(), endereco)
	if err != nil {
		t.Fatal(err)
	}
	defer encerrar()
	if _, err := Atender(t.Context(), endereco); err == nil {
		t.Error("esperava erro com a porta ocupada")
	}
	resposta, err := http.Get("http://" + endereco + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resposta.Body.Close() //nolint:errcheck // teste
	corpo, err := io.ReadAll(resposta.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(corpo)
}
