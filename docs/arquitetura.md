# Arquitetura

O envio e o processamento são separados por uma fila. Quem envia recebe a confirmação assim que o vídeo está guardado, e os processadores trabalham em paralelo, no ritmo que conseguirem.

O [README](../README.md) explica como executar.

## Componentes

```mermaid
flowchart TB
    usuario([Navegador]) --> gateway[Gateway<br/>Traefik]
    gateway --> web[Web<br/>páginas]
    gateway --> acesso[Acesso]
    gateway --> videos[Vídeos]
    acesso --> bda[(PostgreSQL<br/>acesso)]
    videos --> bdv[(PostgreSQL<br/>videos)]
    videos --> redis[(Redis)]
    videos <--> s3[(Armazenamento S3<br/>SeaweedFS)]
    videos <--> fila{{RabbitMQ}}
    fila <--> processador[Processador<br/>várias cópias]
    processador <--> s3
    fila --> notificador[Notificador]
    notificador --> bdn[(PostgreSQL<br/>notificador)]
    notificador --> email([E-mail])
```

| Serviço | Responsabilidade | Dados próprios |
|---|---|---|
| Web | Páginas usadas pelo navegador | Nenhum |
| Acesso | Cadastro, login e emissão do token | Usuários e hash das senhas |
| Vídeos | Envio, status e download, sempre restritos ao dono do vídeo | Vídeos, status e eventos a publicar |
| Processador | Extração de uma imagem por segundo e geração do `.zip` | Nenhum |
| Notificador | E-mail ao usuário quando um vídeo falha | Avisos já enviados |

Nenhum serviço acessa o banco de outro. Cada um tem seu usuário no PostgreSQL, sem permissão de conexão nos demais bancos.

## Login e rotas protegidas

```mermaid
sequenceDiagram
    actor U as Usuário
    participant G as Gateway
    participant A as Acesso
    participant V as Vídeos
    U->>G: e-mail e senha
    G->>A: entrar
    A-->>U: token em cookie HttpOnly
    U->>G: rota de vídeos, com o token
    G->>A: o token é válido?
    alt válido
        A-->>G: identificação do usuário
        G->>V: requisição com X-Usuario-Id
        V-->>U: resposta
    else inválido ou ausente
        A-->>U: 401
    end
```

A [decisão 006](adr/006-autenticacao.md) explica a escolha e seus limites.

## Do envio ao download

```mermaid
sequenceDiagram
    actor U as Usuário
    participant V as Vídeos
    participant S as Armazenamento
    participant B as Banco de vídeos
    participant F as RabbitMQ
    participant P as Processador
    U->>V: envia o vídeo, com token
    V->>S: grava o arquivo
    V->>B: grava o vídeo e o evento na mesma transação
    V-->>U: 202, vídeo na fila
    V->>F: publica video.enviado e espera a confirmação
    F->>P: entrega o pedido
    P->>F: video.processando
    P->>S: lê o vídeo e grava o .zip
    P->>F: video.concluido
    P->>F: confirma o pedido
    F->>V: atualiza o status
    U->>V: baixa o .zip
```

## Status do vídeo

```mermaid
stateDiagram-v2
    [*] --> na_fila: envio aceito
    na_fila --> processando
    processando --> concluido
    processando --> erro
    na_fila --> erro: tentativas esgotadas
    concluido --> [*]
    erro --> [*]
```

## Mensageria

| Exchange | Evento | Fila | Quem consome |
|---|---|---|---|
| `fiapx.videos` | `video.enviado` | `processador.pedidos` | Processador |
| `fiapx.videos` | `video.processando`, `video.concluido`, `video.falhou` | `videos.resultados` | Vídeos |
| `fiapx.videos` | `video.falhou` | `notificador.falhas` | Notificador |
| `fiapx.falhas` | Pedidos que esgotaram as tentativas | `processador.falhas` | Processador, que publica `video.falhou` |

## Como nenhuma requisição se perde

A garantia vale para todo vídeo confirmado ao usuário com o código 202: ele termina como `concluido` ou `erro`.

