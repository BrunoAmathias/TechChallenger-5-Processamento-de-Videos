# FIAP X: processamento de vídeos

O usuário envia vídeos, acompanha o status e baixa um `.zip` com as imagens extraídas de cada um. O projeto é a evolução do [projeto base](https://github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/tree/f7e36c1bfaafe293ebf7150847657b0e24ece961) para o Hackathon da Fase 5 (POSTECH SOAT).

## Situação

| Fase | Entrega | Situação |
|---|---|---|
| 1 | Arquitetura, ambiente local e CI | Pronta para validação |
| 2 | Cadastro e login | A fazer |
| 3 | Envio de vídeos e lista de status | A fazer |
| 4 | Processamento em paralelo e download | A fazer |
| 5 | E-mail em caso de erro | A fazer |
| 6 | Kubernetes, monitoramento e teste de pico | A fazer |
| 7 | Deploy automático e documentação final | A fazer |

Nesta fase os serviços sobem, conferem suas dependências e respondem às verificações de saúde. As funções de negócio chegam nas próximas.

## Como executar

É preciso ter o Docker com Docker Compose. Na raiz do projeto, crie o arquivo de configuração local, uma única vez, e suba o ambiente:

```sh
cp .env.example .env
docker compose up -d --build --wait
```

| Endereço | O que é |
|---|---|
| http://localhost:8080/api/acesso/saude/pronto | Saúde do serviço de acesso |
| http://localhost:8080/api/videos/saude/pronto | Saúde do serviço de vídeos |
| http://localhost:15672 | Painel do RabbitMQ (`fiapx` / `fiapx-local`) |

Para conferir o ambiente inteiro (no Windows, use o Git Bash ou o WSL):

```sh
./scripts/verificar-ambiente.sh
```

Para parar, use `docker compose down`. Acrescente `-v` só se quiser apagar também os dados.

As senhas do `.env.example` servem apenas para o ambiente local. Para trocá-las, edite o `.env` antes da primeira execução.

## Testes

Com o Go instalado, na versão indicada em `go.mod`:

```sh
go test ./...
```

O [CI](.github/workflows/ci.yml) roda a cada pull request: análise do código, vulnerabilidades conhecidas, testes e o ambiente completo no Docker Compose.

## Organização

```
servicos/              um diretório por microsserviço
  acesso/              cadastro, login e token
  videos/              envio, status e download
  processador/         extração das imagens e geração do .zip
  notificador/         aviso ao usuário em caso de erro
internal/plataforma/   código técnico comum: configuração, logs, saúde e servidor HTTP
deploy/                scripts de criação dos bancos, das filas e rotas do gateway
docs/                  arquitetura e decisões
```

## Documentação

- [Arquitetura](docs/arquitetura.md)
- [Decisões de arquitetura](docs/adr/)
- Scripts de criação de recursos: [bancos](deploy/postgres/01-criar-bancos.sh) e [filas](deploy/rabbitmq/definitions.json)
