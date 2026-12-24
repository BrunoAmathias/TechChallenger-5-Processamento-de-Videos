CREATE TABLE videos (
    id            uuid        PRIMARY KEY,
    usuario_id    uuid        NOT NULL,
    usuario_email text        NOT NULL,
    nome_arquivo  text        NOT NULL,
    tamanho       bigint      NOT NULL CHECK (tamanho > 0),
    status        text        NOT NULL CHECK (status IN ('na_fila', 'processando', 'concluido', 'erro')),
    motivo_erro   text,
    criado_em     timestamptz NOT NULL,
    atualizado_em timestamptz NOT NULL,
    CONSTRAINT videos_motivo_so_com_erro CHECK ((status = 'erro') = (motivo_erro IS NOT NULL))
);

-- O id é um UUIDv7: a ordem dele é a ordem de envio.
CREATE INDEX videos_por_usuario ON videos (usuario_id, id DESC);
