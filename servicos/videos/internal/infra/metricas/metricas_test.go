package metricas

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
)

func TestContarComecaDoZeroEmTodosOsStatus(t *testing.T) {
	if total := testutil.CollectAndCount(videos); total != 4 {
		t.Errorf("esperava os 4 status, recebeu %d", total)
	}
	Contar(dominio.Erro)
	if total := testutil.ToFloat64(videos.WithLabelValues("erro")); total != 1 {
		t.Errorf("esperava 1, recebeu %v", total)
	}
}
