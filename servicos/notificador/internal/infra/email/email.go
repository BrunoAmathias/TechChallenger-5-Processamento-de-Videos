// Package email envia os avisos por SMTP.
package email

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/internal/dominio"
)

const tempoMaximo = 30 * time.Second

// Config são os dados do servidor de e-mail.
type Config struct {
	Servidor  string // máquina e porta
	Usuario   string // vazio se o servidor não pedir autenticação
	Senha     string
	Seguro    bool   // exige TLS, por STARTTLS
	Remetente string // aceita "Nome <endereco>"
	// Aplicacao é o endereço do sistema, usado no link da mensagem.
	Aplicacao string
}

// Carteiro implementa aplicacao.Carteiro.
type Carteiro struct {
	cfg       Config
	maquina   string
	remetente mail.Address
}

// Novo confere a configuração, sem conectar.
func Novo(cfg Config) (*Carteiro, error) {
	maquina, _, err := net.SplitHostPort(cfg.Servidor)
	if err != nil {
		return nil, fmt.Errorf("endereço do servidor de e-mail: %w", err)
	}
	remetente, err := mail.ParseAddress(cfg.Remetente)
	if err != nil {
		return nil, fmt.Errorf("remetente dos e-mails: %w", err)
	}
	return &Carteiro{cfg, maquina, *remetente}, nil
}

// Enviar entrega o aviso ao servidor de e-mail.
func (c *Carteiro) Enviar(ctx context.Context, falha dominio.Falha) error {
	destinatario, err := mail.ParseAddress(falha.Email)
	if err != nil {
		return fmt.Errorf("%w: %w", dominio.ErrDestinatarioRecusado, err)
	}
	mensagem, err := montar(falha, c.remetente, *destinatario, c.cfg.Aplicacao, time.Now())
	if err != nil {
		return fmt.Errorf("montar o e-mail: %w", err)
	}

	ctx, cancelar := context.WithTimeout(ctx, tempoMaximo)
	defer cancelar()
	conexao, err := (&net.Dialer{}).DialContext(ctx, "tcp", c.cfg.Servidor)
	if err != nil {
		return fmt.Errorf("conectar ao servidor de e-mail: %w", err)
	}
	// O pacote smtp não conhece contexto: fechar a conexão é o que interrompe o envio.
	parar := context.AfterFunc(ctx, func() { _ = conexao.Close() })
	defer parar()
	cliente, err := c.iniciar(conexao)
	if err != nil {
		return errors.Join(err, conexao.Close())
	}
	defer cliente.Close() //nolint:errcheck // depois do Quit, já está fechado

	if err := entregar(cliente, c.remetente.Address, destinatario.Address, mensagem); err != nil {
		return err
	}
	// A mensagem já foi aceita. Um erro na despedida não pode provocar outro envio.
	_ = cliente.Quit()
	return nil
}

// iniciar abre a conversa com o servidor, protege a conexão e se identifica. Sem TLS, só
// envia para a caixa de teste local: o pacote smtp se recusa a mandar a senha aberta.
func (c *Carteiro) iniciar(conexao net.Conn) (*smtp.Client, error) {
	cliente, err := smtp.NewClient(conexao, c.maquina)
	if err != nil {
		return nil, fmt.Errorf("iniciar a conversa com o servidor de e-mail: %w", err)
	}
	if c.cfg.Seguro {
		if err := cliente.StartTLS(&tls.Config{ServerName: c.maquina, MinVersion: tls.VersionTLS12}); err != nil {
			return nil, fmt.Errorf("proteger a conexão com o servidor de e-mail: %w", err)
		}
	}
	if c.cfg.Usuario != "" {
		if err := cliente.Auth(smtp.PlainAuth("", c.cfg.Usuario, c.cfg.Senha, c.maquina)); err != nil {
			return nil, fmt.Errorf("autenticar no servidor de e-mail: %w", err)
		}
	}
	return cliente, nil
}

func entregar(cliente *smtp.Client, remetente, destinatario string, mensagem []byte) error {
	if err := cliente.Mail(remetente); err != nil {
		return fmt.Errorf("informar o remetente: %w", err)
	}
	if err := cliente.Rcpt(destinatario); err != nil {
		// Os códigos 5xx são definitivos. Os 4xx pedem para tentar mais tarde.
		var resposta *textproto.Error
		if errors.As(err, &resposta) && resposta.Code >= 500 {
			return fmt.Errorf("%w: %w", dominio.ErrDestinatarioRecusado, err)
		}
		return fmt.Errorf("informar o destinatário: %w", err)
	}
	escrita, err := cliente.Data()
	if err != nil {
		return fmt.Errorf("iniciar a mensagem: %w", err)
	}
	if _, err := escrita.Write(mensagem); err != nil {
		return fmt.Errorf("enviar a mensagem: %w", err)
	}
	if err := escrita.Close(); err != nil {
		return fmt.Errorf("concluir a mensagem: %w", err)
	}
	return nil
}
