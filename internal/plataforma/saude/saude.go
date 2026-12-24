// Package saude expõe as verificações usadas pelo Docker Compose e pelo Kubernetes.
package saude

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

const tempoMaximo = 3 * time.Second

// Verificacao confirma se uma dependência do serviço responde.
type Verificacao func(ctx context.Context) error

type resposta struct {
	Situacao     string            `json:"situacao"`
	Dependencias map[string]string `json:"dependencias,omitempty"`
}

// Registrar adiciona as rotas /saude/vivo e /saude/pronto.
//
// "vivo" indica que o processo responde. "pronto" indica que as dependências
// também respondem e que o serviço pode receber tráfego.
func Registrar(mux *http.ServeMux, log *slog.Logger, verificacoes map[string]Verificacao) {
	mux.HandleFunc("GET /saude/vivo", func(w http.ResponseWriter, _ *http.Request) {
		responder(w, http.StatusOK, resposta{Situacao: "ok"})
	})

	mux.HandleFunc("GET /saude/pronto", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancelar := context.WithTimeout(r.Context(), tempoMaximo)
		defer cancelar()

		falhas := executar(ctx, verificacoes)
		dependencias := make(map[string]string, len(verificacoes))
		for nome := range verificacoes {
			dependencias[nome] = "ok"
		}
		// O motivo da falha vai só para o log, para não expor detalhes internos.
		for nome, err := range falhas {
			dependencias[nome] = "indisponivel"
			log.Warn("dependência indisponível", "dependencia", nome, "erro", err)
		}

		if len(falhas) > 0 {
			responder(w, http.StatusServiceUnavailable, resposta{"indisponivel", dependencias})
			return
		}
		responder(w, http.StatusOK, resposta{"ok", dependencias})
	})
}

func executar(ctx context.Context, verificacoes map[string]Verificacao) map[string]error {
	var (
		grupo  sync.WaitGroup
		trava  sync.Mutex
		falhas = map[string]error{}
	)
	for nome, verificar := range verificacoes {
		grupo.Go(func() {
			if err := verificar(ctx); err != nil {
				trava.Lock()
				defer trava.Unlock()
				falhas[nome] = err
			}
		})
	}
	grupo.Wait()
	return falhas
}

func responder(w http.ResponseWriter, codigo int, corpo resposta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(codigo)
	_ = json.NewEncoder(w).Encode(corpo)
}
