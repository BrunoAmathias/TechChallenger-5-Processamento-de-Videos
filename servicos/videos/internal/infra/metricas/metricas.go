// Package metricas conta os vídeos para o monitoramento.
package metricas

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
)

var videos = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "fiapx_videos_total",
	Help: "Vídeos que chegaram a cada status. O status na_fila conta os envios aceitos.",
}, []string{"status"})

func init() {
	// Sem o zero inicial, o Prometheus não perceberia o primeiro vídeo de cada status.
	for _, status := range []dominio.Status{dominio.NaFila, dominio.Processando, dominio.Concluido, dominio.Erro} {
		videos.WithLabelValues(string(status))
	}
}

// Contar registra que um vídeo chegou ao status.
func Contar(status dominio.Status) { videos.WithLabelValues(string(status)).Inc() }
