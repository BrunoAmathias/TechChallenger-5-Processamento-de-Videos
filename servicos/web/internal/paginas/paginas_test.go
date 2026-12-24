package paginas

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPaginasComCabecalhosDeSeguranca(t *testing.T) {
	mux := http.NewServeMux()
	Registrar(mux)
	for caminho, trecho := range map[string]string{"/": "FIAP X", "/app.js": "/api/acesso", "/videos.js": "/api/videos", "/estilo.css": "body"} {
		resposta := httptest.NewRecorder()
		mux.ServeHTTP(resposta, httptest.NewRequest(http.MethodGet, caminho, nil))
		if resposta.Code != http.StatusOK || !strings.Contains(resposta.Body.String(), trecho) {
			t.Errorf("%s: resposta inesperada (%d)", caminho, resposta.Code)
		}
		if resposta.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s: sem política de segurança de conteúdo", caminho)
		}
	}
}
