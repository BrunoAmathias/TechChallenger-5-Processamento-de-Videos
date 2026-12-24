# 004. Vídeos e `.zip` em armazenamento S3, com SeaweedFS

**Contexto.** O projeto base grava em pastas locais, o que impede ter mais de uma cópia do serviço. O envio e o processamento podem ocorrer em máquinas diferentes.

**Decisão.** Guardar os arquivos em um armazenamento compatível com a API S3. No ambiente local, usar o SeaweedFS, que tem código aberto e roda em um único container.

**Por que não MinIO.** Era a opção mais comum para uso local, mas o projeto de código aberto foi [arquivado em fevereiro de 2026](https://www.docker.com/blog/minio-end-of-life-how-to-stay-patched-and-audit-ready-with-docker-els/) e não recebe mais correções.

**Consequências.**
- O código depende só da API S3, então trocar para o Amazon S3 é uma mudança de configuração.
- O arquivo é gravado antes do registro no banco. Se o serviço cair entre os dois passos, sobra um arquivo sem dono, mas nunca um vídeo confirmado sem arquivo.
- Os arquivos não são públicos. O download passa pelo serviço de vídeos, que confere o dono.
