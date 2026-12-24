// Package metricas expõe ao Prometheus as medidas dos serviços.
package metricas

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// clienteDesistiu é o código que o Nginx popularizou para conexões fechadas pelo cliente.
const clienteDesistiu = 499

var requisicoes = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name: "fiapx_http_segundos",
	Help: "Tempo de resposta das requisições HTTP.",
	// Os últimos intervalos são para envios e downloads.
	Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 300},
}, []string{"rota", "codigo"})

// Atender expõe /metrics em uma porta separada, para que as medidas não fiquem
// acessáveis pelo gateway. A função devolvida encerra o atendimento.
func Atender(ctx context.Context, endereco string) (encerrar func(), err error) {
	ouvinte, err := (&net.ListenConfig{}).Listen(ctx, "tcp", endereco)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.Handler())
	servidor := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = servidor.Serve(ouvinte) }() // só termina com o Close abaixo
	return func() { _ = servidor.Close() }, nil
}

// MedirHTTP mede as requisições de cada rota, menos as verificações de saúde.
func MedirHTTP(rotas http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/saude/") {
			rotas.ServeHTTP(w, r)
			return
		}
		inicio, resposta := time.Now(), &comCodigo{ResponseWriter: w}
		rotas.ServeHTTP(resposta, r)

		codigo := resposta.codigo
		if codigo == 0 {
			codigo = http.StatusOK
			if r.Context().Err() != nil {
				codigo = clienteDesistiu
			}
		}
		rota := r.Pattern // preenchida pelo mux. O caminho real criaria uma série por vídeo.
		if rota == "" {
			rota = "desconhecida"
		}
		requisicoes.WithLabelValues(rota, strconv.Itoa(codigo)).Observe(time.Since(inicio).Seconds())
	})
}

type comCodigo struct {
	http.ResponseWriter
	codigo int
}

func (c *comCodigo) WriteHeader(codigo int) {
	if c.codigo == 0 {
		c.codigo = codigo
	}
	c.ResponseWriter.WriteHeader(codigo)
}

func (c *comCodigo) Write(corpo []byte) (int, error) {
	if c.codigo == 0 {
		c.codigo = http.StatusOK
	}
	return c.ResponseWriter.Write(corpo)
}

// Unwrap dá ao http.ResponseController acesso aos recursos do original.
func (c *comCodigo) Unwrap() http.ResponseWriter { return c.ResponseWriter }