| Situação | O que acontece |
|---|---|
| Pico de envios | Os pedidos esperam na fila, gravada em disco, e mais cópias do processador podem ser iniciadas |
| RabbitMQ fora do ar durante o envio | O evento fica no banco de vídeos e é publicado quando a fila voltar |
| Redis fora do ar | O envio continua, e a lista é lida direto do banco |
| Processador cai no meio do trabalho | O pedido não foi confirmado, então volta para a fila |
| Armazenamento fora do ar durante o trabalho | O pedido volta para a fila sem gastar tentativa, com espera de até um minuto entre elas |
| Falha que se repete | Após três novas tentativas, o pedido vai para `processador.falhas` e o vídeo recebe o status `erro` |
| Arquivo inválido | O erro é definitivo: o vídeo vai direto para `erro`, sem novas tentativas |
| Servidor de e-mail fora do ar | O aviso volta para a fila e é enviado quando o servidor voltar |
| Muitas requisições ao mesmo tempo | O Kubernetes cria mais cópias das APIs, e o gateway divide as requisições entre elas |
| Vídeo que não termina | Após 15 minutos de extração, o vídeo recebe o status `erro` |
| Processador encerrado de propósito | Ele para de receber pedidos e tem 45 segundos para terminar os atuais. Os que sobrarem voltam para a fila |
| O mesmo evento chega duas vezes | O consumidor identifica o vídeo e não repete o resultado nem o e-mail |

## Escala

Os serviços não guardam estado local, então podem ter várias cópias. O processador escala separadamente das APIs, porque é ele que consome CPU. Cada cópia processa `VIDEOS_SIMULTANEOS` vídeos por vez, e as cópias dividem a mesma fila.

No Kubernetes, a quantidade de cópias acompanha o uso de CPU:

| Serviço | Mínimo | Máximo | Quando aumenta |
|---|---|---|---|
| Processador, com um vídeo por cópia | 2 | 6 | CPU média acima de 80% do valor reservado |
| Vídeos | 2 | 4 | A mesma regra |
| Acesso | 2 | 4 | A mesma regra |

Ao reduzir, nada se perde: o processador termina o vídeo atual ou o devolve para a fila, e o serviço de vídeos tem até 10 minutos para concluir os envios que está recebendo. A [decisão 008](adr/008-escala-e-monitoramento.md) explica as escolhas.

## Monitoramento

Cada serviço expõe suas medidas na porta 9090, que não é acessível pelo gateway. O Prometheus encontra as cópias sozinho e lê também o tamanho das filas no RabbitMQ. O painel do Grafana mostra:

| O que | Medida |
|---|---|
| Vídeos enviados, concluídos e com erro | `fiapx_videos_total`, por status |
| Tamanho da fila | `rabbitmq_detailed_queue_messages_ready` e `_unacked` |
| Tempo por vídeo | `fiapx_processamento_segundos` |
| Tempo de resposta e falhas das APIs | `fiapx_http_segundos`, por rota e código |
| Cópias de cada serviço | `up` |

Três ou mais vídeos com erro em cinco minutos geram um alerta por e-mail à operação.

Os logs são linhas em JSON com o campo `servico`. Tudo o que diz respeito a um vídeo leva também o `video_id`, o mesmo em todos os serviços. Filtrar por ele mostra o caminho completo, do envio ao resultado.

## Organização do código

Cada serviço segue a arquitetura limpa, com dependências sempre apontando para dentro:

```
servicos/<nome>/cmd                  montagem e início do serviço
servicos/<nome>/internal/dominio     regras de negócio, sem dependência externa
servicos/<nome>/internal/aplicacao   casos de uso e interfaces de que eles precisam
servicos/<nome>/internal/infra       HTTP, banco, fila e armazenamento
```

O compilador do Go impede que um serviço importe o `internal` de outro. Só `internal/plataforma`, com código técnico e sem regra de negócio, é compartilhado. As camadas de cada serviço surgem junto com a primeira função de negócio dele.

## Segurança

