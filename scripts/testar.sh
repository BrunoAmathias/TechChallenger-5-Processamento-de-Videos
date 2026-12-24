#!/usr/bin/env bash
# Roda os testes e exige a cobertura mínima em cada serviço e no código comum.
# Ficam fora da conta os pacotes cmd, que só montam o serviço e são exercitados
# pelo teste do ambiente completo.
set -euo pipefail
cd "$(dirname "$0")/.."

minimo=80
perfil=$(mktemp)
postgres=""
limpar() {
    rm -f "$perfil"
    if [[ -n "$postgres" ]]; then docker rm -fv "$postgres" >/dev/null; fi
}
trap limpar EXIT

# Os testes de integração usam um PostgreSQL descartável, na versão do ambiente.
if [[ -z "${TESTE_POSTGRES_URL:-}" ]]; then
    imagem=$(sed -n 's/^ *image: \(postgres:.*\)$/\1/p' deploy/compose/ambiente.yaml)
    postgres=$(docker run -d -e POSTGRES_PASSWORD=teste -p 127.0.0.1::5432 "$imagem")
    porta=$(docker port "$postgres" 5432/tcp | cut -d: -f2)
    until docker exec "$postgres" pg_isready -q -h 127.0.0.1 -U postgres; do sleep 0.5; done
    export TESTE_POSTGRES_URL="postgres://postgres:teste@127.0.0.1:$porta/postgres?sslmode=disable"
fi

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
