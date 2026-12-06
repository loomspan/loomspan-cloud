#Requires -Version 7.4
[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidatePattern('^[A-Za-z0-9][A-Za-z0-9._/:@-]*$')][string]$Image,
    [Parameter(Mandatory)][ValidatePattern('^[A-Za-z0-9][A-Za-z0-9.-]*$')][string]$FrameworkVersion
)

$ErrorActionPreference = 'Stop'
$manifest = Join-Path $PSScriptRoot '../platform/deploy/k3s/manifests/engine.yaml'
$arguments = [regex]::Matches((Get-Content -Raw -LiteralPath $manifest),
    '(?m)^[ \t]+args:[ \t]*\[(?<argument>--[a-z][a-z0-9.-]*=/dev/termination-log)\][ \t]*\r?$')
if ($arguments.Count -ne 1) { throw 'The engine Deployment must supply exactly one termination log argument.' }
$manifestArgument = $arguments[0].Groups['argument'].Value
$fixture = [IO.Directory]::CreateTempSubdirectory('loomspan-pr213-image-fixture-').FullName
$previousKey = $env:LOOMSPAN_CONSOLE_API_KEY
function New-Cert([string]$Name, [string]$Usage, [string]$SAN, [int]$Serial) {
    openssl req -new -newkey ec -pkeyopt 'ec_paramgen_curve:P-256' -nodes -subj "/CN=$Name" -out "$Name.csr" -keyout "$Name.key" 2>$null
    if ($LASTEXITCODE) { throw 'Unable to generate fixture key.' }
    Set-Content -LiteralPath "$Name.ext" -Value @("extendedKeyUsage=$Usage", "subjectAltName=$SAN") -Encoding ascii
    openssl x509 -req -days 2 -in "$Name.csr" -CA 'ca.crt' -CAkey 'ca.key' -set_serial $Serial -extfile "$Name.ext" -out "$Name.crt" 2>$null
    if ($LASTEXITCODE) { throw 'Unable to issue fixture certificate.' }
}
Push-Location -LiteralPath $fixture
try {
    $terminationLog = Join-Path $fixture 'termination-log'
    $null = New-Item -ItemType File -Path $terminationLog
    if (!$IsWindows) {
        chmod 0666 -- $terminationLog
        if ($LASTEXITCODE) { throw 'Unable to make the fixture termination log writable.' }
    }
    openssl req -x509 -newkey ec -pkeyopt 'ec_paramgen_curve:P-256' -nodes -days 2 -subj '/CN=Fixture CA' -addext 'basicConstraints=critical,CA:TRUE' -addext 'keyUsage=critical,keyCertSign' -keyout ca.key -out ca.crt 2>$null
    if ($LASTEXITCODE) { throw 'Unable to generate fixture CA.' }
    New-Cert 'server' 'serverAuth' 'DNS:execution-engine.loomspan-engine.svc' 11
    New-Cert 'readiness' 'clientAuth' 'URI:spiffe://loomspan-cloud/engine/readiness' 12
    New-Cert 'management' 'clientAuth' 'URI:spiffe://loomspan-cloud/management/backend' 13
    $smoke = @'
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
'@
    [IO.File]::WriteAllText((Join-Path $fixture 'smoke.sh'), $smoke.Replace("`r`n", "`n"))
    $env:LOOMSPAN_CONSOLE_API_KEY = 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
    $dockerArgs = @('run', '--pull=never', '--rm', '--network', 'none', '--read-only', '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges',
        '--tmpfs', '/tmp:rw,uid=10001,gid=10001,mode=1777',
        '--tmpfs', '/var/lib/loomspan/engine-traces:rw,uid=10001,gid=10001,mode=0770',
        '--tmpfs', '/var/run/loomspan/engine-transport:rw,uid=10001,gid=10001,mode=0700',
        '--tmpfs', '/var/run/loomspan/engine-readiness:rw,uid=10001,gid=10001,mode=0700',
        '--mount', "type=bind,source=$fixture,target=/fixture,readonly",
        '--mount', "type=bind,source=$terminationLog,target=/dev/termination-log",
        '--env', 'LOOMSPAN_CONSOLE_API_KEY', '--env', 'SPRING_PROFILES_ACTIVE=k3s',
        '--entrypoint', '/bin/sh', $Image, '/fixture/smoke.sh', $FrameworkVersion, $manifestArgument)
    docker @dockerArgs
    if ($LASTEXITCODE) { throw 'Engine image smoke failed.' }
} finally {
    Pop-Location
    $env:LOOMSPAN_CONSOLE_API_KEY = $previousKey
    $resolved = (Resolve-Path -LiteralPath $fixture).Path
    $temp = (Resolve-Path -LiteralPath ([IO.Path]::GetTempPath())).Path
    if ([IO.Path]::GetDirectoryName($resolved).Equals($temp.TrimEnd([IO.Path]::DirectorySeparatorChar),
        [StringComparison]::OrdinalIgnoreCase) -and [IO.Path]::GetFileName($resolved) -like 'loomspan-pr213-image-fixture-*') {
        Remove-Item -LiteralPath $resolved -Recurse -Force
    }
}
