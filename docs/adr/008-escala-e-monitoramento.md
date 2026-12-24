# 008. Escalonamento por CPU, Prometheus e Grafana

**Contexto.** O sistema precisa aguentar picos sem perder vídeos, e alguém precisa enxergar o que está acontecendo.

**Decisão.** O HorizontalPodAutoscaler do Kubernetes ajusta as cópias do processador e das APIs pelo uso de CPU. O Prometheus coleta as medidas, e o Grafana mostra o painel e envia o alerta.

**Por que CPU, e não o tamanho da fila.** Extrair imagens ocupa um núcleo por vídeo. Enquanto há fila, os processadores ficam com a CPU no máximo e novas cópias surgem. O tamanho da fila daria uma resposta mais direta, mas exigiria instalar mais um componente, como o [KEDA](https://keda.sh).

**Consequências.**
- O cluster precisa do metrics-server. O Docker Desktop não o traz, então o script o instala.
- As primeiras cópias extras aparecem em cerca de meio minuto. Até lá, os pedidos esperam na fila.
- Se o computador não tiver CPU para todas as cópias, as que sobrarem ficam aguardando (`Pending`), sem prejuízo.
- O gateway abre uma conexão por requisição. Com reuso, as cópias novas das APIs quase não recebiam trabalho nos testes de carga.
- O monitoramento existe só no Kubernetes. O Docker Compose continua leve para o desenvolvimento.
- As dependências (PostgreSQL, RabbitMQ, Redis e armazenamento) têm uma cópia cada. Em produção, seriam serviços gerenciados ou replicados.
