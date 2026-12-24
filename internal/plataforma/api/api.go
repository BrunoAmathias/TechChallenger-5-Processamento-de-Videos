// Package api padroniza a leitura e a escrita de JSON nas APIs dos serviços.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

const tamanhoMaximoCorpo = 64 << 10

// Erro é o formato de todas as respostas de erro.
type Erro struct {
	Codigo   string            `json:"codigo"`
	Mensagem string            `json:"mensagem"`
	Campos   map[string]string `json:"campos,omitempty"`
}

// Responder escreve o corpo em JSON.
func Responder(w http.ResponseWriter, situacao int, corpo any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(situacao)
	_ = json.NewEncoder(w).Encode(corpo) // o cliente pode ter desconectado
}

// ResponderErro escreve o erro no formato padrão.
func ResponderErro(w http.ResponseWriter, situacao int, erro Erro) {
	Responder(w, situacao, map[string]Erro{"erro": erro})
}

// Ler decodifica o corpo da requisição. Se ele for inválido, responde ao cliente e
// devolve false.
func Ler(w http.ResponseWriter, r *http.Request, destino any) bool {
	// Exigir JSON impede que um formulário de outro site chame a API.
	if tipo, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); tipo != "application/json" {
		ResponderErro(w, http.StatusUnsupportedMediaType, Erro{Codigo: "tipo_nao_suportado", Mensagem: "Envie os dados em JSON."})
		return false
	}
	leitor := json.NewDecoder(http.MaxBytesReader(w, r.Body, tamanhoMaximoCorpo))
	valido := leitor.Decode(destino) == nil
	if valido {
		_, err := leitor.Token()
		valido = errors.Is(err, io.EOF) // só pode haver um valor
	}
	if !valido {
		ResponderErro(w, http.StatusBadRequest, Erro{Codigo: "json_invalido", Mensagem: "Não foi possível ler os dados enviados."})
		return false
	}
	return true
}
