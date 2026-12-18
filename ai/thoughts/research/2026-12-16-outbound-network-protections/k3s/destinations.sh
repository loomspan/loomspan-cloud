#!/usr/bin/env bash
# Run only on a Docker host approved for disposable privileged K3s nodes.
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
for phase in build setup destination; do
    python3 -B actual.py "$state" "$phase"
done
for phase in images prepare baseline protect combined retention replace dual storage; do
    python3 -B destinations.py "$state" "$phase" | tee "$state/$phase.txt"
done
