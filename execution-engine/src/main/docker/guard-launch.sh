#!/bin/sh
set -eu
fail() { echo 'Engine firewall marker missing or stale' >&2; exit 78; }
case "${LOOMSPAN_GUARD:-}" in ''|*[!0-9a-f]*) fail ;; esac
[ "${#LOOMSPAN_GUARD}" -eq 64 ] || fail
IFS= read -r marker < /sys/class/net/lo/ifalias || fail
[ "$marker" = "$LOOMSPAN_GUARD" ] || fail
exec java -jar /app/execution-engine.jar "$@"
