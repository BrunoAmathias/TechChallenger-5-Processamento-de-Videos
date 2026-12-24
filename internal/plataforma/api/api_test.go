package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLer(t *testing.T) {
	casos := map[string]struct {
		tipo, corpo string
		situacao    int
	}{
		"válido":        {"application/json; charset=utf-8", `{"nome":"Ana"}`, http.StatusOK},
		"formulário":    {"application/x-www-form-urlencoded", "nome=Ana", http.StatusUnsupportedMediaType},
		"JSON quebrado": {"application/json", `{"nome":`, http.StatusBadRequest},
		"vazio":         {"application/json", "", http.StatusBadRequest},
		"dois valores":  {"application/json", `{"nome":"Ana"}{"nome":"Bia"}`, http.StatusBadRequest},
		"grande demais": {"application/json", `{"nome":"` + strings.Repeat("a", tamanhoMaximoCorpo) + `"}`, http.StatusBadRequest},
	}
	for nome, caso := range casos {
		t.Run(nome, func(t *testing.T) {
			requisicao := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(caso.corpo))
			requisicao.Header.Set("Content-Type", caso.tipo)
			resposta := httptest.NewRecorder()
			var destino struct{ Nome string }

			ok := Ler(resposta, requisicao, &destino)

			if ok != (caso.situacao == http.StatusOK) || resposta.Code != caso.situacao {
				t.Errorf("esperava %d, recebeu %d (ok=%v)", caso.situacao, resposta.Code, ok)
			}
			if ok && destino.Nome != "Ana" {
				t.Errorf("valor não lido: %+v", destino)
			}
		})
	}
}
