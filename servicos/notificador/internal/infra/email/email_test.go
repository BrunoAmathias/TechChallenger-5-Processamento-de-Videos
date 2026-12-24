package email

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/internal/dominio"
)

func novaFalha() dominio.Falha {
	id := uuid.New()
	return dominio.Falha{
		VideoID: id, Email: id.String() + "@exemplo.com", NomeArquivo: `férias "2026" <b>.mp4`,
		Motivo: "O arquivo pode estar corrompido.", Orientacao: "Envie-o de novo.",
	}
}

func novoCarteiro(t *testing.T, servidor string) *Carteiro {
	t.Helper()
	carteiro, err := Novo(Config{Servidor: servidor, Remetente: "FIAP X <nao-responda@fiapx.local>", Aplicacao: "http://localhost:8080"})
	if err != nil {
		t.Fatal(err)
	}
	return carteiro
}

func buscarJSON(t *testing.T, endereco string, destino any) {
	t.Helper()
	resposta, err := http.Get(endereco)
	if err != nil {
		t.Fatal(err)
	}
	defer resposta.Body.Close() //nolint:errcheck // teste
	if err := json.NewDecoder(resposta.Body).Decode(destino); err != nil {
		t.Fatal(err)
	}
}

func TestEnviarChegaNaCaixaDoUsuario(t *testing.T) {
	falha, api := novaFalha(), ambienteteste.Variavel(t, "TESTE_EMAIL_API")
	if err := novoCarteiro(t, ambienteteste.Variavel(t, "TESTE_SMTP_SERVIDOR")).Enviar(t.Context(), falha); err != nil {
		t.Fatal(err)
	}

	var busca struct{ Messages []struct{ ID string } }
	buscarJSON(t, api+"/api/v1/search?query="+url.QueryEscape("to:"+falha.Email), &busca)
	if len(busca.Messages) != 1 {
		t.Fatalf("esperava 1 e-mail, há %d", len(busca.Messages))
	}
	var mensagem struct{ Subject, Text, HTML string }
	buscarJSON(t, api+"/api/v1/message/"+busca.Messages[0].ID, &mensagem)
	if mensagem.Subject != "Não foi possível processar o vídeo "+falha.NomeArquivo {
		t.Errorf("assunto inesperado: %s", mensagem.Subject)
	}
	for _, trecho := range []string{falha.NomeArquivo, falha.Motivo, falha.Orientacao, "http://localhost:8080"} {
		if !strings.Contains(mensagem.Text, trecho) {
			t.Errorf("falta %q no texto:\n%s", trecho, mensagem.Text)
		}
	}
	if strings.Contains(mensagem.HTML, "<b>") || !strings.Contains(mensagem.HTML, "&lt;b&gt;") {
		t.Error("o nome do arquivo não pode virar HTML")
	}
}

func TestMontarNaoAceitaCabecalhoNoNomeDoArquivo(t *testing.T) {
	falha := novaFalha()
	falha.NomeArquivo = "a\r\nBcc: outra@exemplo.com\r\n" + strings.Repeat("x", 300)
	conteudo, err := montar(falha, mail.Address{Address: "a@b.c"}, mail.Address{Address: falha.Email}, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	mensagem, err := mail.ReadMessage(strings.NewReader(string(conteudo)))
	if err != nil {
		t.Fatal(err)
	}
	if mensagem.Header.Get("Bcc") != "" {
		t.Error("o nome do arquivo acrescentou um cabeçalho")
	}
}

// servidorFalso responde ao RCPT com o código informado.
func servidorFalso(t *testing.T, respostaRcpt string) string {
	t.Helper()
	ouvinte, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ouvinte.Close() })
	go func() {
		conexao, err := ouvinte.Accept()
		if err != nil {
			return
		}
		defer conexao.Close() //nolint:errcheck // teste
		_, _ = io.WriteString(conexao, "220 teste\r\n")
		for linhas := bufio.NewScanner(conexao); linhas.Scan(); {
			resposta := "250 ok"
			if strings.HasPrefix(linhas.Text(), "RCPT") {
				resposta = respostaRcpt
			}
			_, _ = fmt.Fprintf(conexao, "%s\r\n", resposta)
		}
	}()
	return ouvinte.Addr().String()
}

func TestEnviarSeparaRecusaDeFalhaPassageira(t *testing.T) {
	for resposta, definitiva := range map[string]bool{"550 caixa inexistente": true, "450 tente mais tarde": false} {
		err := novoCarteiro(t, servidorFalso(t, resposta)).Enviar(t.Context(), novaFalha())
		if err == nil || errors.Is(err, dominio.ErrDestinatarioRecusado) != definitiva {
			t.Errorf("%s: resultado inesperado: %v", resposta, err)
		}
	}

	invalida := novaFalha()
	invalida.Email = "sem arroba"
	if err := novoCarteiro(t, "127.0.0.1:1").Enviar(t.Context(), invalida); !errors.Is(err, dominio.ErrDestinatarioRecusado) {
		t.Errorf("endereço inválido: resultado inesperado: %v", err)
	}
	if err := novoCarteiro(t, "127.0.0.1:1").Enviar(t.Context(), novaFalha()); err == nil || errors.Is(err, dominio.ErrDestinatarioRecusado) {
		t.Errorf("servidor fora do ar: resultado inesperado: %v", err)
	}
}

func TestEnviarRespeitaOContexto(t *testing.T) {
	mudo, err := net.Listen("tcp", "127.0.0.1:0") // aceita a conexão e nunca responde
	if err != nil {
		t.Fatal(err)
	}
	defer mudo.Close() //nolint:errcheck // teste
	ctx, cancelar := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancelar()
	inicio := time.Now()
	if err := novoCarteiro(t, mudo.Addr().String()).Enviar(ctx, novaFalha()); err == nil || time.Since(inicio) > 5*time.Second {
		t.Errorf("deveria falhar logo: %v em %s", err, time.Since(inicio))
	}
}

func TestEnviarExigeConexaoSegura(t *testing.T) {
	carteiro := novoCarteiro(t, servidorFalso(t, "250 ok"))
	carteiro.cfg.Seguro = true
	if err := carteiro.Enviar(t.Context(), novaFalha()); err == nil {
		t.Error("sem TLS no servidor, o envio deveria falhar")
	}
	carteiro = novoCarteiro(t, servidorFalso(t, "250 ok"))
	carteiro.cfg.Usuario = "usuario"
	if err := carteiro.Enviar(t.Context(), novaFalha()); err == nil {
		t.Error("o servidor falso não aceita senha, o envio deveria falhar")
	}
}

func TestNovoRecusaConfiguracaoInvalida(t *testing.T) {
	for _, cfg := range []Config{{Servidor: "sem-porta", Remetente: "a@b.c"}, {Servidor: "x:25", Remetente: "sem arroba"}} {
		if _, err := Novo(cfg); err == nil {
			t.Errorf("%+v deveria ser recusada", cfg)
		}
	}
}
