#!/usr/bin/env bash
# Confere se o ambiente do Docker Compose subiu com as regras definidas na arquitetura.
# Uso: docker compose up -d --build --wait && ./scripts/verificar-ambiente.sh
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1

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

# Cria um usuário com o e-mail informado e mostra o token dele.
criar_usuario() {
    local email="$1" senha="senha-$RANDOM-$RANDOM"
    enviar_json /api/acesso/usuarios "{\"nome\":\"Verificação\",\"email\":\"$email\",\"senha\":\"$senha\"}" >/dev/null
    enviar_json /api/acesso/entrar "{\"email\":\"$email\",\"senha\":\"$senha\"}" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p'
}
email="verificacao-$(date +%s)-$RANDOM@exemplo.com"
token=$(criar_usuario "$email")

conferir "videos recusa chamada sem token" 401 "$(codigo "$gateway/api/videos")"
conferir "videos recusa token adulterado" 401 "$(codigo "$gateway/api/videos" -H "Authorization: Bearer ${token}x")"
conferir "videos recusa identidade forjada" 401 "$(codigo "$gateway/api/videos" -H 'X-Usuario-Id: 1')"
conferir "videos aceita o token do login" 200 "$(codigo "$gateway/api/videos" -H "Authorization: Bearer $token")"

temporaria=$(mktemp -d)
trap 'rm -rf "$temporaria"' EXIT
# O vídeo é gerado pelo ffmpeg do processador, para não exigir o programa na máquina.
gerar_video() {
    local segundos="$1" tamanho="$2"
    docker compose exec -T processador ffmpeg -v error -f lavfi -i "testsrc2=size=$tamanho:rate=30:duration=$segundos" \
        -c:v mpeg4 -q:v 5 -f avi pipe:1 </dev/null
}
if ! gerar_video 3 320x240 >"$temporaria/curto.avi" || ! gerar_video 60 1920x1080 >"$temporaria/longo.avi"; then
    echo "O ffmpeg do processador não gerou os vídeos de teste."
    exit 1
fi
head -c 64 "$temporaria/curto.avi" >"$temporaria/corrompido.avi" # só o cabeçalho

enviar_video() {
    local arquivo="$1"
    # O nome relativo também funciona no Git Bash, no Windows.
    (cd "$temporaria" && codigo "$gateway/api/videos" -H "Authorization: Bearer $token" -F "video=@$arquivo.avi")
}
listar() { curl -s "$gateway/api/videos" -H "Authorization: Bearer $token"; }
contar() {
    local status="$1"
    listar | grep -o "\"status\":\"$status\"" | wc -l | tr -d ' '
}
# Espera até que a quantidade de vídeos no status chegue ao mínimo e mostra o total.
esperar_status() {
    local status="$1" minimo="$2" segundos="$3"
    for _ in $(seq "$((segundos * 2))"); do
        (($(contar "$status") >= minimo)) && break
        sleep 0.5
    done
    contar "$status"
}
avisos() {
    curl -s "http://localhost:8025/api/v1/search?query=to:$email" | sed -n 's/.*"messages_count":\([0-9]*\).*/\1/p'
}
esperar_avisos() {
    local minimo="$1" segundos="$2" total
    for _ in $(seq "$segundos"); do
        total=$(avisos)
        ((${total:-0} >= minimo)) && break
        sleep 1
    done
    avisos
}
pendentes() {
    docker compose exec -T postgres psql -U postgres -d videos -tAc 'select count(*) from eventos_a_publicar' </dev/null | tr -d '\r'
}

conferir "envio de vídeo aceito" 202 "$(enviar_video curto)"
conferir "vídeo processado" 1 "$(esperar_status concluido 1 30)"
zip=$(listar | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
conferir "um segundo de vídeo por imagem" 3 "$(listar | sed -n 's/.*"imagens":\([0-9]*\).*/\1/p')"
conferir "dono baixa o .zip" 200 "$(codigo "$gateway/api/videos/$zip/zip" -H "Authorization: Bearer $token")"
conferir "outro usuário não baixa o .zip" 404 "$(codigo "$gateway/api/videos/$zip/zip" -H "Authorization: Bearer $(criar_usuario "outro-$email")")"
conferir "download exige token" 401 "$(codigo "$gateway/api/videos/$zip/zip")"

conferir "arquivo corrompido é aceito na triagem" 202 "$(enviar_video corrompido)"
conferir "arquivo corrompido termina como erro" 1 "$(esperar_status erro 1 30)"
conferir "aviso de erro chega por e-mail" 1 "$(esperar_avisos 1 30)"

docker compose stop email >/dev/null 2>&1
enviar_video corrompido >/dev/null
esperar_status erro 2 30 >/dev/null
sleep 3 # tempo para uma primeira tentativa de envio falhar
docker compose start email >/dev/null 2>&1
# A caixa de teste guarda os e-mails só enquanto está no ar, então o primeiro já não conta.
conferir "aviso espera o servidor de e-mail voltar" 1 "$(esperar_avisos 1 60)"

docker compose stop rabbitmq redis >/dev/null 2>&1
conferir "envio aceito com fila e cache fora do ar" 202 "$(enviar_video curto)"
conferir "pedido guardado enquanto a fila não volta" 1 "$(pendentes)"
docker compose start rabbitmq redis >/dev/null 2>&1
conferir "pedido processado quando a fila volta" 2 "$(esperar_status concluido 2 90)"

for _ in 1 2 3 4; do enviar_video longo >/dev/null; done
juntos=$(esperar_status processando 2 30)
conferir "vários vídeos processados ao mesmo tempo" sim "$( ((juntos >= 2)) && echo sim || echo "$juntos")"
docker compose kill --signal KILL processador >/dev/null 2>&1
conferir "processadores derrubados no meio do trabalho" sim "$( (($(contar processando) >= 2)) && echo sim || echo não)"
docker compose start processador >/dev/null 2>&1
conferir "nenhum vídeo perdido depois da queda" 6 "$(esperar_status concluido 6 150)"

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

if ((falhas > 0)); then
    echo "$falhas verificação(ões) falharam."
    exit 1
fi
echo "Ambiente conferido."
