# 001. Quatro microsserviços em Go, em um único repositório

**Contexto.** O projeto base é um único arquivo em Go. O envio espera o ffmpeg terminar, então receber e processar disputam os mesmos recursos. O documento da Fase 5 pede microsserviços e aceita um ou mais repositórios.

**Decisão.** Manter Go e dividir em acesso, vídeos, processador e notificador. A divisão segue o motivo de mudança e a carga: o processador consome CPU, o serviço de vídeos consome rede e o notificador depende de um servidor externo. Os quatro ficam no mesmo repositório e no mesmo módulo Go.

**Consequências.**
- Uma mudança que envolve vários serviços cabe em um pull request, e a correção exige clonar um só repositório.
- As versões das bibliotecas são comuns a todos.
- O CI testa todos os serviços a cada mudança, mesmo quando só um foi alterado.
- O isolamento entre serviços depende dos diretórios `internal`, verificados pelo compilador.
