# Decisões de arquitetura

| Nº | Decisão |
|---|---|
| [001](001-microsservicos-em-go.md) | Quatro microsserviços em Go, em um único repositório |
| [002](002-rabbitmq-e-outbox.md) | RabbitMQ com eventos gravados no banco antes da publicação |
| [003](003-dados.md) | Um banco PostgreSQL por serviço e Redis só como cache |
| [004](004-armazenamento-de-objetos.md) | Vídeos e `.zip` em armazenamento S3, com SeaweedFS |
| [005](005-execucao-e-gateway.md) | Docker Compose, Kubernetes local e Traefik |
| [006](006-autenticacao.md) | Token JWT conferido no gateway |
| [007](007-aviso-por-email.md) | Aviso de erro por e-mail, com caixa de teste local |
| [008](008-escala-e-monitoramento.md) | Escalonamento por CPU, Prometheus e Grafana |
| [009](009-entrega-continua.md) | Deploy em um cluster criado a cada mudança |
