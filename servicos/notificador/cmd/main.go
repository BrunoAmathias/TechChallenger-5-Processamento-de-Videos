// Comando notificador: aviso ao usuário quando um vídeo falha.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/banco"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/mensageria"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/internal/aplicacao"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/internal/infra/email"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/internal/infra/eventos"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/internal/infra/postgres"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/notificador/migracoes"
)

const (
	filaFalhas        = "notificador.falhas"
	enviosSimultaneos = 2
	prazoParaTerminar = 5 * time.Second
)

func main() {
	servico.Principal("notificador", montar)
}

func montar(ctx context.Context, log *slog.Logger, cfg *config.Leitor) (servico.Partes, error) {
	bancoURL := cfg.Obrigatoria("BANCO_URL")
	rabbitURL := cfg.Obrigatoria("RABBITMQ_URL")
	emailCfg := email.Config{
		Servidor:  cfg.Obrigatoria("SMTP_SERVIDOR"),
		Usuario:   cfg.Opcional("SMTP_USUARIO", ""),
		Senha:     cfg.Opcional("SMTP_SENHA", ""),
		Seguro:    cfg.Opcional("SMTP_SEGURO", "sim") != "nao",
		Remetente: cfg.Obrigatoria("EMAIL_REMETENTE"),
		Aplicacao: cfg.Obrigatoria("ENDERECO_APLICACAO"),
	}
	if err := cfg.Erro(); err != nil {
		return servico.Partes{}, err
	}
	carteiro, err := email.Novo(emailCfg)
	if err != nil {
		return servico.Partes{}, err
	}
	conexoes, err := banco.Abrir(ctx, bancoURL, migracoes.Arquivos)
	if err != nil {
		return servico.Partes{}, fmt.Errorf("abrir o banco: %w", err)
	}

	notificador := &aplicacao.Notificador{Registro: postgres.Avisos{Conexoes: conexoes}, Carteiro: carteiro, Log: log}
	falhas := &mensageria.Consumidor{
		URL: rabbitURL, Fila: filaFalhas, Simultaneos: enviosSimultaneos, PrazoParaTerminar: prazoParaTerminar, Log: log,
		Tratar: eventos.AoReceber(log, notificador.Avisar),
	}
	ctxConsumo, parar := context.WithCancel(ctx)
	var emAndamento sync.WaitGroup
	emAndamento.Go(func() { falhas.Executar(ctxConsumo) })
	return servico.Partes{
		// O servidor de e-mail não entra aqui: sem ele, os avisos esperam na fila.
		Verificacoes: map[string]saude.Verificacao{
			"banco":      conexoes.Ping,
			"mensageria": saude.RabbitMQ(rabbitURL, filaFalhas),
		},
		Encerrar: func() {
			parar()
			emAndamento.Wait()
			conexoes.Close()
		},
	}, nil
}
