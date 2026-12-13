#!/usr/bin/env bash
# Package already verified source builds on a dedicated single-node K3s host.
set -euo pipefail
umask 077
export PATH=/opt/loomspan-buildkit/bin:/usr/local/bin:/usr/bin:/bin
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
cd "$(dirname "$0")/../.."
[[ $EUID == 0 ]] || { echo 'Run with sudo after the unprivileged builds.' >&2; exit 1; }
for cmd in k3s buildkitd buildctl buildkit-runc python3; do
    command -v "$cmd" >/dev/null || { echo "Missing $cmd" >&2; exit 1; }
done
server=$(k3s kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}')
node=$(k3s kubectl get nodes -o name)
if [[ $server != https://127.0.0.1:6443 || ($node != "node/$(hostname | tr '[:upper:]' '[:lower:]')" && $node != node/loomspan-wsl) ]]; then
    echo "Expected one local K3s node, found $node at $server" >&2
    exit 1
fi
arch=$(k3s kubectl get "$node" -o jsonpath='{.status.nodeInfo.architecture}')
[[ $arch == amd64 || $arch == arm64 ]] || { echo "Unsupported architecture: $arch" >&2; exit 1; }
binary=platform/build/linux/$arch/loomspan-cloud
jar=execution-engine/target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar
test -x "$binary" || { echo "Build $binary first" >&2; exit 1; }
commit=$(python3 - "$jar" <<'PY'
import hashlib, json, sys
from pathlib import Path
proof = json.loads(Path("execution-engine/target/pinned-framework.json").read_text())
commit = json.loads(Path("platform/framework-inputs.lock").read_text())["commit"]
if (proof["frameworkCommit"] != commit or
        proof["wrapperSha256"] != hashlib.sha256(Path(sys.argv[1]).read_bytes()).hexdigest()):
    sys.exit("Rebuild the engine against the current Framework pin")
print(commit)
PY
)

work=$(mktemp -d)
cleanup() {
    if [[ -n ${daemon:-} ]]; then
        kill "$daemon" 2>/dev/null || true
        wait "$daemon" || true
    fi
    rm -rf -- "$work"
}
trap cleanup EXIT
export BUILDKIT_HOST="unix://$work/buildkit.sock"
export DOCKER_CONFIG="$work/docker"
mkdir "$DOCKER_CONFIG"
buildkitd --addr "$BUILDKIT_HOST" --root /var/lib/loomspan-buildkit \
    --containerd-worker=false --oci-worker-binary "$(command -v buildkit-runc)" \
    >"$work/daemon.log" 2>&1 &
daemon=$!
for attempt in {1..60}; do
    if buildctl debug workers >/dev/null 2>&1; then break; fi
    kill -0 "$daemon" 2>/dev/null || { cat "$work/daemon.log" >&2; exit 1; }
    sleep 0.5
done
buildctl debug workers >&2

package_image() {
    local repo=loomspan.local/$1 context=$2 dockerfile=$3 digest ref
    shift 3
    buildctl build --frontend dockerfile.v0 --local "context=$context" --local "dockerfile=$dockerfile" \
        --opt "platform=linux/$arch" "$@" --metadata-file "$work/meta.json" \
        --output "type=oci,name=$repo:dev,dest=$work/image.tar" >&2
    digest=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["containerimage.digest"])' "$work/meta.json")
    [[ $digest =~ ^sha256:[0-9a-f]{64}$ ]] || return 1
    ref=$repo@$digest
    k3s ctr -n k8s.io images import --local --platform "linux/$arch" "$work/image.tar" >&2
    if ! k3s ctr -n k8s.io images ls | awk -v name="$repo:dev" -v d="$digest" \
        '$1==name && $3==d {found=1} END {exit !found}'; then
        echo "Imported $repo:dev does not match $digest" >&2
        return 1
    fi
    if ! k3s crictl inspecti "$ref" >/dev/null 2>&1; then
        k3s ctr -n k8s.io images tag "$repo:dev" "$ref" >&2
    fi
    k3s crictl inspecti "$ref" >/dev/null
    printf '%s\n' "$ref"
}
shopt -s inherit_errexit
backend=$(package_image backend platform platform/deploy/k3s)
engine=$(package_image execution-engine execution-engine execution-engine --opt "build-arg:FRAMEWORK_COMMIT=$commit")
printf 'backend_image=%s\nengine_image=%s\n' "$backend" "$engine"
