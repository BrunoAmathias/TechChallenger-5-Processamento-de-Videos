# 002. RabbitMQ com eventos gravados no banco antes da publicação

**Contexto.** Nenhuma requisição pode se perder em um pico. Gravar no banco e publicar na fila são duas operações: uma pode funcionar e a outra falhar.

**Decisão.** Usar RabbitMQ, com filas do tipo quorum. O serviço de vídeos grava o vídeo e o evento na mesma transação (padrão outbox) e só apaga o evento depois da confirmação do RabbitMQ. Os consumidores confirmam a mensagem apenas ao terminar o trabalho.

**Por que não Kafka.** O caso é uma fila de trabalho: cada pedido vai para um processador, com novas tentativas individuais. O RabbitMQ oferece isso pronto. O Kafka se justificaria pela releitura do histórico ou por um volume muito maior.

**Consequências.**
- O envio de vídeos não depende do RabbitMQ no ar. Por isso, ele não conta na verificação de saúde do serviço de vídeos.
- Uma mensagem pode ser entregue mais de uma vez, então todo consumidor precisa ser idempotente.
- O limite é de três novas entregas por pedido. Depois disso, ele vai para `processador.falhas`. Contam as quedas do processador e as falhas do próprio pedido. Não contam o armazenamento fora do ar nem o encerramento normal do processador.
- Essa diferença depende de como a mensagem é devolvida. Desde o RabbitMQ 4.3, nas filas quorum, [só `basic.reject` conta para o limite, e `basic.nack` não](https://www.rabbitmq.com/docs/4.3/quorum-queues).
- As demais filas ficam sem limite, por uma política do RabbitMQ. Uma mudança de status só sai da fila depois de gravada.
- O `.zip` tem sempre o mesmo endereço para um vídeo. Se o pedido for repetido depois de pronto, o processador só repete o aviso.
- O RabbitMQ devolve à fila mensagens sem confirmação por 30 minutos (valor padrão). O tempo máximo por vídeo precisa ficar abaixo disso.
- Com uma única instância local, a fila sobrevive à reinicialização, mas não à perda do disco.
