package dominio

import (
	"testing"
	"uuid"
)

func TestCompletar(t *testing.T) {
	falha := Falha{VideoID: uuid.New(), Email: "ana@x.com", NomeArquivo: "a.mp4", Motivo: "Corrompido."}
	completa, err := falha.Completar()
	if err != nil || completa.Orientacao != orientacaoPadrao {
		t.Errorf("esperava a orientação padrão: %+v (%v)", completa, err)
	}
	falha.Orientacao = "Envie um trecho menor."
	if completa, _ := falha.Completar(); completa != falha {
		t.Errorf("a orientação recebida deveria valer: %+v", completa)
	}
	falha.Email = ""
	if _, err := falha.Completar(); err == nil {
		t.Error("esperava erro sem o e-mail")
	}
}
