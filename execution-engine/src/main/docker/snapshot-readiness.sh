#!/bin/sh
set -eu

transport=/var/run/loomspan/engine-transport
readiness=/var/run/loomspan/engine-readiness
# Resolve once so a rotation cannot leave curl with a mixed private key and leaf.
generation=$(readlink "$readiness/..data")
readiness="$readiness/$generation"
host=execution-engine.loomspan-engine.svc
case "${LOOMSPAN_CONSOLE_API_KEY:-}" in
    ''|*[!a-f0-9]*) exit 1 ;;
esac
[ "${#LOOMSPAN_CONSOLE_API_KEY}" -eq 64 ] || exit 1

status=$(printf 'header = "X-loomspan-Api-Key: %s"\n' "$LOOMSPAN_CONSOLE_API_KEY" |
    curl --disable --config - --silent --fail --noproxy '*' --connect-timeout 1 --max-time 2 \
        --max-filesize 65536 --output /dev/null --write-out '%{http_code}' \
        --resolve "$host:8443:127.0.0.1" --cacert "$transport/ca.crt" \
        --cert "$readiness/tls.crt" --key "$readiness/tls.key" \
        "https://$host:8443/_loomspan/observability/v1/instance")
[ "$status" = 200 ]
