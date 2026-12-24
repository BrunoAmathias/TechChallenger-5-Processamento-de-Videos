// Package paginas entrega os arquivos estáticos da interface.
package paginas

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed estatico
var arquivos embed.FS

// Registrar adiciona as páginas ao mux.
func Registrar(mux *http.ServeMux) {
	estatico, err := fs.Sub(arquivos, "estatico")
	if err != nil {
		panic(err) // o diretório faz parte do binário
	}
	servidor := http.FileServerFS(estatico)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		cabecalho := w.Header()
		cabecalho.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		cabecalho.Set("X-Content-Type-Options", "nosniff")
		cabecalho.Set("Referrer-Policy", "no-referrer")
		cabecalho.Set("Cache-Control", "no-cache")
		servidor.ServeHTTP(w, r)
	})
}
