-- Eventos gravados na mesma transação do vídeo e ainda não confirmados pelo RabbitMQ.
CREATE TABLE eventos_a_publicar (
    id        bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tipo      text        NOT NULL,
    corpo     jsonb       NOT NULL,
    criado_em timestamptz NOT NULL DEFAULT now()
);
