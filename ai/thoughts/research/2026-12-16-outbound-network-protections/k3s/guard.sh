#!/usr/bin/env bash
# Only use on a Docker host approved for isolated privileged K3s fixtures.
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
python3 -B fixtures.py "$state"
python3 -B actual.py "$state" build
python3 -B guard_setup.py "$state" install
for phase in guard-initial guard-cross guard-restart; do
    python3 -B recovery.py "$state" "$phase"
done
python3 -B guard_setup.py "$state" attach
python3 -B guard_tests.py "$state" matrix
python3 -B guard_tests.py "$state" faults
python3 -B -c 'from guard_setup import extra_networks; extra_networks(False)' "$state" detach
for phase in guard-same guard-combined; do
    python3 -B recovery.py "$state" "$phase"
done
python3 -B guard_results.py "$state"
