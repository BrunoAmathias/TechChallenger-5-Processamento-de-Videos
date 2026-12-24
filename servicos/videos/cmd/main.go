// Comando videos: envio e status dos vídeos.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/banco"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/aplicacao"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/infra/api"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/infra/armazenamento"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/infra/cache"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/infra/mensageria"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/infra/postgres"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/migracoes"
)

const intervaloDePublicacao = 2 * time.Second

func main() {
	servico.Principal("videos", montar)
}

func montar(ctx context.Context, log *slog.Logger, cfg *config.Leitor) (servico.Partes, error) {
	bancoURL := cfg.Obrigatoria("BANCO_URL")
	redisEndereco := cfg.Obrigatoria("REDIS_ENDERECO")
	rabbitURL := cfg.Obrigatoria("RABBITMQ_URL")
	arquivosCfg := armazenamento.Config{
		Endereco: cfg.Obrigatoria("ARMAZENAMENTO_ENDERECO"),
		Seguro:   cfg.Opcional("ARMAZENAMENTO_SEGURO", "sim") != "nao",
		Regiao:   cfg.Opcional("ARMAZENAMENTO_REGIAO", "us-east-1"),
		Chave:    cfg.Obrigatoria("ARMAZENAMENTO_CHAVE"),
		Segredo:  cfg.Obrigatoria("ARMAZENAMENTO_SEGREDO"),
		Balde:    cfg.Opcional("ARMAZENAMENTO_BALDE_VIDEOS", "videos"),
	}
	maximoMB, erroMaximo := strconv.ParseInt(cfg.Opcional("TAMANHO_MAXIMO_MB", "500"), 10, 32)
	if erroMaximo != nil || maximoMB <= 0 {
		erroMaximo = errors.New("TAMANHO_MAXIMO_MB precisa ser um número maior que zero")
	}
	if err := errors.Join(cfg.Erro(), erroMaximo); err != nil {
		return servico.Partes{}, err
	}

	arquivos, err := armazenamento.Novo(arquivosCfg)
	if err != nil {
		return servico.Partes{}, err
	}
	conexoes, err := banco.Abrir(ctx, bancoURL, migracoes.Arquivos)
	if err != nil {
		return servico.Partes{}, fmt.Errorf("abrir o banco: %w", err)
	}
	listas := cache.Novo(redisEndereco)
	publicador := mensageria.NovoPublicador(rabbitURL, postgres.Eventos{Conexoes: conexoes}, intervaloDePublicacao, log)

	ctxPublicador, pararPublicador := context.WithCancel(ctx)
	var emAndamento sync.WaitGroup
	emAndamento.Go(func() { publicador.Executar(ctxPublicador) })

	videos := &aplicacao.Videos{
		Arquivos:      arquivos,
		Repositorio:   postgres.Videos{Conexoes: conexoes},
		Cache:         listas,
		Log:           log,
		TamanhoMaximo: maximoMB << 20,
		AoCriar:       publicador.Avisar,
	}
	return servico.Partes{
		Rotas: api.Nova(videos, log).Registrar,
		// Sem Redis ou RabbitMQ, o serviço continua recebendo vídeos. Por isso eles não
		// entram aqui: tirá-lo do ar por causa deles recusaria envios à toa.
		Verificacoes: map[string]saude.Verificacao{
			"banco":         conexoes.Ping,
			"armazenamento": arquivos.Verificar,
		},
		Encerrar: func() {
			pararPublicador()
			emAndamento.Wait()
			_ = listas.Fechar()
			conexoes.Close()
		},
	}, nil
}
