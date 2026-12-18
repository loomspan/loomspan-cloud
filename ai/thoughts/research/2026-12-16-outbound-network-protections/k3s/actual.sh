#!/usr/bin/env bash
# Only on a Docker host approved for privileged disposable K3s nodes.
set -euo pipefail
cd "$(dirname "$0")"
state="/tmp/ls-net-$(python3 -c 'import secrets; print(secrets.token_hex(6))')"
echo "Raw results in $state"
cleanup() {
    python3 -B cluster.py "$state" down
    docker image rm "${state##*/}-lab:local" >/dev/null
}
trap cleanup EXIT
python3 -B cluster.py "$state" up
for phase in build setup run late; do
    python3 -B actual.py "$state" "$phase"
done
