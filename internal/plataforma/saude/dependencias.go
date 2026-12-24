package saude

import (
	"context"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
)

// Postgres verifica a conexão com o banco do serviço.
func Postgres(url string) Verificacao {
	return func(ctx context.Context) error {
		conexao, err := pgx.Connect(ctx, url)
		if err != nil {
			return fmt.Errorf("conectar ao PostgreSQL: %w", err)
		}
		defer conexao.Close(ctx) //nolint:errcheck // conexão só de verificação
		return conexao.Ping(ctx)
	}
}

// Redis verifica a conexão com o cache.
func Redis(endereco string) Verificacao {
	return func(ctx context.Context) error {
		cliente := redis.NewClient(&redis.Options{Addr: endereco})
		defer cliente.Close() //nolint:errcheck // conexão só de verificação
		return cliente.Ping(ctx).Err()
	}
}

// RabbitMQ verifica a conexão com a mensageria e se a fila informada existe.
func RabbitMQ(url, fila string) Verificacao {
	return func(context.Context) error {
		conexao, err := amqp.DialConfig(url, amqp.Config{Dial: amqp.DefaultDial(tempoMaximo)})
		if err != nil {
			return fmt.Errorf("conectar ao RabbitMQ: %w", err)
		}
		defer conexao.Close() //nolint:errcheck // conexão só de verificação

		canal, err := conexao.Channel()
		if err != nil {
			return fmt.Errorf("abrir canal no RabbitMQ: %w", err)
		}
		if _, err = canal.QueueDeclarePassive(fila, true, false, false, false, nil); err != nil {
			return fmt.Errorf("consultar a fila %s: %w", fila, err)
		}
		return nil
	}
}

// HTTP verifica se um endereço responde sem erro de servidor.
func HTTP(url string) Verificacao {
	return func(ctx context.Context) error {
		requisicao, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resposta, err := http.DefaultClient.Do(requisicao)
		if err != nil {
			return err
		}
		defer resposta.Body.Close() //nolint:errcheck // corpo descartado
		if resposta.StatusCode >= http.StatusInternalServerError {
			return fmt.Errorf("resposta inesperada: %s", resposta.Status)
		}
		return nil
	}
}
