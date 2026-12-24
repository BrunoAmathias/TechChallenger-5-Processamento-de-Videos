# 007. Aviso de erro por e-mail, com caixa de teste local

**Contexto.** O usuário precisa ser avisado quando um vídeo falha. O documento da Fase 5 sugere e-mail ou outro meio.

**Decisão.** O notificador consome os eventos `video.falhou` e envia um e-mail por SMTP, com o nome do vídeo, o motivo e o que fazer. No ambiente local, o servidor é o Mailpit, que mostra as mensagens em http://localhost:8025 e não entrega nada para fora.

**Por que um serviço separado.** O envio depende de um servidor externo, que pode ser lento ou cair. Separado, ele não atrasa o processamento.

**Como evitar avisos repetidos.** O notificador grava o vídeo avisado e envia o e-mail na mesma transação. Um evento repetido encontra o registro e é ignorado.

**Consequências.**
- Trocar a caixa de teste por um servidor real exige só mudar a configuração. O servidor precisa aceitar STARTTLS.
- Com o servidor fora do ar, o aviso espera na fila, sem limite de tentativas.
- Um endereço recusado de forma definitiva não é tentado de novo. A recusa fica no log.
- O SMTP não participa da transação. Se o notificador cair logo depois do envio e antes de gravar, o usuário recebe o mesmo e-mail duas vezes. A alternativa seria arriscar não avisar.
