package email

import (
	"bytes"
	"fmt"
	htmltemplate "html/template"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"text/template"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/internal/dominio"
)

const nomeNoAssunto = 80 // o nome completo vai no corpo

var (
	corpoTexto = template.Must(template.New("texto").Parse(`Olá!

O vídeo "{{.NomeArquivo}}" não pôde ser processado.

Motivo: {{.Motivo}}

O que fazer: {{.Orientacao}}

Ver seus vídeos: {{.Endereco}}

FIAP X
Esta é uma mensagem automática. Não é preciso responder.
`))

	corpoHTML = htmltemplate.Must(htmltemplate.New("html").Parse(`<!DOCTYPE html>
<html lang="pt-BR">
<body style="margin:0;padding:24px;background:#f3f3f5;color:#17181c;font:16px/1.5 Arial,sans-serif">
<div style="max-width:520px;margin:0 auto;padding:24px;background:#ffffff;border:1px solid #c9cad1;border-radius:12px">
<p style="margin:0 0 16px">Olá!</p>
<p style="margin:0 0 16px;overflow-wrap:anywhere">O vídeo <strong>{{.NomeArquivo}}</strong> não pôde ser processado.</p>
<p style="margin:0 0 16px"><strong>Motivo:</strong> {{.Motivo}}</p>
<p style="margin:0 0 24px"><strong>O que fazer:</strong> {{.Orientacao}}</p>
<p style="margin:0"><a href="{{.Endereco}}" style="display:inline-block;padding:10px 20px;border-radius:8px;background:#c8104a;color:#ffffff;font-weight:bold;text-decoration:none">Ver seus vídeos</a></p>
</div>
<p style="max-width:520px;margin:16px auto 0;color:#5d5f6b;font-size:14px">FIAP X. Esta é uma mensagem automática. Não é preciso responder.</p>
</body>
</html>
`))
)

// montar escreve a mensagem completa, em texto simples e em HTML.
func montar(falha dominio.Falha, remetente, destinatario mail.Address, endereco string, agora time.Time) ([]byte, error) {
	dados := struct {
		dominio.Falha
		Endereco string
	}{falha, endereco}
	var texto, html bytes.Buffer
	if err := corpoTexto.Execute(&texto, dados); err != nil {
		return nil, err
	}
	if err := corpoHTML.Execute(&html, dados); err != nil {
		return nil, err
	}

	var corpo bytes.Buffer
	partes := multipart.NewWriter(&corpo)
	// Da versão mais simples para a mais completa: o leitor de e-mail mostra a última que entende.
	for _, parte := range []struct {
		tipo     string
		conteudo []byte
	}{{"text/plain", texto.Bytes()}, {"text/html", html.Bytes()}} {
		if err := acrescentar(partes, parte.tipo, parte.conteudo); err != nil {
			return nil, err
		}
	}
	if err := partes.Close(); err != nil {
		return nil, err
	}

	_, dominioRemetente, _ := strings.Cut(remetente.Address, "@")
	var mensagem bytes.Buffer
	for _, cabecalho := range [][2]string{
		{"From", remetente.String()},
		{"To", destinatario.String()},
		// A codificação também impede que um nome de arquivo acrescente cabeçalhos.
		{"Subject", mime.QEncoding.Encode("utf-8", "Não foi possível processar o vídeo "+encurtar(falha.NomeArquivo))},
		{"Date", agora.Format(time.RFC1123Z)},
		{"Message-ID", fmt.Sprintf("<falha-%s@%s>", falha.VideoID, dominioRemetente)},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", mime.FormatMediaType("multipart/alternative", map[string]string{"boundary": partes.Boundary()})},
	} {
		fmt.Fprintf(&mensagem, "%s: %s\r\n", cabecalho[0], cabecalho[1])
	}
	mensagem.WriteString("\r\n")
	mensagem.Write(corpo.Bytes())
	return mensagem.Bytes(), nil
}

func acrescentar(partes *multipart.Writer, tipo string, conteudo []byte) error {
	destino, err := partes.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {tipo + "; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return err
	}
	codificado := quotedprintable.NewWriter(destino)
	if _, err := codificado.Write(conteudo); err != nil {
		return err
	}
	return codificado.Close()
}

func encurtar(nome string) string {
	letras := []rune(nome)
	if len(letras) <= nomeNoAssunto {
		return nome
	}
	return string(letras[:nomeNoAssunto-1]) + "…"
}
