#!/usr/bin/env bash
# Smoke-test a locally pulled release image using disposable client identities.
set -euo pipefail
if [[ $# != 2 || ! $1 =~ ^[a-zA-Z0-9][a-zA-Z0-9._/:@-]*$ || ! $2 =~ ^[a-zA-Z0-9][a-zA-Z0-9.-]*$ ]]; then
    echo "Usage: $0 IMAGE FRAMEWORK_VERSION" >&2
    exit 2
fi
manifest="$(dirname "$0")/../platform/deploy/k3s/manifests/engine.yaml"
argument=$(sed -nE 's@^[[:space:]]+args:[[:space:]]*\[(--[a-z][a-z0-9.-]*=/dev/termination-log)\][[:space:]]*$@\1@p' "$manifest")
[[ -n $argument && $argument != *$'\n'* ]] || { echo 'Expected one termination log argument' >&2; exit 1; }

[[ $(docker image inspect --format '{{json .Config.Entrypoint}}' "$1") == '["/app/guard-launch.sh"]' ]]
# No guarded sandbox here. Require the production launcher to fail before the fixture starts Java.
status=0
docker run --pull=never --rm --network none "$1" || status=$?
[[ $status == 78 ]]
fixture=$(mktemp -d)
trap 'rm -rf -- "$fixture"' EXIT
cd "$fixture"
mkdir -m 755 shared
key=(-newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes)
# Avoid importing the host's v3_ca extensions alongside our explicit ones.
printf '[req]\ndistinguished_name=dn\n[dn]\n' > fixture.cnf
openssl req -config fixture.cnf -x509 "${key[@]}" -days 2 -subj '/CN=Fixture CA' \
    -addext basicConstraints=critical,CA:TRUE -addext keyUsage=critical,keyCertSign \
    -keyout ca.key -out shared/ca.crt
issue() {
    openssl req -config fixture.cnf -new "${key[@]}" -subj "/CN=$1" -out "$1.csr" -keyout "shared/$1.key"
    printf 'extendedKeyUsage=%s\nsubjectAltName=%s\n' "$2" "$3" > "$1.ext"
    openssl x509 -req -days 2 -in "$1.csr" -CA shared/ca.crt -CAkey ca.key \
        -set_serial "$4" -extfile "$1.ext" -out "shared/$1.crt"
}
issue server serverAuth DNS:execution-engine.loomspan-engine.svc 11
issue readiness clientAuth URI:spiffe://loomspan-cloud/engine/readiness 12
issue management clientAuth URI:spiffe://loomspan-cloud/management/backend 13
cat >shared/smoke.sh <<'SMOKE'
set -eu
tls=/var/run/loomspan/engine-transport
readiness=/var/run/loomspan/engine-readiness
cp /fixture/server.crt "$tls/tls.crt"
cp /fixture/server.key "$tls/tls.key"
cp /fixture/ca.crt "$tls/ca.crt"
mkdir "$readiness/..fixture"
cp /fixture/readiness.crt "$readiness/..fixture/tls.crt"
cp /fixture/readiness.key "$readiness/..fixture/tls.key"
ln -s ..fixture "$readiness/..data"

if /app/snapshot-readiness.sh; then
    echo "Snapshot probe was already ready before Java started."
    exit 1
fi
java -jar /app/execution-engine.jar "$2" > /tmp/jvm.log 2>&1 &
jvm=$!
trap 'kill -TERM "$jvm" 2>/dev/null || true; wait "$jvm" || true' EXIT
started=false
for count in $(seq 1 60); do
    if /app/snapshot-readiness.sh; then started=true; break; fi
    if ! kill -0 "$jvm" 2>/dev/null; then cat /tmp/jvm.log; exit 1; fi
    sleep 1
done
if [ "$started" != true ]; then cat /tmp/jvm.log; exit 1; fi
if LOOMSPAN_CONSOLE_API_KEY=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb /app/snapshot-readiness.sh; then
    echo "The live snapshot probe accepted a wrong Console key."
    exit 1
fi

host=execution-engine.loomspan-engine.svc
printf 'header = "X-loomspan-Api-Key: %s"\n' "$LOOMSPAN_CONSOLE_API_KEY" |
    curl --disable --config - --silent --fail --noproxy '*' --max-time 3 \
    --resolve "$host:8443:127.0.0.1" --cacert /fixture/ca.crt \
    --cert /fixture/management.crt --key /fixture/management.key \
    "https://$host:8443/_loomspan/observability/v1/instance" > /tmp/instance.json
grep -Fq "\"consoleCompatibilityVersion\":\"$1\"" /tmp/instance.json
grep -q '"instanceId":"' /tmp/instance.json
grep -q '"namespaces":\[' /tmp/instance.json
instance_id=$(sed -n 's/.*"instanceId":"\([^"]*\)".*/\1/p' /tmp/instance.json)
test -n "$instance_id"
grep -Fxq "loomspan-console-instance=$instance_id" /dev/termination-log
if grep -q '"publicationVersion":"' /tmp/instance.json; then exit 1; fi
kill -TERM "$jvm"
for count in $(seq 1 30); do
    if ! /app/snapshot-readiness.sh; then
        echo 'Verified packaged snapshot probe before startup, while accepting traffic, after SIGTERM, and with a wrong key. Management mTLS observed a DNS-only engine with zero installed Cloud publications.'
        exit 0
    fi
    sleep 1
done
echo 'Snapshot probe still accepted traffic after SIGTERM.'
exit 1
SMOKE

# The private parent stays mode 0700. Only fixture leaves go into the container.
chmod 0644 shared/*
touch termination-log
chmod 0666 termination-log
export LOOMSPAN_CONSOLE_API_KEY
LOOMSPAN_CONSOLE_API_KEY=$(openssl rand -hex 32)
docker run --pull=never --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges \
    --tmpfs /tmp:rw,uid=10001,gid=10001,mode=1777 \
    --tmpfs /var/lib/loomspan/engine-traces:rw,uid=10001,gid=10001,mode=0770 \
    --tmpfs /var/run/loomspan/engine-transport:rw,uid=10001,gid=10001,mode=0700 \
    --tmpfs /var/run/loomspan/engine-readiness:rw,uid=10001,gid=10001,mode=0700 \
    --mount "type=bind,source=$fixture/shared,target=/fixture,readonly" \
    --mount "type=bind,source=$fixture/termination-log,target=/dev/termination-log" \
    --env LOOMSPAN_CONSOLE_API_KEY --env SPRING_PROFILES_ACTIVE=k3s \
    --entrypoint /bin/sh "$1" /fixture/smoke.sh "$2" "$argument"
