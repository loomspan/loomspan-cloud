#!/usr/bin/env bash
# Only on a disposable Docker host approved for privileged isolated K3s nodes.
set -euo pipefail
cd "$(dirname "$0")"
state="/tmp/ls-net-$(python3 -c 'import secrets; print(secrets.token_hex(6))')"
echo "Raw results in $state"
python3 -B installer_overlay.py "$state" overlay
cleanup() {
    python3 -B cluster.py "$state" down
    docker image rm "${state##*/}-lab:local" >/dev/null
}
trap cleanup EXIT
python3 -B cluster.py "$state" up
python3 -B fixtures.py "$state"
python3 -B actual.py "$state" build
python3 -B guard_setup.py "$state" install
python3 -B recovery.py "$state" guard-initial
python3 -B guard_setup.py "$state" attach
for phase in before upgrade rollback; do
    python3 -B installer_trial.py "$state" "$phase" | tee "$state/$phase.log"
done
python3 -B installer_worker.py "$state" join
python3 -B installer_worker.py "$state" prepare-worker | tee "$state/worker.log"