| Risco | Proteção |
|---|---|
| Adivinhação de senha | Senhas com bcrypt, cinco tentativas a cada 15 minutos e limite de chamadas por origem |
| Acesso ao vídeo de outra pessoa | Toda consulta filtra pelo dono, e o vídeo alheio responde 404 |
| Usuário forjado | O gateway descarta os cabeçalhos de identidade enviados pelo cliente. No Kubernetes, só ele alcança as APIs |
| Token roubado por script | Cookie `HttpOnly` e `SameSite=Strict`, e páginas que só aceitam scripts do próprio site |
| Vídeo malicioso | O ffmpeg só abre arquivos locais, tem tempo máximo e roda sem root. No Kubernetes, o processador só alcança a fila e o armazenamento |
| Senhas no repositório | No Kubernetes, são geradas na instalação. As do `.env.example` servem só ao ambiente local |

## Limites conhecidos

O sistema foi feito para rodar localmente. Antes de abri-lo para a internet, seria preciso:

- Usar HTTPS no gateway e ligar `COOKIE_SEGURO`.
- Confirmar o e-mail no cadastro. Hoje, alguém pode cadastrar o endereço de outra pessoa.
- Preservar o endereço de origem no balanceador. No Kubernetes local, todos podem aparecer com o mesmo, e aí dividem o limite de chamadas de login.
- Limitar o espaço por usuário e apagar vídeos antigos. Hoje, nada é apagado.
- Replicar o PostgreSQL, o RabbitMQ e o armazenamento, e fazer cópias de segurança. Hoje, há uma cópia de cada.

## Onde cada requisito da Fase 5 é atendido

| Requisito | Solução | Como conferir |
|---|---|---|
| Processar mais de um vídeo ao mesmo tempo | Várias cópias do processador consumindo a mesma fila | Enviar vários vídeos e ver mais de um como "Processando", ou rodar `scripts/verificar-ambiente.sh` |
| Não perder requisição em picos | Evento gravado com o vídeo, fila durável e confirmação manual | `scripts/teste-de-pico.sh`, que derruba um processador e compara os vídeos um por um |
| Usuário e senha | [Serviço de acesso](../servicos/acesso) e token conferido no gateway | Abrir `/api/videos` sem login: a resposta é 401 |
| Listagem de status dos vídeos de um usuário | [Serviço de vídeos](../servicos/videos), com cache no Redis | Página inicial, depois do login |
| Notificação em caso de erro | [Notificador](../servicos/notificador) por e-mail | Enviar um arquivo corrompido e abrir a caixa de teste |
| Persistir os dados | PostgreSQL e armazenamento S3 em volumes | `docker compose down` e `up`: os vídeos continuam lá |
| Arquitetura que permita escalar | Serviços sem estado e [escalonamento automático](../deploy/kubernetes/escala.yaml) | Painel do Grafana durante o teste de pico |
| Versionado no GitHub | Um pull request por fase | [Pull requests](https://github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/pulls?q=is%3Apr) |
| Testes | Unitários, de integração, do ambiente, de ponta a ponta e de pico | `scripts/testar.sh` e a aba Actions |
| CI/CD | [CI](../.github/workflows/ci.yml) e [Entrega](../.github/workflows/entrega.yml) | [Aba Actions](https://github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/actions) |
| Containers | Docker, com Docker Compose e Kubernetes | [README](../README.md) |
| Mensageria | RabbitMQ | [Decisão 002](adr/002-rabbitmq-e-outbox.md) |
| Banco de dados e cache | PostgreSQL e Redis | [Decisão 003](adr/003-dados.md) |
| Monitoramento | Prometheus e Grafana | [Decisão 008](adr/008-escala-e-monitoramento.md) |
| Documentação da arquitetura | Este documento e as [decisões](adr/README.md) | |
| Script de criação do banco e de outros recursos | [Bancos](../deploy/postgres/01-criar-bancos.sh), tabelas do [acesso](../servicos/acesso/migracoes), de [vídeos](../servicos/videos/migracoes) e do [notificador](../servicos/notificador/migracoes), e [filas](../deploy/rabbitmq/definitions.json) | Rodam sozinhos na primeira execução |
