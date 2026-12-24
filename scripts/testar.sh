#!/usr/bin/env bash
# Roda os testes e exige a cobertura mínima em cada serviço e no código comum.
# Ficam fora da conta os pacotes cmd, que só montam o serviço e são exercitados
# pelo teste do ambiente completo.
set -euo pipefail
cd "$(dirname "$0")/.."

minimo=80
perfil=$(mktemp)
trap 'rm -f "$perfil"' EXIT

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
