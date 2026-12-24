#!/usr/bin/env bash
# Confere se o ambiente do Docker Compose subiu com as regras definidas na arquitetura.
# Uso: docker compose up -d --build --wait && ./scripts/verificar-ambiente.sh
set -uo pipefail
cd "$(dirname "$0")/.."

gateway="http://localhost:${PORTA_GATEWAY:-8080}"
falhas=0

conferir() { # descrição, valor esperado, valor obtido
    if [[ "$2" == "$3" ]]; then
        echo "ok     $1"
    else
        echo "FALHA  $1 (esperado: $2, obtido: $3)"
        falhas=$((falhas + 1))
    fi
}

codigo() { curl -s -o /dev/null -w '%{http_code}' "$1"; }

conferir "acesso responde pelo gateway" 200 "$(codigo "$gateway/api/acesso/saude/pronto")"
conferir "videos responde pelo gateway" 200 "$(codigo "$gateway/api/videos/saude/pronto")"
conferir "processador não tem rota pública" 404 "$(codigo "$gateway/api/processador/saude/pronto")"
conferir "notificador não tem rota pública" 404 "$(codigo "$gateway/api/notificador/saude/pronto")"

for servico in acesso videos processador notificador; do
    conferir "$servico não roda como root" 10001 "$(docker compose exec -T "$servico" id -u)"
done

consultar() { # usuário, senha, banco
    docker compose exec -T -e PGPASSWORD="$2" postgres \
        psql -h 127.0.0.1 -U "$1" -d "$3" -tAc 'select 1' 2>&1 | grep -oE '^1$|permission denied' | head -1
}
senha_acesso="${ACESSO_BANCO_SENHA:-acesso-local}"
conferir "acesso entra no próprio banco" 1 "$(consultar acesso "$senha_acesso" acesso)"
conferir "acesso não entra no banco de videos" "permission denied" "$(consultar acesso "$senha_acesso" videos)"

filas=$(docker compose exec -T rabbitmq rabbitmqctl -q list_queues --no-table-headers name type | sort | tr '\t' ':' | tr '\n' ' ')
conferir "filas duráveis criadas" \
    "notificador.falhas:quorum processador.falhas:quorum processador.pedidos:quorum videos.resultados:quorum " "$filas"

conferir "armazenamento recusa acesso anônimo" 403 "$(docker compose exec -T armazenamento \
    sh -c 'wget -S -O /dev/null http://127.0.0.1:8333/videos 2>&1' | grep -oE 'HTTP/1.1 [0-9]+' | tail -1 | cut -d' ' -f2)"

conferir "ffmpeg disponível no processador" sim \
    "$(docker compose exec -T processador ffmpeg -version >/dev/null 2>&1 && echo sim || echo não)"

if ((falhas > 0)); then
    echo "$falhas verificação(ões) falharam."
    exit 1
fi
echo "Ambiente conferido."
