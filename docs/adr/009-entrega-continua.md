# 009. Deploy em um cluster criado a cada mudança

**Contexto.** O documento da Fase 5 pede CI/CD. Não há um servidor permanente nem orçamento de nuvem.

**Decisão.** O GitHub Actions cria um cluster Kubernetes com o [kind](https://kind.sigs.k8s.io), instala o sistema com `scripts/kubernetes.sh` e testa como um usuário. Na `main`, só as imagens que passaram são publicadas no GitHub Container Registry, com o identificador do commit e como `latest`.

**Por que assim.** O deploy é exercitado de verdade, com o mesmo script e os mesmos manifestos do ambiente local, sem custo e sem guardar credenciais. Um cluster novo a cada vez também prova que a instalação funciona do zero.

**Consequências.**
- O endereço do deploy automático não fica no ar: o cluster é descartado no fim do teste.
- Um cluster permanente entraria como mais um passo depois da publicação: apontar os manifestos para as imagens publicadas com `kustomize edit set image` e aplicá-los.
- O teste roda também nos pull requests, mas sem publicar nada.
