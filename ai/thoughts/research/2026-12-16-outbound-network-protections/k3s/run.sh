#!/usr/bin/env bash
# Disposable lab. Requires a Docker environment approved for privileged K3s nodes.
set -euo pipefail
cd "$(dirname "$0")"
state="/tmp/ls-net-$(python3 -c 'import secrets; print(secrets.token_hex(6))')"
echo "Raw results in $state"
trap 'python3 -B cluster.py "$state" down' EXIT
python3 -B cluster.py "$state" up
for phase in fixtures measure verify timing namespace_trial; do
    python3 -B "$phase.py" "$state"
done
