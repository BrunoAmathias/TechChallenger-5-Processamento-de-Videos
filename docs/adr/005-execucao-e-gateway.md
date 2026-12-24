# 005. Docker Compose, Kubernetes local e Traefik

**Contexto.** O documento da Fase 5 aceita Kubernetes ou Docker Compose. O projeto precisa ser fácil de executar e também demonstrar escala.

**Decisão.** Usar Docker Compose no desenvolvimento e Kubernetes local, a partir da Fase 6, para o escalonamento automático. O Traefik é a única entrada nos dois ambientes.

**Por que Traefik.** O Ingress NGINX, usado com frequência no Kubernetes, [deixou de receber correções em março de 2026](https://kubernetes.io/blog/2025/11/11/ingress-nginx-retirement/index.html).

**Consequências.**
- Não há custo de nuvem.
- Processador e notificador não têm rota pública.
- No Docker Compose, as rotas ficam em arquivo. Assim, o gateway não precisa de acesso ao socket do Docker.
- Há duas descrições do ambiente para manter, a do Compose e a do Kubernetes.
