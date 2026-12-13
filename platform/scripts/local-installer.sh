#!/usr/bin/env bash
# Use the kubectl bundled with the local K3s installation on both Ubuntu hosts.
set -euo pipefail
export PATH=/usr/local/bin:/usr/bin:/bin
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
installer=$(dirname "$0")/../build/loomspan-installer
[[ -x $installer ]] || { echo "Build $installer first" >&2; exit 1; }
tools=$(mktemp -d)
trap 'rm -f "$tools/kubectl"; rmdir "$tools"' EXIT
ln -s "$(command -v k3s)" "$tools/kubectl"
PATH="$tools:$PATH" "$installer" "$@"
