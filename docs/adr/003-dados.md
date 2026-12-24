# 003. Um banco PostgreSQL por serviço e Redis só como cache

**Contexto.** Os dados precisam ser persistidos, e microsserviços que dividem tabelas perdem a independência.

**Decisão.** Acesso, vídeos e notificador têm, cada um, seu banco e seu usuário no PostgreSQL. No ambiente local, os três bancos ficam na mesma instância. O Redis guarda a lista de status, que é consultada repetidamente pela tela.

**Por que PostgreSQL.** Os dados são relacionais, e o padrão outbox exige transação entre o vídeo e o evento.

**Consequências.**
- Separar um banco em outra instância exige mudar apenas a variável `BANCO_URL` do serviço.
- Não há consulta que una dados de dois serviços. O evento leva o que o consumidor precisa, como o e-mail do usuário.
- Perder o Redis deixa a listagem mais lenta, mas não perde dados.
