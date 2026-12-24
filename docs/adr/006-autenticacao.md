# 006. Token JWT conferido no gateway

**Contexto.** O sistema precisa ser protegido por usuário e senha, e cada serviço precisa saber de quem é a requisição.

**Decisão.** O serviço de acesso emite um token JWT com validade de uma hora. Antes de encaminhar uma requisição protegida, o Traefik pergunta ao serviço de acesso se o token é válido (ForwardAuth). Se for, a requisição segue com `X-Usuario-Id` e `X-Usuario-Email`. Se não for, o cliente recebe 401 e o serviço de destino nem é chamado.

O navegador guarda o token em um cookie `HttpOnly` e `SameSite=Strict`. Outros clientes o enviam no cabeçalho `Authorization`.

**Proteção da senha.**
- Só o hash bcrypt é gravado.
- São aceitas cinco tentativas a cada 15 minutos por e-mail e endereço de origem. Um login correto zera a contagem.
- A resposta e o tempo são os mesmos para e-mail inexistente e senha errada.

**Consequências.**
- Só o serviço de acesso conhece a chave dos tokens, e os demais não repetem a conferência.
- Os serviços confiam nos cabeçalhos do gateway, então não podem ficar expostos diretamente. No Docker Compose, só o gateway publica porta para a aplicação.
- Se o serviço de acesso parar, as rotas protegidas param junto. Como a conferência não consulta o banco, basta ter mais de uma cópia dele.
- Sair apaga o cookie, mas um token copiado antes continua válido até vencer.
