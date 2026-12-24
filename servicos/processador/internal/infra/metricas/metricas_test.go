package metricas

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/prometheus/common/expfmt"
)

func TestMedirRegistraEmSegundos(t *testing.T) {
	Medir(1500 * time.Millisecond)
	texto, err := testutil.CollectAndFormat(duracao, expfmt.TypeTextPlain, "fiapx_processamento_segundos")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(texto), "fiapx_processamento_segundos_sum 1.5") {
		t.Errorf("medida inesperada: %s", texto)
	}
}
