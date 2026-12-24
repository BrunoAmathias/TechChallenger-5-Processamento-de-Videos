package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/banco"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/aplicacao"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/infra/postgres"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/infra/seguranca"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/migracoes"
)

const cadastroDaAna = `{"nome":"Ana","email":"ana@exemplo.com","senha":"senha-boa"}`

type cliente struct {
	t   *testing.T
	mux *http.ServeMux
}

// novoCliente monta o serviço completo, com banco real.
func novoCliente(t *testing.T) cliente {
	t.Helper()
	conexoes, err := banco.Abrir(t.Context(), ambienteteste.Postgres(t), migracoes.Arquivos)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conexoes.Close)
	tokens, err := seguranca.NovoJWT(strings.Repeat("k", 32), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	acesso, err := aplicacao.NovoAcesso(postgres.Usuarios{Conexoes: conexoes}, postgres.Tentativas{Conexoes: conexoes},
		seguranca.Bcrypt{Custo: bcrypt.MinCost}, tokens)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Nova(acesso, slog.New(slog.DiscardHandler), true).Registrar(mux)
	return cliente{t, mux}
}

func (c cliente) chamar(metodo, caminho, corpo string, cabecalhos ...string) *http.Response {
	c.t.Helper()
	requisicao := httptest.NewRequest(metodo, caminho, strings.NewReader(corpo))
	requisicao.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(cabecalhos); i += 2 {
		requisicao.Header.Set(cabecalhos[i], cabecalhos[i+1])
	}
	gravador := httptest.NewRecorder()
	c.mux.ServeHTTP(gravador, requisicao)
	return gravador.Result()
}

func (c cliente) esperar(resposta *http.Response, situacao int, codigo string) {
	c.t.Helper()
	var corpo struct {
		Erro struct{ Codigo string }
	}
	if codigo != "" {
		if err := json.NewDecoder(resposta.Body).Decode(&corpo); err != nil {
			c.t.Fatal(err)
		}
	}
	if resposta.StatusCode != situacao || corpo.Erro.Codigo != codigo {
		c.t.Fatalf("esperava %d %q, recebeu %d %q", situacao, codigo, resposta.StatusCode, corpo.Erro.Codigo)
	}
}

func TestCadastroLoginEIdentificacao(t *testing.T) {
	c := novoCliente(t)
	c.esperar(c.chamar("POST", "/usuarios", cadastroDaAna), http.StatusCreated, "")

	resposta := c.chamar("POST", "/entrar", `{"email":"ana@exemplo.com","senha":"senha-boa"}`)
	c.esperar(resposta, http.StatusOK, "")
	var corpo struct{ Token string }
	if err := json.NewDecoder(resposta.Body).Decode(&corpo); err != nil {
		t.Fatal(err)
	}
	cookie := resposta.Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie sem as proteções esperadas: %+v", cookie)
	}

	for nome, credencial := range map[string][]string{
		"cabeçalho": {"Authorization", "Bearer " + corpo.Token},
		"cookie":    {"Cookie", cookie.Name + "=" + cookie.Value},
	} {
		resposta := c.chamar("GET", "/interno/verificar", "", credencial...)
		c.esperar(resposta, http.StatusNoContent, "")
		if resposta.Header.Get("X-Usuario-Id") == "" || resposta.Header.Get("X-Usuario-Email") != "ana@exemplo.com" {
			t.Errorf("%s: identificação ausente: %v", nome, resposta.Header)
		}
		c.esperar(c.chamar("GET", "/eu", "", credencial...), http.StatusOK, "")
	}
}

func TestErrosDeCadastroELogin(t *testing.T) {
	c := novoCliente(t)
	c.esperar(c.chamar("POST", "/usuarios", cadastroDaAna), http.StatusCreated, "")

	c.esperar(c.chamar("POST", "/usuarios", cadastroDaAna), http.StatusConflict, "email_ja_cadastrado")
	c.esperar(c.chamar("POST", "/usuarios", `{"nome":""}`), http.StatusUnprocessableEntity, "dados_invalidos")
	c.esperar(c.chamar("POST", "/entrar", `{"email":"ana@exemplo.com","senha":"errada"}`), http.StatusUnauthorized, "credenciais_invalidas")
	c.esperar(c.chamar("POST", "/entrar", `{"email":"a\u0000@b.com","senha":"x"}`), http.StatusUnauthorized, "credenciais_invalidas")
	c.esperar(c.chamar("POST", "/usuarios", `{"nome":"A\u0000","email":"a@b.com","senha":"senha-boa"}`), http.StatusUnprocessableEntity, "dados_invalidos")
	c.esperar(c.chamar("GET", "/eu", ""), http.StatusUnauthorized, "nao_autenticado")
	c.esperar(c.chamar("GET", "/interno/verificar", "", "Authorization", "Basic abc"), http.StatusUnauthorized, "nao_autenticado")
}

func TestLimiteDeTentativasPorOrigemInformadaPeloGateway(t *testing.T) {
	c := novoCliente(t)
	login := `{"email":"ana@exemplo.com","senha":"errada"}`
	// O cliente muda o primeiro valor; só o último, posto pelo gateway, conta.
	for _, forjado := range []string{"1.1.1.1", "2.2.2.2", "3.3.3.3", "4.4.4.4", "5.5.5.5"} {
		c.esperar(c.chamar("POST", "/entrar", login, "X-Forwarded-For", forjado+", 10.0.0.1"), http.StatusUnauthorized, "credenciais_invalidas")
	}
	c.esperar(c.chamar("POST", "/entrar", login, "X-Forwarded-For", "6.6.6.6, 10.0.0.1"), http.StatusTooManyRequests, "muitas_tentativas")
	c.esperar(c.chamar("POST", "/entrar", login), http.StatusUnauthorized, "credenciais_invalidas")
}

func TestSairApagaOCookie(t *testing.T) {
	c := novoCliente(t)
	resposta := c.chamar("POST", "/sair", "")
	c.esperar(resposta, http.StatusNoContent, "")
	if cookie := resposta.Cookies()[0]; cookie.Value != "" || cookie.Expires.After(time.Now()) {
		t.Errorf("o cookie deveria ser apagado: %+v", cookie)
	}
}
