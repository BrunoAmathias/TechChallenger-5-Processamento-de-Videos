#!/bin/sh
# Importa exchanges, filas e ligações. A importação é idempotente.
#
# Não usamos load_definitions porque, com ele, o RabbitMQ deixa de criar o usuário
# definido nas variáveis de ambiente.
set -eu

credencial=$(printf '%s:%s' "$RABBITMQ_USUARIO" "$RABBITMQ_SENHA" | base64 | tr -d '\n')
wget -q -O /dev/null \
    --header "Authorization: Basic $credencial" \
    --header 'Content-Type: application/json' \
    --post-file "${DEFINICOES:-/definitions.json}" \
    "$RABBITMQ_API/api/definitions"
echo "Exchanges e filas criadas."
