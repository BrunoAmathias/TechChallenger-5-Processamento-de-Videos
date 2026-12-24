# FIAP X: processamento de vídeos

O usuário envia vídeos, acompanha o status e baixa um `.zip` com as imagens extraídas de cada um. O projeto é a evolução do [projeto base](https://github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/tree/f7e36c1bfaafe293ebf7150847657b0e24ece961) para o Hackathon da Fase 5 (POSTECH SOAT).

## Situação

| Fase | Entrega | Situação |
|---|---|---|
| 1 | Arquitetura, ambiente local e CI | Pronta para validação |
| 2 | Cadastro e login | Pronta para validação |
| 3 | Envio de vídeos e lista de status | Pronta para validação |
| 4 | Processamento em paralelo e download | Pronta para validação |
| 5 | E-mail em caso de erro | Pronta para validação |
| 6 | Kubernetes, monitoramento e teste de pico | A fazer |
| 7 | Deploy automático e documentação final | A fazer |

Já é possível criar uma conta, enviar vários vídeos de uma vez, acompanhar o processamento de cada um e baixar as imagens. Se um vídeo falhar, o usuário recebe um e-mail com o motivo.

## Como executar

É preciso ter o Docker com Docker Compose. Na raiz do projeto:

```sh
docker compose up -d --build --wait
```

| Endereço | O que é |
|---|---|
| http://localhost:8080 | Aplicação |
| http://localhost:8025 | Caixa de e-mail de teste, que recebe os avisos de erro |
| http://localhost:15672 | Painel do RabbitMQ (`fiapx` / `fiapx-local`) |

O padrão são quatro vídeos processados ao mesmo tempo: duas cópias do processador, com dois vídeos cada. Para mudar, ajuste `PROCESSADOR_COPIAS` e `VIDEOS_SIMULTANEOS` em um `.env`.

Para conferir o ambiente inteiro, incluindo a queda dos processadores no meio do trabalho (cerca de um minuto; no Windows, use o Git Bash ou o WSL):

```sh
./scripts/verificar-ambiente.sh
```

Nenhum e-mail sai para a internet. Para enviar de verdade, defina os valores `SMTP_*` e `EMAIL_REMETENTE` em um `.env`, como explica o [`.env.example`](.env.example).

Para parar, use `docker compose down`. Acrescente `-v` só se quiser apagar também os dados.

As senhas do [`.env.example`](.env.example) servem apenas para o ambiente local. Para trocá-las, crie um `.env` com os novos valores antes da primeira execução.

## Testes

Com o Go, na versão indicada em `go.mod`, e o ffmpeg instalados, e o Docker em execução:

```sh
./scripts/testar.sh
```

O script inicia PostgreSQL, Redis, RabbitMQ, armazenamento e caixa de e-mail descartáveis para os testes de integração. Com `go test ./...`, eles são pulados.

O [CI](.github/workflows/ci.yml) roda a cada pull request: análise do código, vulnerabilidades conhecidas, testes com cobertura mínima de 80% e o ambiente completo no Docker Compose.

## Organização

```
servicos/              um diretório por microsserviço
  web/                 páginas usadas pelo navegador
  acesso/              cadastro, login e token
  videos/              envio, status e download
  processador/         extração das imagens e geração do .zip
  notificador/         aviso ao usuário em caso de erro
internal/plataforma/   código técnico comum: configuração, logs, banco, saúde e HTTP
deploy/                scripts de criação dos bancos, das filas e rotas do gateway
docs/                  arquitetura e decisões
```

## Documentação

- [Arquitetura](docs/arquitetura.md)
- [Decisões de arquitetura](docs/adr/)
- [API](docs/api.md)
- Scripts de criação de recursos: [bancos](deploy/postgres/01-criar-bancos.sh), [tabelas do acesso](servicos/acesso/migracoes/), [tabelas de vídeos](servicos/videos/migracoes/), [tabelas do notificador](servicos/notificador/migracoes/) e [filas](deploy/rabbitmq/definitions.json)
