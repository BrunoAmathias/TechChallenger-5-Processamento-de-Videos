package config

import (
	"strings"
	"testing"
)

func TestObrigatoriaInformaTodasAsVariaveisAusentes(t *testing.T) {
	t.Setenv("PRESENTE", "valor")
	t.Setenv("AUSENTE_1", "")
	t.Setenv("AUSENTE_2", "")

	var leitor Leitor
	if got := leitor.Obrigatoria("PRESENTE"); got != "valor" {
		t.Fatalf("esperava %q, recebeu %q", "valor", got)
	}
	if err := leitor.Erro(); err != nil {
		t.Fatalf("não esperava erro, recebeu %v", err)
	}

	leitor.Obrigatoria("AUSENTE_1")
	leitor.Obrigatoria("AUSENTE_2")

	err := leitor.Erro()
	if err == nil {
		t.Fatal("esperava erro para variáveis ausentes")
	}
	for _, nome := range []string{"AUSENTE_1", "AUSENTE_2"} {
		if !strings.Contains(err.Error(), nome) {
			t.Errorf("o erro deveria citar %s: %v", nome, err)
		}
	}
}

func TestOpcionalUsaPadraoQuandoVazia(t *testing.T) {
	t.Setenv("PORTA_TESTE", "")
	var leitor Leitor
	if got := leitor.Opcional("PORTA_TESTE", "8080"); got != "8080" {
		t.Errorf("esperava o padrão, recebeu %q", got)
	}
	t.Setenv("PORTA_TESTE", "9090")
	if got := leitor.Opcional("PORTA_TESTE", "8080"); got != "9090" {
		t.Errorf("esperava o valor definido, recebeu %q", got)
	}
}
