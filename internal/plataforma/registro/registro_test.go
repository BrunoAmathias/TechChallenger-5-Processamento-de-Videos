package registro

import (
	"bytes"
	"encoding/json"
	"errors"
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

func TestVideoDoContextoApareceNaLinha(t *testing.T) {
	var saida bytes.Buffer
	log := Novo(&saida, "videos").With("status", "erro")
	log.InfoContext(ComVideo(t.Context(), "v1"), "com vídeo")
	log.InfoContext(t.Context(), "sem vídeo")

	linhas := bytes.Split(bytes.TrimSpace(saida.Bytes()), []byte("\n"))
	if len(linhas) != 2 {
		t.Fatalf("esperava duas linhas, recebeu %d", len(linhas))
	}
	var com, sem map[string]any
	if err := errors.Join(json.Unmarshal(linhas[0], &com), json.Unmarshal(linhas[1], &sem)); err != nil {
		t.Fatal(err)
	}
	if com["video_id"] != "v1" || com["servico"] != "videos" || com["status"] != "erro" {
		t.Errorf("campos inesperados: %v", com)
	}
	if _, existe := sem["video_id"]; existe {
		t.Errorf("não esperava video_id: %v", sem)
	}
}
