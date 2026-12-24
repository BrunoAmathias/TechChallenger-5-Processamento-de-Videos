#!/usr/bin/env bash
# Roda os testes e exige a cobertura mínima em cada serviço e no código comum.
# Ficam fora da conta os pacotes cmd, que só montam o serviço e são exercitados
# pelo teste do ambiente completo.
set -euo pipefail
cd "$(dirname "$0")/.."

if ! command -v ffmpeg >/dev/null; then
    echo "Instale o ffmpeg para rodar os testes do processador." >&2
    exit 1
fi

minimo=80
perfil=$(mktemp)
compose() {
    docker compose --env-file .env.example --project-directory . -f deploy/compose/teste.yaml "$@"
}

limpar() {
    rm -f "$perfil"
    compose down -v --timeout 1 >/dev/null 2>&1
}
trap limpar EXIT

# Os testes de integração usam serviços reais e descartáveis.
echo "Iniciando os serviços de teste..."
compose --progress quiet up -d --wait postgres redis rabbitmq armazenamento email
compose --progress quiet run --rm --no-deps filas
valor() {
    local nome="$1"
    sed -n "s/^$nome=//p" .env.example
}
export TESTE_POSTGRES_URL="postgres://postgres:$(valor POSTGRES_SENHA)@$(compose port postgres 5432)/postgres?sslmode=disable"
export TESTE_REDIS_ENDERECO="$(compose port redis 6379)"
export TESTE_RABBITMQ_URL="amqp://$(valor RABBITMQ_USUARIO):$(valor RABBITMQ_SENHA)@$(compose port rabbitmq 5672)/"
export TESTE_ARMAZENAMENTO_ENDERECO="$(compose port armazenamento 8333)"
export TESTE_ARMAZENAMENTO_CHAVE="$(valor ARMAZENAMENTO_CHAVE)"
export TESTE_ARMAZENAMENTO_SEGREDO="$(valor ARMAZENAMENTO_SEGREDO)"
export TESTE_SMTP_SERVIDOR="$(compose port email 1025)"
export TESTE_EMAIL_API="http://$(compose port email 8025)"

go test -race -coverpkg=./... -coverprofile="$perfil" ./...

echo
awk -v minimo="$minimo" '
    NR == 1 || $1 ~ /\/cmd\// { next }
    {
        split($1, partes, ":")
        area = partes[1]
        if (match(area, /servicos\/[^\/]+/)) area = substr(area, RSTART, RLENGTH)
        else if (match(area, /internal\/plataforma/)) area = substr(area, RSTART, RLENGTH)
        # Com -coverpkg, o mesmo trecho aparece uma vez por pacote de teste.
        instrucoes[$1] = $2; area_do[$1] = area
        if ($3 > 0) executado[$1] = 1
    }
    END {
        for (t in instrucoes) {
            total[area_do[t]] += instrucoes[t]
            if (t in executado) coberto[area_do[t]] += instrucoes[t]
        }
        for (a in total) {
            pct = 100 * coberto[a] / total[a]
            printf "%-24s %5.1f%%%s\n", a, pct, (pct < minimo ? "  abaixo de " minimo "%" : "")
            if (pct < minimo) falhou = 1
        }
        exit falhou
    }' "$perfil"
