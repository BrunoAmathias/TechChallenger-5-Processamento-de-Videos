// Package metricas mede o processamento para o monitoramento.
package metricas

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var duracao = promauto.NewHistogram(prometheus.HistogramOpts{
	Name:    "fiapx_processamento_segundos",
	Help:    "Tempo entre o início do trabalho e o .zip pronto, por vídeo concluído.",
	Buckets: []float64{.5, 1, 2.5, 5, 10, 20, 30, 60, 120, 300, 600, 900, 1200},
})

// Medir registra o tempo gasto em um vídeo.
func Medir(tempo time.Duration) { duracao.Observe(tempo.Seconds()) }
