package dominio

import "testing"

func TestAndamentoValidar(t *testing.T) {
	for _, valido := range []Andamento{
		{Status: Processando}, {Status: Concluido, ChaveResultado: "a.zip", Imagens: 1}, {Status: Erro, MotivoErro: "corrompido"},
	} {
		if err := valido.Validar(); err != nil {
			t.Errorf("%+v deveria ser aceito: %v", valido, err)
		}
	}
	for _, invalido := range []Andamento{
		{}, {Status: NaFila}, {Status: Concluido, Imagens: 1}, {Status: Concluido, ChaveResultado: "a.zip"}, {Status: Erro},
	} {
		if invalido.Validar() == nil {
			t.Errorf("%+v deveria ser recusado", invalido)
		}
	}
}

func TestNomeResultado(t *testing.T) {
	for nome, esperado := range map[string]string{"praia.mp4": "praia.zip", "a.b.MOV": "a.b.zip"} {
		if obtido := (Video{NomeArquivo: nome}).NomeResultado(); obtido != esperado {
			t.Errorf("esperava %q, recebeu %q", esperado, obtido)
		}
	}
}
