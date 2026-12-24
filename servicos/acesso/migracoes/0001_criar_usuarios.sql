CREATE TABLE usuarios (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    nome       text        NOT NULL,
    email      text        NOT NULL,
    senha_hash text        NOT NULL,
    criado_em  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT usuarios_email_unico UNIQUE (email),
    CONSTRAINT usuarios_email_minusculo CHECK (email = lower(email))
);
