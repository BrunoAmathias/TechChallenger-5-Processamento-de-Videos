// Package api expõe os casos de uso de acesso por HTTP.
package api

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/api"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/aplicacao"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/dominio"
)

const (
	nomeDoCookie = "fiapx_token"
	esquema      = "Bearer "
)

// API atende as rotas do serviço de acesso.
type API struct {
	acesso       *aplicacao.Acesso
	log          *slog.Logger
	cookieSeguro bool
}

// Nova monta a API. Com cookieSeguro, o navegador só envia o token por HTTPS.
func Nova(acesso *aplicacao.Acesso, log *slog.Logger, cookieSeguro bool) *API {
	return &API{acesso, log, cookieSeguro}
}

// Registrar adiciona as rotas ao mux.
func (a *API) Registrar(mux *http.ServeMux) {
	mux.HandleFunc("POST /usuarios", a.cadastrar)
	mux.HandleFunc("POST /entrar", a.entrar)
	mux.HandleFunc("POST /sair", a.sair)
	mux.HandleFunc("GET /eu", a.eu)
	// Usada só pelo gateway, que não a expõe.
	mux.HandleFunc("/interno/verificar", a.verificar)
}

type usuarioResposta struct {
	ID    string `json:"id"`
	Nome  string `json:"nome"`
	Email string `json:"email"`
}

func paraResposta(u dominio.Usuario) usuarioResposta {
	return usuarioResposta{ID: u.ID, Nome: u.Nome, Email: u.Email}
}

func (a *API) cadastrar(w http.ResponseWriter, r *http.Request) {
	var dados struct{ Nome, Email, Senha string }
	if !api.Ler(w, r, &dados) {
		return
	}
	usuario, err := a.acesso.Cadastrar(r.Context(), dados.Nome, dados.Email, dados.Senha)
	if err != nil {
		a.falhar(w, err)
		return
	}
	a.log.Info("usuário cadastrado", "usuario_id", usuario.ID)
	api.Responder(w, http.StatusCreated, paraResposta(usuario))
}

func (a *API) entrar(w http.ResponseWriter, r *http.Request) {
	var dados struct{ Email, Senha string }
	if !api.Ler(w, r, &dados) {
		return
	}
	usuario, token, err := a.acesso.Entrar(r.Context(), dados.Email, dados.Senha, origem(r))
	if err != nil {
		a.falhar(w, err)
		return
	}
	a.log.Info("login realizado", "usuario_id", usuario.ID)
	// O navegador usa o cookie, que o JavaScript não consegue ler. Os demais clientes
	// usam o token do corpo no cabeçalho Authorization.
	http.SetCookie(w, a.cookie(token.Valor, token.ExpiraEm))
	api.Responder(w, http.StatusOK, struct {
		Token    string          `json:"token"`
		ExpiraEm time.Time       `json:"expira_em"`
		Usuario  usuarioResposta `json:"usuario"`
	}{token.Valor, token.ExpiraEm, paraResposta(usuario)})
}

func (a *API) sair(w http.ResponseWriter, _ *http.Request) {
	http.SetCookie(w, a.cookie("", time.Unix(1, 0)))
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) eu(w http.ResponseWriter, r *http.Request) {
	usuario, err := a.acesso.Identificar(tokenDe(r))
	if err != nil {
		a.falhar(w, err)
		return
	}
	api.Responder(w, http.StatusOK, paraResposta(usuario))
}

// verificar informa ao gateway quem é o usuário. O gateway repassa os cabeçalhos ao
// serviço de destino e descarta valores enviados pelo cliente.
func (a *API) verificar(w http.ResponseWriter, r *http.Request) {
	usuario, err := a.acesso.Identificar(tokenDe(r))
	if err != nil {
		a.falhar(w, err)
		return
	}
	w.Header().Set("X-Usuario-Id", usuario.ID)
	w.Header().Set("X-Usuario-Email", usuario.Email)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) falhar(w http.ResponseWriter, err error) {
	var validacao *dominio.ErroDeValidacao
	switch {
	case errors.As(err, &validacao):
		api.ResponderErro(w, http.StatusUnprocessableEntity, api.Erro{
			Codigo: "dados_invalidos", Mensagem: "Confira os campos indicados.", Campos: validacao.Campos,
		})
	case errors.Is(err, dominio.ErrEmailJaCadastrado):
		api.ResponderErro(w, http.StatusConflict, api.Erro{
			Codigo: "email_ja_cadastrado", Mensagem: "Este e-mail já está cadastrado.",
			Campos: map[string]string{"email": "Este e-mail já está cadastrado."},
		})
	case errors.Is(err, dominio.ErrCredenciaisInvalidas):
		api.ResponderErro(w, http.StatusUnauthorized, api.Erro{
			Codigo: "credenciais_invalidas", Mensagem: "E-mail ou senha incorretos.",
		})
	case errors.Is(err, dominio.ErrMuitasTentativas):
		api.ResponderErro(w, http.StatusTooManyRequests, api.Erro{
			Codigo: "muitas_tentativas", Mensagem: "Muitas tentativas de login. Aguarde 15 minutos e tente de novo.",
		})
	case errors.Is(err, dominio.ErrTokenInvalido):
		w.Header().Set("WWW-Authenticate", "Bearer")
		api.ResponderErro(w, http.StatusUnauthorized, api.Erro{
			Codigo: "nao_autenticado", Mensagem: "Entre com seu e-mail e senha para continuar.",
		})
	default:
		a.log.Error("falha inesperada", "erro", err)
		api.ResponderErro(w, http.StatusInternalServerError, api.Erro{
			Codigo: "erro_interno", Mensagem: "Algo deu errado. Tente de novo em instantes.",
		})
	}
}

func (a *API) cookie(valor string, expiraEm time.Time) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure só é desligado no ambiente local, que não usa HTTPS
		Name: nomeDoCookie, Value: valor, Path: "/api", Expires: expiraEm,
		HttpOnly: true, Secure: a.cookieSeguro, SameSite: http.SameSiteStrictMode,
	}
}

func tokenDe(r *http.Request) string {
	if cabecalho := r.Header.Get("Authorization"); cabecalho != "" {
		valor, ok := strings.CutPrefix(cabecalho, esquema)
		if !ok {
			return ""
		}
		return valor
	}
	if cookie, err := r.Cookie(nomeDoCookie); err == nil {
		return cookie.Value
	}
	return ""
}

// origem devolve o endereço de quem fez o pedido. O último valor de X-Forwarded-For
// é o que o próprio gateway acrescenta; os anteriores podem ter sido forjados.
func origem(r *http.Request) string {
	if encaminhado := r.Header.Get("X-Forwarded-For"); encaminhado != "" {
		partes := strings.Split(encaminhado, ",")
		return strings.TrimSpace(partes[len(partes)-1])
	}
	endereco, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return endereco
}
