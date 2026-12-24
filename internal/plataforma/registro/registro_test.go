package registro

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestNovoGeraJSONComNomeDoServico(t *testing.T) {
	var saida bytes.Buffer
	Novo(&saida, "videos").Info("iniciado", "porta", "8080")

	var linha map[string]any
	if err := json.Unmarshal(saida.Bytes(), &linha); err != nil {
		t.Fatalf("o log deveria ser JSON: %v", err)
	}
	if linha["servico"] != "videos" || linha["msg"] != "iniciado" || linha["porta"] != "8080" {
		t.Errorf("campos inesperados: %v", linha)
	}
}
