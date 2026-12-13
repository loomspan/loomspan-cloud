#!/usr/bin/env bash
# Run on the Ubuntu K3s host, either native or in WSL2.
set -euo pipefail
if (( EUID != 0 )); then
    echo 'Run sudo bash platform/scripts/local-certificates.sh from the checkout root.' >&2
    exit 1
fi
for tool in k3s openssl update-ca-certificates; do
    command -v "$tool" >/dev/null || { echo "Missing required command: $tool" >&2; exit 1; }
done
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
cluster() { k3s kubectl "$@"; }
server=$(cluster config view --minify -o jsonpath='{.clusters[0].cluster.server}')
if [[ $server != https://127.0.0.1:6443 ]]; then
    echo "Expected the local K3s API at https://127.0.0.1:6443" >&2
    exit 1
fi
node=$(cluster get nodes -o name)
[[ $node == "node/$(hostname | tr '[:upper:]' '[:lower:]')" || $node == node/loomspan-wsl ]] || {
    echo "Expected one local K3s node named after this host or loomspan-wsl. Found: $node" >&2
    exit 1
}

controller=$(cluster get deployment cert-manager -n cert-manager --ignore-not-found -o name)
if [[ -z $controller ]]; then
    cluster apply -f https://github.com/cert-manager/cert-manager/releases/download/v1.21.3/cert-manager.yaml
fi
for deployment in cert-manager cert-manager-cainjector cert-manager-webhook; do
    cluster rollout status -n cert-manager deployment/"$deployment" --timeout=180s
done

# Keep the CA key inside the cluster. Only the ingress leaf is trusted on the host.
for attempt in {1..30}; do
    if cluster apply -f - <<'EOF'
apiVersion: cert-manager.io/v1
kind: Issuer
metadata: {name: loomspan-bootstrap, namespace: cert-manager}
spec: {selfSigned: {}}
EOF
    then break; fi
    if [[ $attempt == 30 ]]; then exit 1; fi
    sleep 2
done
cluster apply -f - <<'EOF'
apiVersion: cert-manager.io/v1
kind: Certificate
metadata: {name: loomspan-local-ca, namespace: cert-manager}
spec:
  isCA: true
  commonName: Loomspan local internal CA
  secretName: loomspan-local-ca
  duration: 43800h
  privateKey: {rotationPolicy: Never}
  issuerRef: {kind: Issuer, name: loomspan-bootstrap}
EOF
cluster -n cert-manager wait --for=condition=Ready certificate/loomspan-local-ca --timeout=120s
cluster apply -f - <<'EOF'
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata: {name: loomspan-local}
spec:
  ca: {secretName: loomspan-local-ca}
EOF
cluster wait --for=condition=Ready clusterissuer/loomspan-local --timeout=120s

umask 077
directory=/etc/loomspan-dev-https
mkdir -p "$directory"
cd "$directory"
if [[ ! -e tls.crt && ! -e tls.key ]]; then
    openssl req -new -x509 -newkey rsa:2048 -nodes -sha256 -days 180 \
        -keyout tls.key -out tls.crt -config /dev/stdin <<'EOF'
[req]
distinguished_name=dn
x509_extensions=server
prompt=no
[dn]
CN=cloud.loomspan.localhost
[server]
subjectAltName=DNS:cloud.loomspan.localhost
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth
EOF
fi
openssl x509 -in tls.crt -checkend 0 -noout
openssl verify -partial_chain -trusted tls.crt -purpose sslserver -verify_hostname cloud.loomspan.localhost tls.crt
cmp <(openssl x509 -in tls.crt -pubkey -noout) <(openssl pkey -in tls.key -pubout)
trusted=/usr/local/share/ca-certificates/loomspan-dev-https.crt
if ! cmp -s tls.crt "$trusted"; then
    install -m 0644 tls.crt "$trusted"
    update-ca-certificates
fi
openssl x509 -in tls.crt -noout -fingerprint -sha256 -enddate
echo "Use --cluster-issuer loomspan-local and --hostname cloud.loomspan.localhost."
