#!/usr/bin/env bash
# Confere se o ambiente do Docker Compose subiu com as regras definidas na arquitetura.
# Uso: docker compose up -d --build --wait && ./scripts/verificar-ambiente.sh
set -uo pipefail
cd "$(dirname "$0")/.."

gateway="http://localhost:${PORTA_GATEWAY:-8080}"
falhas=0

conferir() {
    local descricao="$1" esperado="$2" obtido="$3"
    if [[ "$esperado" == "$obtido" ]]; then
        echo "ok     $descricao"
    else
        echo "FALHA  $descricao (esperado: $esperado, obtido: $obtido)"
        falhas=$((falhas + 1))
    fi
}

codigo() {
    local url="$1"
    shift
    curl -s -o /dev/null -w '%{http_code}' "$@" "$url"
}

enviar_json() {
    local caminho="$1" corpo="$2"
    curl -s -H 'Content-Type: application/json' -d "$corpo" "$gateway$caminho"
}

conferir "acesso responde pelo gateway" 200 "$(codigo "$gateway/api/acesso/saude/pronto")"
conferir "página inicial responde" 200 "$(codigo "$gateway/")"
conferir "processador não tem rota pública" 404 "$(codigo "$gateway/api/processador/saude/pronto")"
conferir "notificador não tem rota pública" 404 "$(codigo "$gateway/api/notificador/saude/pronto")"

email="verificacao-$(date +%s)-$RANDOM@exemplo.com"
senha="senha-$RANDOM-$RANDOM"
enviar_json /api/acesso/usuarios "{\"nome\":\"Verificação\",\"email\":\"$email\",\"senha\":\"$senha\"}" >/dev/null
token=$(enviar_json /api/acesso/entrar "{\"email\":\"$email\",\"senha\":\"$senha\"}" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')

conferir "videos recusa chamada sem token" 401 "$(codigo "$gateway/api/videos")"
conferir "videos recusa token adulterado" 401 "$(codigo "$gateway/api/videos" -H "Authorization: Bearer ${token}x")"
conferir "videos recusa identidade forjada" 401 "$(codigo "$gateway/api/videos" -H 'X-Usuario-Id: 1')"
conferir "videos aceita o token do login" 200 "$(codigo "$gateway/api/videos" -H "Authorization: Bearer $token")"
# Um arquivo pequeno com a assinatura de um MP4 basta para o envio.
video=$(mktemp --suffix .mp4)
trap 'rm -f "$video"' EXIT
printf '\0\0\0\040ftypisom verificação' >"$video"
enviar_video() { codigo "$gateway/api/videos" -H "Authorization: Bearer $token" -F "video=@$video"; }
pendentes() {
    docker compose exec -T postgres psql -U postgres -d videos -tAc 'select count(*) from eventos_a_publicar' | tr -d '\r'
}
esperar_publicacao() {
    for _ in $(seq 30); do
        [[ "$(pendentes)" == 0 ]] && break
        sleep 1
    done
    pendentes
}

conferir "envio de vídeo aceito" 202 "$(enviar_video)"
conferir "vídeo aparece na lista do usuário" 1 \
    "$(curl -s "$gateway/api/videos" -H "Authorization: Bearer $token" | grep -o '"status":"na_fila"' | wc -l | tr -d ' ')"
conferir "pedido publicado na fila" 0 "$(esperar_publicacao)"
docker compose stop rabbitmq redis >/dev/null 2>&1
conferir "envio aceito com fila e cache fora do ar" 202 "$(enviar_video)"
conferir "pedido guardado enquanto a fila não volta" 1 "$(pendentes)"
docker compose start rabbitmq redis >/dev/null 2>&1
conferir "pedido publicado quando a fila volta" 0 "$(esperar_publicacao)"

conferir "rota interna do acesso não é pública" 404 "$(codigo "$gateway/api/acesso/interno/verificar" -H "Authorization: Bearer $token")"

for servico in web acesso videos processador notificador; do
    conferir "$servico não roda como root" 10001 "$(docker compose exec -T "$servico" id -u)"
done

# Entra com o usuário do serviço de acesso no banco informado.
consultar_como_acesso() {
    local banco="$1"
    # A senha é lida dentro do container, a partir da mesma variável que criou o usuário.
    # shellcheck disable=SC2016
    docker compose exec -T postgres sh -c \
        'PGPASSWORD="$ACESSO_BANCO_SENHA" psql -h 127.0.0.1 -U acesso -d "$1" -tAc "select 1"' sh "$banco" 2>&1 | grep -oE '^1$|permission denied' | head -1
}
conferir "acesso entra no próprio banco" 1 "$(consultar_como_acesso acesso)"
conferir "acesso não entra no banco de videos" "permission denied" "$(consultar_como_acesso videos)"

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
