#!/usr/bin/env bash
# Usa o ambiente do Kubernetes como um usuário faria: cria a conta, envia vídeos, baixa as
# imagens e recebe o aviso de erro. Confere também se o monitoramento registrou tudo.
# Uso: ./scripts/teste-de-ponta-a-ponta.sh
set -uo pipefail

gateway="${ENDERECO:-http://localhost:8080}"
falhas=0
k() { kubectl -n fiapx "$@"; }

conferir() {
    local descricao="$1" esperado="$2" obtido="$3"
    if [[ "$esperado" == "$obtido" ]]; then
        echo "ok     $descricao"
    else
        echo "FALHA  $descricao (esperado: $esperado, obtido: $obtido)"
        falhas=$((falhas + 1))
    fi
}

temporaria=$(mktemp -d)
trap 'cd / && rm -rf "$temporaria"' EXIT
cd "$temporaria" || exit 1 # nomes relativos também funcionam no Git Bash, no Windows

codigo() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
json() {
    local caminho="$1" corpo="$2"
    curl -s -H 'Content-Type: application/json' -d "$corpo" "$gateway$caminho"
}

conferir "página inicial abre" 200 "$(codigo "$gateway/")"
conferir "vídeos exigem login" 401 "$(codigo "$gateway/api/videos")"

email="ponta-$(date +%s)@exemplo.com"
senha="senha-$RANDOM-$RANDOM"
json /api/acesso/usuarios "{\"nome\":\"Ponta a ponta\",\"email\":\"$email\",\"senha\":\"$senha\"}" >/dev/null
token=$(json /api/acesso/entrar "{\"email\":\"$email\",\"senha\":\"$senha\"}" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
autorizacao="Authorization: Bearer $token"
if [[ -z "$token" ]]; then
    echo "FALHA  não foi possível entrar em $gateway, e o resto do teste depende do login."
    exit 1
fi
conferir "login libera a lista de vídeos" 200 "$(codigo "$gateway/api/videos" -H "$autorizacao")"

k exec deploy/processador -- ffmpeg -v error -f lavfi -i testsrc2=size=320x240:rate=30:duration=3 \
    -c:v mpeg4 -f avi pipe:1 </dev/null >bom.avi
head -c 64 bom.avi >corrompido.avi # só o cabeçalho

listar() { curl -s "$gateway/api/videos" -H "$autorizacao"; }
esperar_status() {
    local status="$1" total
    for _ in $(seq 60); do
        total=$(listar | grep -o "\"status\":\"$status\"" | wc -l | tr -d ' ')
        ((total > 0)) && break
        sleep 1
    done
    echo "$total"
}

conferir "envio aceito" 202 "$(codigo "$gateway/api/videos" -H "$autorizacao" -F "video=@bom.avi")"
conferir "vídeo processado" 1 "$(esperar_status concluido)"
id=$(listar | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
curl -s -o imagens.zip "$gateway/api/videos/$id/zip" -H "$autorizacao"
conferir "o .zip tem uma imagem por segundo" 3 "$(grep -ao 'frame_[0-9]*\.png' imagens.zip | sort -u | wc -l | tr -d ' ')"

conferir "arquivo corrompido passa pela triagem" 202 "$(codigo "$gateway/api/videos" -H "$autorizacao" -F "video=@corrompido.avi")"
conferir "arquivo corrompido termina com erro" 1 "$(esperar_status erro)"
avisos() {
    k exec deploy/email -- wget -qO- "http://127.0.0.1:8025/api/v1/search?query=to:$email" |
        sed -n 's/.*"messages_count":\([0-9]*\).*/\1/p'
}
for _ in $(seq 30); do
    [[ "$(avisos)" == 1 ]] && break
    sleep 1
done
conferir "aviso de erro chega por e-mail" 1 "$(avisos)"

servicos_no_log=$(k logs -l app.kubernetes.io/part-of=fiapx --tail=-1 --max-log-requests=40 2>/dev/null |
    grep "$id" | grep -o '"servico":"[a-z]*"' | sort -u | wc -l | tr -d ' ')
conferir "o mesmo identificador aparece nos logs dos dois serviços" 2 "$servicos_no_log"

sleep 6 # uma coleta do Prometheus
medidos=$(k exec prometheus-0 -- wget -qO- \
    'http://127.0.0.1:9090/api/v1/query?query=count(sum(fiapx_videos_total{status=~"concluido|erro"})by(status)>0)' |
    sed -n 's/.*,"\([0-9]*\)"\].*/\1/p')
conferir "o Prometheus conta os concluídos e os com erro" 2 "$medidos"
conferir "o Grafana responde" 1 "$(k exec deploy/grafana -- wget -qO- http://127.0.0.1:3000/api/health | grep -c '"database": *"ok"')"

if ((falhas > 0)); then
    echo "$falhas conferência(s) falharam."
    exit 1
fi
echo "Tudo certo de ponta a ponta."
