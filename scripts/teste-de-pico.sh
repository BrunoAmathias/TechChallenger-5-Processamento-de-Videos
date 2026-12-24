#!/usr/bin/env bash
# Envia muitos vídeos de uma vez ao ambiente do Kubernetes, derruba um processador no meio
# do trabalho e confere se todos os vídeos aceitos chegaram ao fim.
# Uso: ./scripts/teste-de-pico.sh [vídeos] [envios ao mesmo tempo]
set -euo pipefail

videos="${1:-100}"
juntos="${2:-20}"
limite_segundos=900
gateway="${ENDERECO:-http://localhost:8080}"
k() { kubectl -n fiapx "$@"; }

if ((videos > 500)); then
    echo "Use até 500 vídeos, que é o máximo mostrado na lista de um usuário." >&2
    exit 1
fi

temporaria=$(mktemp -d)
trap 'cd / && rm -rf "$temporaria"' EXIT
cd "$temporaria" # nomes relativos também funcionam no Git Bash, no Windows

email="pico-$(date +%s)@exemplo.com"
senha="senha-$RANDOM-$RANDOM"
json() {
    local caminho="$1" corpo="$2"
    curl -sf -H 'Content-Type: application/json' -d "$corpo" "$gateway$caminho"
}
json /api/acesso/usuarios "{\"nome\":\"Teste de pico\",\"email\":\"$email\",\"senha\":\"$senha\"}" >/dev/null
token=$(json /api/acesso/entrar "{\"email\":\"$email\",\"senha\":\"$senha\"}" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')

# O vídeo é gerado pelo ffmpeg do processador, para não exigir o programa na máquina.
k exec deploy/processador -- ffmpeg -v error -f lavfi -i testsrc2=size=1920x1080:rate=10:duration=60 \
    -c:v mpeg4 -q:v 8 -f avi pipe:1 </dev/null >"video.avi"

# Cada resposta vai para um arquivo, com o código HTTP no nome.
enviar() {
    local n="$1" codigo
    codigo=$(curl -s -o "resposta-$n" -w '%{http_code}' "$gateway/api/videos" \
        -H "Authorization: Bearer $token" -F "video=@video.avi;filename=pico-$n.avi") || true
    mv "resposta-$n" "$codigo-$n" 2>/dev/null || true
}
export -f enviar
export gateway token

listar() { curl -sf "$gateway/api/videos?limite=500" -H "Authorization: Bearer $token" || true; }
ids() { { grep -o '"id":"[^"]*"' || true; } | sort; }
contar() {
    local status="$1"
    { grep -o "\"status\":\"$status\"" lista || true; } | wc -l | tr -d ' '
}
copias() {
    local servico="$1"
    k get deployment "$servico" -o jsonpath='{.status.readyReplicas}'
}

echo "Enviando $videos vídeos, $juntos por vez..."
inicio=$SECONDS
# shellcheck disable=SC2016 # quem expande o $1 é o bash de cada envio
seq "$videos" | xargs -P "$juntos" -I{} bash -c 'enviar "$1"' _ {} &
envio=$!

printf '\n%8s %9s %12s %11s %5s   %s\n' segundos "na fila" processando concluídos erro "cópias: processador, vídeos, acesso"
derrubado=""
maximo=0
while :; do
    listar >lista
    concluidos=$(contar concluido)
    com_erro=$(contar erro)
    processadores=$(copias processador)
    ((${processadores:-0} > maximo)) && maximo=$processadores
    printf '%8d %9d %12d %11d %5d   %s, %s, %s\n' "$((SECONDS - inicio))" "$(contar na_fila)" "$(contar processando)" \
        "$concluidos" "$com_erro" "${processadores:-0}" "$(copias videos)" "$(copias acesso)"

    if [[ -z "$derrubado" ]] && ((concluidos >= videos / 4)); then
        derrubado=$(k get pods -l app=processador --field-selector status.phase=Running -o name | head -1)
        k delete "$derrubado" --grace-period=0 --force >/dev/null 2>&1
        echo "         -> $derrubado derrubado de propósito"
    fi
    if ! kill -0 "$envio" 2>/dev/null; then
        aceitos=$(find . -name '202-*' | wc -l | tr -d ' ')
        ((concluidos + com_erro >= aceitos)) && break
    fi
    if ((SECONDS - inicio > limite_segundos)); then
        echo "Os vídeos não terminaram em $limite_segundos segundos."
        break
    fi
    sleep 5
done

# Compara os identificadores, e não só as quantidades.
find . -name '202-*' -exec cat {} + | ids >aceitos
tr '{' '\n' <lista | sed -nE '/"status":"(concluido|erro)"/p' | ids >finalizados
perdidos=$(comm -23 aceitos finalizados | wc -l | tr -d ' ')

echo
echo "Enviados:              $videos"
echo "Aceitos:               $aceitos"
echo "Concluídos:            $concluidos"
echo "Com erro:              $com_erro"
echo "Aceitos e perdidos:    $perdidos"
echo "Máximo de cópias do processador: $maximo"
echo "Tempo total:           $((SECONDS - inicio)) segundos"
if ((aceitos != videos || concluidos != videos || perdidos > 0)); then
    echo "O teste de pico falhou."
    exit 1
fi
echo "Nenhum vídeo perdido."
