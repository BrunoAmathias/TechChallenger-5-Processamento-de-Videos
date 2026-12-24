# FIAP X: processamento de vídeos

O usuário envia vídeos, acompanha o status e baixa um `.zip` com as imagens extraídas de cada um. O projeto é a evolução do [projeto base](https://github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/tree/f7e36c1bfaafe293ebf7150847657b0e24ece961) para o Hackathon da Fase 5 (POSTECH SOAT).

## O que o sistema faz

- Cadastro e login por e-mail e senha. Cada usuário só vê os próprios vídeos.
- Envio de vários vídeos de uma vez, com processamento em paralelo.
- Lista com o status de cada vídeo e download do `.zip` com uma imagem por segundo.
- E-mail ao usuário quando um vídeo falha, com o motivo e o que fazer.
- Nenhum vídeo aceito se perde, mesmo com um pico de envios ou a queda de um serviço.

A [arquitetura](docs/arquitetura.md#onde-cada-requisito-da-fase-5-é-atendido) mostra onde cada requisito da Fase 5 é atendido e como conferir.

## Como executar

É preciso ter o [Git](https://git-scm.com/downloads) e o [Docker Desktop](https://www.docker.com/products/docker-desktop/), ou o Docker Engine com Docker Compose no Linux. Nada mais: os serviços são compilados dentro dos containers.

```sh
git clone https://github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos.git
cd TechChallenger-5-Processamento-de-Videos
docker compose up -d --build --wait
```

A primeira vez leva alguns minutos, para baixar as imagens. Quando o comando terminar, abra http://localhost:8080, crie uma conta e envie um vídeo.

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

Se o comando informar que uma porta já está em uso, mude `PORTA_GATEWAY` em um `.env` ou feche o programa que usa a porta. Para ver o que aconteceu em um serviço, use `docker compose logs videos`, trocando o nome.

As senhas do [`.env.example`](.env.example) servem apenas para o ambiente local. Para trocá-las, crie um `.env` com os novos valores antes da primeira execução.

## Kubernetes e monitoramento

No Docker Desktop, ative o Kubernetes em **Settings > Kubernetes** com a opção **kubeadm**, que enxerga as imagens criadas na sua máquina. Reserve pelo menos 4 CPUs e 8 GB de memória. Pare antes o Docker Compose, porque os dois usam a porta 8080. No Windows, rode os comandos no Git Bash ou no WSL:

```sh
docker compose down
./scripts/kubernetes.sh
```

O script cria as imagens, instala o metrics-server se faltar, gera as senhas e espera tudo ficar pronto. Rode de novo para aplicar uma mudança. As senhas ficam só no cluster.

| Endereço | O que é |
|---|---|
| http://localhost:8080 | Aplicação |
| http://localhost:3000 | Painel do Grafana. `./scripts/kubernetes.sh senhas` mostra a senha |

A caixa de e-mail de teste fica em http://localhost:8025 enquanto este comando estiver rodando: `kubectl -n fiapx port-forward service/email 8025`.

O teste de pico envia 100 vídeos, 20 por vez, derruba um processador no meio do trabalho e compara os vídeos aceitos com os finalizados, um por um. Deixe o painel do Grafana aberto para ver as cópias aumentando:

```sh
./scripts/teste-de-pico.sh
```

O teste de ponta a ponta usa o sistema como um usuário faria, do cadastro ao aviso por e-mail, e confere o monitoramento:

```sh
./scripts/teste-de-ponta-a-ponta.sh
```

Para seguir um vídeo por todos os serviços, use o identificador dele:

```sh
kubectl -n fiapx logs -l app.kubernetes.io/part-of=fiapx --tail=-1 --max-log-requests=30 | grep <video_id>
```

Para apagar tudo, inclusive os vídeos, use `./scripts/kubernetes.sh remover`.

## Testes

Com o Go, na versão indicada em `go.mod`, e o ffmpeg instalados, e o Docker em execução:

```sh
./scripts/testar.sh
```

O script inicia PostgreSQL, Redis, RabbitMQ, armazenamento e caixa de e-mail descartáveis para os testes de integração. Com `go test ./...`, eles são pulados.

## CI/CD

Dois fluxos do GitHub Actions rodam a cada pull request e a cada mudança na `main`:

| Fluxo | O que faz |
|---|---|
| [CI](.github/workflows/ci.yml) | Análise do código, vulnerabilidades conhecidas, testes com cobertura mínima de 80%, manifestos do Kubernetes e o ambiente completo no Docker Compose |
| [Entrega](.github/workflows/entrega.yml) | Cria um cluster Kubernetes, instala o sistema com o mesmo script usado localmente e roda o teste de ponta a ponta e o de pico. Na `main`, publica no GitHub Container Registry as imagens que passaram |

O cluster do deploy automático existe só durante o teste. A [decisão 009](docs/adr/009-entrega-continua.md) explica a escolha e como seguir para um cluster permanente.

## Organização

```
servicos/              um diretório por microsserviço
  web/                 páginas usadas pelo navegador
  acesso/              cadastro, login e token
  videos/              envio, status e download
  processador/         extração das imagens e geração do .zip
  notificador/         aviso ao usuário em caso de erro
internal/plataforma/   código técnico comum: configuração, logs, métricas, banco, saúde e HTTP
deploy/                Docker Compose, Kubernetes, bancos, filas, rotas e monitoramento
docs/                  arquitetura e decisões
```

## Documentação

- [Arquitetura](docs/arquitetura.md)
- [Decisões de arquitetura](docs/adr/)
- [API](docs/api.md)
- Scripts de criação de recursos: [bancos](deploy/postgres/01-criar-bancos.sh), [tabelas do acesso](servicos/acesso/migracoes/), [tabelas de vídeos](servicos/videos/migracoes/), [tabelas do notificador](servicos/notificador/migracoes/) e [filas](deploy/rabbitmq/definitions.json)
