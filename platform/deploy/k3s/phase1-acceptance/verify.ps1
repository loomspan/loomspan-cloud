param(
    [Parameter(Mandatory)][string] $EngineJar,
    [string] $TraefikCrds = "$PSScriptRoot/../../../build/pr216-fixture/traefik-crd.yaml",
    [string] $TraefikRbac = "$PSScriptRoot/../../../build/pr216-fixture/traefik-rbac.yaml",
    [string] $DockerContext = "desktop-linux",
    [string] $OpenSsl = "openssl",
    [switch] $MissionTimeoutRollout,
    [switch] $PublicationRecovery,
    [switch] $PhaseTwoLifecycle
)

$ErrorActionPreference = 'Stop'
$jar = (Resolve-Path -LiteralPath $EngineJar).Path
$crds = (Resolve-Path -LiteralPath $TraefikCrds).Path
$rbac = (Resolve-Path -LiteralPath $TraefikRbac).Path
$options = @()
if ($MissionTimeoutRollout) { $options += '--mission-timeout-rollout' }
if ($PublicationRecovery) { $options += '--publication-recovery' }
if ($PhaseTwoLifecycle) { $options += '--phase-two-lifecycle' }
& python -I "$PSScriptRoot/verify.py" --engine-jar $jar --crds $crds --rbac $rbac --context $DockerContext --openssl $OpenSsl @options
exit $LASTEXITCODE
