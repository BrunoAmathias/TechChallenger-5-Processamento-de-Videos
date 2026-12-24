# API

Todas as rotas ficam atrás do gateway, em `http://localhost:8080` no ambiente local. Os corpos são JSON.

## Acesso

| Rota | Corpo | Sucesso | Erros |
|---|---|---|---|
| `POST /api/acesso/usuarios` | `nome`, `email`, `senha` | 201, dados do usuário | 409 `email_ja_cadastrado`, 422 `dados_invalidos` |
| `POST /api/acesso/entrar` | `email`, `senha` | 200, `token`, `expira_em` e `usuario`, além do cookie | 401 `credenciais_invalidas`, 429 `muitas_tentativas` |
| `POST /api/acesso/sair` | | 204, apaga o cookie | |
| `GET /api/acesso/eu` | | 200, dados do usuário | 401 `nao_autenticado` |

As rotas em `/api/videos` exigem o token, pelo cookie ou pelo cabeçalho `Authorization: Bearer <token>`. Sem ele, a resposta é 401 `nao_autenticado`.

## Formato dos erros

```json
{
  "erro": {
    "codigo": "dados_invalidos",
    "mensagem": "Confira os campos indicados.",
    "campos": { "email": "Informe um e-mail válido." }
  }
}
```

Qualquer rota com corpo também pode responder 400 `json_invalido` ou 415 `tipo_nao_suportado`. As rotas de acesso respondem 429 quando recebem, da mesma origem, mais de 10 chamadas por segundo de forma contínua.

`campos` só aparece quando o erro se refere a campos específicos.

## Exemplo

```sh
curl -H 'Content-Type: application/json' \
  -d '{"nome":"Ana","email":"ana@exemplo.com","senha":"senha-da-ana"}' \
  http://localhost:8080/api/acesso/usuarios

curl -H 'Content-Type: application/json' \
  -d '{"email":"ana@exemplo.com","senha":"senha-da-ana"}' \
  http://localhost:8080/api/acesso/entrar
```
