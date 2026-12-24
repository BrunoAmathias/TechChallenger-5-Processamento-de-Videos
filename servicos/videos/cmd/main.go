// Comando videos: envio e status dos vídeos.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/armazenamento"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/banco"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/mensageria"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/aplicacao"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/infra/api"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/infra/cache"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/infra/eventos"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/infra/metricas"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/infra/postgres"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/migracoes"
)

const (
	intervaloDePublicacao = 2 * time.Second
	prazoParaTerminar     = 5 * time.Second
)

func main() {
	servico.Principal("videos", montar)
}

func montar(ctx context.Context, log *slog.Logger, cfg *config.Leitor) (servico.Partes, error) {
	bancoURL := cfg.Obrigatoria("BANCO_URL")
	redisEndereco := cfg.Obrigatoria("REDIS_ENDERECO")
	rabbitURL := cfg.Obrigatoria("RABBITMQ_URL")
	armazenamentoCfg := armazenamento.LerConfig(cfg)
	maximoMB := cfg.Numero("TAMANHO_MAXIMO_MB", 500)
	if err := cfg.Erro(); err != nil {
		return servico.Partes{}, err
	}

	arquivos, erroArquivos := armazenamento.Abrir(armazenamentoCfg, "videos")
	resultados, erroResultados := armazenamento.Abrir(armazenamentoCfg, "resultados")
	if err := errors.Join(erroArquivos, erroResultados); err != nil {
		return servico.Partes{}, err
	}
	conexoes, err := banco.Abrir(ctx, bancoURL, migracoes.Arquivos)
	if err != nil {
		return servico.Partes{}, fmt.Errorf("abrir o banco: %w", err)
	}
	listas := cache.Novo(redisEndereco)
	publicador := mensageria.NovoPublicador(rabbitURL)
	despachante := eventos.NovoDespachante(postgres.Eventos{Conexoes: conexoes}, publicador.Publicar, intervaloDePublicacao, log)

	videos := &aplicacao.Videos{
		Arquivos:      arquivos,
		Resultados:    resultados,
		Repositorio:   postgres.Videos{Conexoes: conexoes},
		Cache:         listas,
		Log:           log,
		TamanhoMaximo: int64(maximoMB) << 20,
		AoCriar:       despachante.Avisar,
		Contar:        metricas.Contar,
	}
	andamento := &mensageria.Consumidor{
		URL: rabbitURL, Fila: "videos.resultados", Simultaneos: 10, PrazoParaTerminar: prazoParaTerminar, Log: log,
		Tratar: eventos.AoReceber(log, videos.Atualizar),
	}

	ctxEventos, pararEventos := context.WithCancel(ctx)
	var emAndamento sync.WaitGroup
	emAndamento.Go(func() { despachante.Executar(ctxEventos) })
	emAndamento.Go(func() { andamento.Executar(ctxEventos) })
	return servico.Partes{
		Rotas: api.Nova(videos, log).Registrar,
		// Sem Redis ou RabbitMQ, o serviço continua recebendo vídeos. Por isso eles não
		// entram aqui: tirá-lo do ar por causa deles recusaria envios à toa.
		Verificacoes: map[string]saude.Verificacao{
			"banco":         conexoes.Ping,
			"armazenamento": arquivos.Verificar,
		},
		Encerrar: func() {
			pararEventos()
			emAndamento.Wait()
			publicador.Fechar()
			_ = listas.Fechar()
			conexoes.Close()
		},
	}, nil
}
