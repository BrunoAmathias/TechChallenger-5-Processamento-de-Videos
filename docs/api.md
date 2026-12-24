# API

Todas as rotas ficam atrás do gateway, em `http://localhost:8080` no ambiente local. Os corpos são JSON, exceto no envio de vídeo.

## Acesso

| Rota | Corpo | Sucesso | Erros |
|---|---|---|---|
| `POST /api/acesso/usuarios` | `nome`, `email`, `senha` | 201, dados do usuário | 409 `email_ja_cadastrado`, 422 `dados_invalidos` |
| `POST /api/acesso/entrar` | `email`, `senha` | 200, `token`, `expira_em` e `usuario`, além do cookie | 401 `credenciais_invalidas`, 429 `muitas_tentativas` |
| `POST /api/acesso/sair` | | 204, apaga o cookie | |
| `GET /api/acesso/eu` | | 200, dados do usuário | 401 `nao_autenticado` |

As rotas em `/api/videos` exigem o token, pelo cookie ou pelo cabeçalho `Authorization: Bearer <token>`. Sem ele, a resposta é 401 `nao_autenticado`.

## Vídeos

| Rota | Entrada | Sucesso | Erros |
|---|---|---|---|
| `POST /api/videos` | Formulário `multipart/form-data` com um arquivo no campo `video` | 202, dados do vídeo com status `na_fila` | 400 `arquivo_ausente`, 413 `arquivo_grande`, 415 `formato_nao_suportado`, 422 `arquivo_vazio` |
| `GET /api/videos?limite=50` | `limite` opcional, de 1 a 500 | 200, `videos`, do mais novo para o mais antigo, e `tamanho_maximo` em bytes | 400 `limite_invalido` |
| `GET /api/videos/{id}/zip` | | 200, arquivo `.zip` com uma imagem PNG por segundo de vídeo | 404 `video_nao_encontrado`, 409 `sem_resultado` |

São aceitos mp4, mov, avi, mkv, webm, wmv e flv, conferidos pela extensão e pelo início do conteúdo. O limite é de 500 MB por arquivo e pode ser mudado com `TAMANHO_MAXIMO_MB` no `.env`. Para enviar vários vídeos, faça uma chamada para cada um.

Cada usuário só vê e baixa os próprios vídeos: o de outra pessoa responde 404, como se não existisse. O status é `na_fila`, `processando`, `concluido` ou `erro`. Com `concluido`, `imagens` traz a quantidade extraída. Com `erro`, `motivo_erro` traz a explicação.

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

curl -H 'Authorization: Bearer <token>' -F 'video=@praia.mp4' http://localhost:8080/api/videos

curl -H 'Authorization: Bearer <token>' http://localhost:8080/api/videos

curl -H 'Authorization: Bearer <token>' -OJ http://localhost:8080/api/videos/<id>/zip
```
