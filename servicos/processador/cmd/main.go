// Comando processador: extração das imagens e geração do .zip.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/armazenamento"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/mensageria"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/aplicacao"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/infra/arquivos"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/infra/eventos"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/infra/ffmpeg"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/infra/metricas"
)

const (
	filaPedidos = "processador.pedidos"
	filaFalhas  = "processador.falhas"

	// Ao encerrar, espera os vídeos em andamento. Os que não terminarem voltam para a fila.
	// O prazo para o container parar (stop_grace_period) precisa ser maior.
	prazoParaTerminar = 45 * time.Second
)

func main() {
	servico.Principal("processador", montar)
}

func montar(ctx context.Context, log *slog.Logger, cfg *config.Leitor) (servico.Partes, error) {
	rabbitURL := cfg.Obrigatoria("RABBITMQ_URL")
	armazenamentoCfg := armazenamento.LerConfig(cfg)
	// Precisa ser exclusiva desta cópia, porque é esvaziada no início.
	pasta := cfg.Obrigatoria("PASTA_DE_TRABALHO")
	simultaneos := cfg.Numero("VIDEOS_SIMULTANEOS", 2)
	// Somado às esperas, precisa ficar abaixo dos 30 minutos que o RabbitMQ aguarda pela
	// confirmação de uma mensagem.
	tempoMaximo := time.Duration(cfg.Numero("TEMPO_MAXIMO_MINUTOS", 15)) * time.Minute
	if err := cfg.Erro(); err != nil {
		return servico.Partes{}, err
	}

	videos, erroVideos := armazenamento.Abrir(armazenamentoCfg, "videos")
	resultados, erroResultados := armazenamento.Abrir(armazenamentoCfg, "resultados")
	if err := errors.Join(erroVideos, erroResultados, limpar(pasta)); err != nil {
		return servico.Partes{}, err
	}

	guardados := arquivos.Arquivos{Videos: videos, Resultados: resultados}
	publicador := mensageria.NovoPublicador(rabbitURL)
	processador := &aplicacao.Processador{
		Arquivos:    guardados,
		Extrator:    ffmpeg.Extrator{},
		Eventos:     eventos.Publicador{Enviar: publicador.Publicar},
		Log:         log,
		Pasta:       pasta,
		TempoMaximo: tempoMaximo,
		Medir:       metricas.Medir,
	}
	pedidos := &mensageria.Consumidor{
		URL: rabbitURL, Fila: filaPedidos, Simultaneos: simultaneos, PrazoParaTerminar: prazoParaTerminar, Log: log,
		Tratar: eventos.AoReceber(log, processador.Processar, guardados.Verificar),
	}
	falhas := &mensageria.Consumidor{
		URL: rabbitURL, Fila: filaFalhas, Simultaneos: 1, PrazoParaTerminar: prazoParaTerminar, Log: log,
		Tratar: eventos.AoReceber(log, processador.Desistir, guardados.Verificar),
	}

	ctxConsumo, parar := context.WithCancel(ctx)
	var emAndamento sync.WaitGroup
	emAndamento.Go(func() { pedidos.Executar(ctxConsumo) })
	emAndamento.Go(func() { falhas.Executar(ctxConsumo) })
	return servico.Partes{
		Verificacoes: map[string]saude.Verificacao{
			"mensageria":    saude.RabbitMQ(rabbitURL, filaPedidos),
			"armazenamento": guardados.Verificar,
		},
		Encerrar: func() {
			parar()
			emAndamento.Wait()
			publicador.Fechar()
		},
	}, nil
}

// limpar apaga da pasta de trabalho as sobras de uma queda anterior.
func limpar(pasta string) error {
	sobras, err := os.ReadDir(pasta)
	if err != nil {
		return err
	}
	for _, sobra := range sobras {
		err = errors.Join(err, os.RemoveAll(filepath.Join(pasta, sobra.Name())))
	}
	return err
}
