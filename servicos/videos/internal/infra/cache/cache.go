// Package cache guarda no Redis as listas de vídeos consultadas com frequência.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"
	"uuid"

	"github.com/redis/go-redis/v9"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
)

const (
	// A lista é descartada a cada mudança. A validade curta cobre o caso raro de uma
	// leitura antiga ser gravada logo depois do descarte.
	validade = 10 * time.Second
	// Se o Redis demorar, é mais rápido ler do banco.
	tempoMaximo = 300 * time.Millisecond
)

// Redis implementa aplicacao.Cache. Cada usuário tem um hash com uma lista por limite.
type Redis struct{ cliente *redis.Client }

// Novo prepara o cliente, sem conectar.
func Novo(endereco string) *Redis {
	return &Redis{redis.NewClient(&redis.Options{
		Addr: endereco, MaxRetries: -1,
		DialTimeout: tempoMaximo, ReadTimeout: tempoMaximo, WriteTimeout: tempoMaximo,
	})}
}

func chave(usuarioID uuid.UUID) string { return "videos:lista:" + usuarioID.String() }

// Ler devolve a lista guardada, se houver.
func (r *Redis) Ler(ctx context.Context, usuarioID uuid.UUID, limite int) ([]dominio.Video, bool, error) {
	guardado, err := r.cliente.HGet(ctx, chave(usuarioID), strconv.Itoa(limite)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var videos []dominio.Video
	if err := json.Unmarshal(guardado, &videos); err != nil {
		return nil, false, err
	}
	return videos, true, nil
}

// Gravar guarda a lista por pouco tempo.
func (r *Redis) Gravar(ctx context.Context, usuarioID uuid.UUID, limite int, videos []dominio.Video) error {
	conteudo, err := json.Marshal(videos)
	if err != nil {
		return err
	}
	_, err = r.cliente.TxPipelined(ctx, func(lote redis.Pipeliner) error {
		lote.HSet(ctx, chave(usuarioID), strconv.Itoa(limite), conteudo)
		lote.Expire(ctx, chave(usuarioID), validade)
		return nil
	})
	return err
}

// Descartar esquece todas as listas do usuário.
func (r *Redis) Descartar(ctx context.Context, usuarioID uuid.UUID) error {
	return r.cliente.Del(ctx, chave(usuarioID)).Err()
}

// Fechar encerra as conexões.
func (r *Redis) Fechar() error { return r.cliente.Close() }
