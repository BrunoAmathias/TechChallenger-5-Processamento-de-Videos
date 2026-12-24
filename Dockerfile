# syntax=docker/dockerfile:1

# Um único Dockerfile para os quatro serviços:
#   docker build --build-arg SERVICO=acesso .
#   docker build --build-arg SERVICO=processador --target processador .

FROM golang:1.27-alpine AS compilacao
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal
COPY servicos ./servicos
ARG SERVICO
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /servico "./servicos/${SERVICO}/cmd"

FROM alpine:3.25 AS base
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 app
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=6 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/saude/pronto || exit 1

FROM base AS processador
RUN apk add --no-cache ffmpeg && mkdir -m 700 /trabalho && chown app /trabalho
ENV PASTA_DE_TRABALHO=/trabalho
COPY --from=compilacao /servico /servico
USER app
ENTRYPOINT ["/servico"]

FROM base AS servico
COPY --from=compilacao /servico /servico
USER app
ENTRYPOINT ["/servico"]
