-- Conta as tentativas de login recentes por e-mail e endereço de origem.
CREATE TABLE tentativas_login (
    email      text        NOT NULL,
    origem     text        NOT NULL,
    quantidade integer     NOT NULL,
    expira_em  timestamptz NOT NULL,
    PRIMARY KEY (email, origem)
);

CREATE INDEX tentativas_login_expira_em ON tentativas_login (expira_em);
