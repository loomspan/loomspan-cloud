#!/usr/bin/env bash
# Disposable privileged nodes only. No host kubeconfig or external destinations.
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
python3 -B actual.py "$state" build
for phase in initial cross cross-reboot same restart disabled recover loss repair delayed; do
    python3 -B recovery.py "$state" "$phase" | tee "$state/$phase.txt"
done
python3 -B recovery.py "$state" repair after-delay | tee "$state/after-delay.txt"
python3 -B recovery_results.py "$state"
