#!/usr/bin/env bash
# Instala ou atualiza o ambiente no Kubernetes local.
# Uso: ./scripts/kubernetes.sh          instala, ou atualiza depois de uma mudança
#      ./scripts/kubernetes.sh senhas   mostra a senha do Grafana
#      ./scripts/kubernetes.sh remover  apaga tudo, inclusive os vídeos
set -euo pipefail
cd "$(dirname "$0")/.."
export MSYS_NO_PATHCONV=1 # impede o Git Bash, no Windows, de alterar os argumentos com barras

servicos=(web acesso videos processador notificador)
metrics_server=https://github.com/kubernetes-sigs/metrics-server/releases/download/v0.9.0/components.yaml
k() { kubectl -n fiapx "$@"; }

mostrar_senha() {
    echo "Grafana: http://localhost:3000, usuário admin, senha $(k get secret fiapx -o go-template='{{index .data "grafana-senha" | base64decode}}')"
}

case "${1:-instalar}" in
instalar) ;;
senhas)
    mostrar_senha
    exit
    ;;
remover)
    kubectl delete namespace fiapx
    exit
    ;;
*)
    sed -n '2,5p' "$0"
    exit 1
    ;;
esac

# Evita instalar por engano em um cluster que não seja o local.
contexto=$(kubectl config current-context)
if [[ ! "$contexto" =~ ^(docker-desktop|minikube|kind-.+|k3d-.+)$ && "$contexto" != "${CONTEXTO:-}" ]]; then
    echo "O kubectl aponta para \"$contexto\", que não parece um cluster local." >&2
    echo "Se for o certo, rode de novo com CONTEXTO=$contexto." >&2
    exit 1
fi

echo "Criando as imagens..."
compilacoes=()
for servico in "${servicos[@]}"; do
    alvo=servico
    [[ "$servico" == processador ]] && alvo=processador
    docker build -q --target "$alvo" --build-arg "SERVICO=$servico" -t "fiapx-$servico:local" . >/dev/null &
    compilacoes+=($!)
done
for compilacao in "${compilacoes[@]}"; do wait "$compilacao"; done
# Os nós do kind não enxergam as imagens da máquina.
if [[ "$contexto" == kind-* ]]; then
    for servico in "${servicos[@]}"; do
        kind load docker-image --name "${contexto#kind-}" "fiapx-$servico:local"
    done
fi

# O escalonamento automático depende das medidas do metrics-server. O Docker Desktop não
# o traz instalado, e o certificado dos nós locais não é assinado por uma autoridade.
if ! kubectl get apiservice v1beta1.metrics.k8s.io >/dev/null 2>&1; then
    echo "Instalando o metrics-server..."
    kubectl apply -f "$metrics_server" >/dev/null
    kubectl -n kube-system patch deployment metrics-server --type json \
        -p '[{"op":"add","path":"/spec/template/spec/containers/0/args/-","value":"--kubelet-insecure-tls"}]' >/dev/null
fi

kubectl apply -f deploy/kubernetes/namespace.yaml >/dev/null
if ! k get secret fiapx >/dev/null 2>&1; then
    echo "Criando as senhas..."
    segredo='{"apiVersion":"v1","kind":"Secret","metadata":{"name":"fiapx"},"stringData":{'
    separador=""
    for chave in token-chave postgres-senha acesso-banco-senha videos-banco-senha notificador-banco-senha \
        rabbitmq-senha armazenamento-chave armazenamento-segredo grafana-senha; do
        segredo+="$separador\"$chave\":\"$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')\""
        separador=,
    done
    # Pela entrada padrão, para que as senhas não apareçam na lista de processos.
    echo "$segredo}}" | k create -f - >/dev/null
fi

echo "Instalando..."
instalado=$(k get deployment web --ignore-not-found -o name)
k delete job filas --ignore-not-found >/dev/null # um Job não pode ser alterado
kubectl apply -k deploy/kubernetes >/dev/null
# As imagens locais mantêm o nome, então o Kubernetes não percebe que elas mudaram.
[[ -n "$instalado" ]] && k rollout restart deployment "${servicos[@]}" >/dev/null
for recurso in $(k get deployment,statefulset -o name); do
    k rollout status "$recurso" --timeout=300s >/dev/null
done
k wait --for=condition=complete job/filas --timeout=120s >/dev/null

echo
echo "Aplicação: http://localhost:8080"
mostrar_senha
