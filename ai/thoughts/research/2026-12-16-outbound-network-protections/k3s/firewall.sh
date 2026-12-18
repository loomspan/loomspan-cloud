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
python3 -B cluster.py "$state" firewall
python3 -B fixtures.py "$state"
python3 -B actual.py "$state" build
for phase in base ip stale all repeat worker local unlocal worker-fixed; do
    python3 -B firewall.py "$state" "$phase"
done
python3 -B recovery.py "$state" worker-start
python3 -B recovery.py "$state" cross
python3 -B worker_reboot.py "$state" test
python3 -B worker_boot.py "$state" join
python3 -B worker_boot.py "$state" verify
python3 -B firewall.py "$state" host-only
python3 -B firewall_results.py "$state"
