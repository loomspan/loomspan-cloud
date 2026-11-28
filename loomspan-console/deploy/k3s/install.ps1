#Requires -Version 7.4
[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidateNotNullOrEmpty()][string]$Context,
    [Parameter(Mandatory)][ValidateSet('Prepare', 'Initialize', 'Reconcile', 'Recover')][string]$Mode,
    [ValidatePattern('^(?=.{1,253}$)[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$')][string]$Hostname,
    [ValidatePattern('^[A-Za-z0-9][A-Za-z0-9._/:@-]*$')][string]$Image,
    [ValidatePattern('^[a-z0-9][a-z0-9.-]*$')][string]$IngressTlsSecret,
    [ValidatePattern('^[a-z0-9][a-z0-9.-]*$')][string]$PostgresSecret,
    [ValidatePattern('^[A-Za-z0-9_.-]+$')][string]$PostgresPasswordKey = 'password',
    [ValidatePattern('^[A-Za-z0-9_.-]+$')][string]$PostgresCaKey,
    [string]$InitialConfig,
    [ValidatePattern('^[1-9][0-9]*(?:Ki|Mi|Gi|Ti)$')][string]$Capacity = '10Gi',
    [ValidatePattern('^[a-z0-9][a-z0-9-]*$')][string]$RecoveredVolume
)

$ErrorActionPreference = 'Stop'
$management = 'loomspan-management'
$engine = 'loomspan-engine'
$longhorn = 'longhorn-system'
$passphraseName = 'loomspan-volume-passphrase'
$storageClassName = 'loomspan-encrypted-rwx'
$claimName = 'loomspan-data'
$traceName = 'loomspan-engine-traces'
$stateName = 'loomspan-storage-state'
$mountOptions = @('nfsvers=4.1', 'hard', 'noresvport', 'proto=tcp')
$kubectl = (Get-Command kubectl -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source

function Invoke-Kube([string[]]$Arguments, [string]$InputText) {
    $start = [System.Diagnostics.ProcessStartInfo]::new($kubectl)
    $start.UseShellExecute = $false
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $start.RedirectStandardInput = $true
    $start.StandardInputEncoding = [System.Text.UTF8Encoding]::new($false)
    $start.ArgumentList.Add('--context')
    $start.ArgumentList.Add($Context)
    foreach ($argument in $Arguments) {
        $start.ArgumentList.Add($argument)
    }
    $process = [System.Diagnostics.Process]::Start($start)
    try {
        $stdout = $process.StandardOutput.ReadToEndAsync()
        $stderr = $process.StandardError.ReadToEndAsync()
        try {
            if ($InputText) { $process.StandardInput.Write($InputText) }
        } catch [System.IO.IOException] {
            # kubectl can exit before consuming all input. Report its exit below.
        } finally {
            $process.StandardInput.Close()
        }
        $process.WaitForExit()
        $output = $stdout.GetAwaiter().GetResult()
        $diagnostic = $stderr.GetAwaiter().GetResult()
        if ($process.ExitCode -ne 0) {
            $category = 'API or command error'
            if ($diagnostic -match '(?i)\b(forbidden|unauthorized|notfound|alreadyexists|invalid|conflict|timeout)\b') {
                $category = $Matches[1]
            }
            throw "kubectl $($Arguments -join ' ') failed against context '$Context' ($category, exit $($process.ExitCode)). Check access and resource state before retrying."
        }
        return $output
    } finally {
        $process.Dispose()
    }
}

function Read-Kube([string]$Resource, [string]$Name, [string]$Namespace) {
    $arguments = @('get', $Resource)
    if ($Name) { $arguments += @($Name, '--ignore-not-found') }
    if ($Namespace) { $arguments += @('-n', $Namespace) }
    $result = Invoke-Kube ($arguments + @('-o', 'json'))
    if ($result.Trim()) { return ConvertFrom-Json -InputObject $result -AsHashtable }
}

function Require-Kube([string]$Resource, [string]$Name, [string]$Namespace) {
    $result = Read-Kube $Resource $Name $Namespace
    if (!$result) { throw "Missing $Resource/$Name ($Namespace). Restore or provision the intended resource before retrying." }
    return $result
}

function Render([string]$Name, [hashtable]$Values = @{}) {
    $file = Join-Path $PSScriptRoot "manifests/$Name.yaml"
    $manifest = Get-Content -Raw -LiteralPath $file
    foreach ($key in $Values.Keys) {
        $manifest = $manifest.Replace(('__' + $key + '__'), [string]$Values[$key])
    }
    if ($manifest -match '__[A-Z_]+__') { throw "Unresolved template value in $Name.yaml." }
    return $manifest
}

function Apply-Manifest([string]$Manifest) {
    $null = Invoke-Kube @('apply', '--server-side', '--field-manager=loomspan-installer', '-f', '-') $Manifest
}

function Create-Manifest([string]$Manifest) {
    $null = Invoke-Kube @('create', '-f', '-') $Manifest
}

function Assert-Storage([bool]$Condition, [string]$Resource, [string]$Requirement) {
    if (!$Condition) { throw "$Resource is incompatible: $Requirement. Preserve the data and restore the recorded storage resources before retrying." }
}

function New-ObjectDocument([string]$Kind, [string]$Name, [string]$Namespace, [hashtable]$Fields) {
    $document = @{ apiVersion = 'v1'; kind = $Kind; metadata = @{ name = $Name; namespace = $Namespace } }
    foreach ($field in $Fields.Keys) { $document[$field] = $Fields[$field] }
    return ConvertTo-Json -InputObject $document -Depth 12 -Compress
}

function New-PassphraseSecret {
    $secure = Read-Host 'Enter the saved Longhorn volume passphrase' -AsSecureString
    try {
        if (!$secure.Length) { throw 'A saved volume passphrase is required.' }
        $value = [System.Net.NetworkCredential]::new('', $secure).Password
        Create-Manifest (New-ObjectDocument 'Secret' $passphraseName $management @{
            immutable = $true
            type = 'Opaque'
            stringData = @{ CRYPTO_KEY_VALUE = $value; CRYPTO_KEY_PROVIDER = 'secret' }
        })
    } finally {
        $value = $null
        $secure.Dispose()
    }
}

function Assert-ClusterProfile {
    $traefik = Require-Kube 'deployment' 'traefik' 'kube-system'
    $container = @($traefik.spec.template.spec.containers | Where-Object { $_.name -eq 'traefik' })
    if ($container.Count -ne 1 -or $container[0].image -notmatch ':[vV]?(\d+\.\d+\.\d+)(?:@sha256:[a-f0-9]+)?$' -or
        [version]$Matches[1] -lt [version]'3.8.0' -or !$traefik.status.availableReplicas) {
        throw 'A running K3s Traefik 3.8.0 or newer deployment with a version-tagged image is required.'
    }
    $traefikArgs = $container[0].args
    if (!($traefikArgs -match '^--entrypoints\.websecure\.address=') -or !($traefikArgs -match '^--providers\.kubernetescrd(?:=true)?$') -or
        ($traefikArgs -match '^--entrypoints\.websecure\.http\.middlewares=')) {
        throw 'Enable the Traefik Kubernetes CRD provider and websecure entrypoint without inherited middleware for this installation.'
    }
    $routeCRD = Require-Kube 'crd' 'ingressroutes.traefik.io'
    $routeVersion = $routeCRD.spec.versions | Where-Object { $_.name -eq 'v1alpha1' -and $_.served }
    $timeouts = $routeVersion.schema.openAPIV3Schema.properties.spec.properties.routes.items.properties.respondingTimeouts.properties
    if (!$timeouts.readTimeout -or !$timeouts.writeTimeout) {
        throw 'Update the Traefik IngressRoute CRD to support readTimeout and writeTimeout under spec.routes.respondingTimeouts.'
    }
    $null = Require-Kube 'csidriver' 'driver.longhorn.io'
    $null = Require-Kube 'crd' 'volumes.longhorn.io'
    $manager = Require-Kube 'daemonset' 'longhorn-manager' $longhorn
    $managerContainer = @($manager.spec.template.spec.containers | Where-Object { $_.name -eq 'longhorn-manager' })
    if ($managerContainer.Count -ne 1 -or $managerContainer[0].image -notmatch ':[vV]?(\d+\.\d+\.\d+)(?:@sha256:[a-f0-9]+)?$' -or
        [version]$Matches[1] -lt [version]'1.13.0' -or !$manager.status.numberReady) {
        throw 'A running Longhorn 1.13.0 or newer is required for the node-only encryption Secret references.'
    }
}

function Assert-SecretInputs {
    $certificate = Require-Kube 'secret' $IngressTlsSecret $management
    if ($certificate.type -ne 'kubernetes.io/tls' -or !$certificate.data['tls.crt'] -or !$certificate.data['tls.key']) {
        throw "Ingress TLS Secret/$IngressTlsSecret must contain a TLS certificate and key."
    }
    try {
        $pem = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($certificate.data['tls.crt']))
        $key = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($certificate.data['tls.key']))
        $pair = [System.Security.Cryptography.X509Certificates.X509Certificate2]::CreateFromPem($pem, $key)
        try {
            if (!$pair.HasPrivateKey -or !$pair.MatchesHostname($Hostname, $true, $false) -or
                (Get-Date) -lt $pair.NotBefore -or (Get-Date) -gt $pair.NotAfter) {
                throw 'Ingress certificate mismatch.'
            }
        } finally {
            $pair.Dispose()
        }
    } catch {
        throw "Ingress TLS Secret/$IngressTlsSecret needs a current certificate matching '$Hostname' and its private key."
    }
    $postgres = Require-Kube 'secret' $PostgresSecret $management
    if (!$postgres.data[$PostgresPasswordKey] -or ($PostgresCaKey -and !$postgres.data[$PostgresCaKey])) {
        throw "PostgreSQL Secret/$PostgresSecret needs the selected password and optional CA keys."
    }
}

function Assert-EngineBoundary {
    $namespace = Require-Kube 'namespace' $engine
    if ($namespace.metadata.labels['pod-security.kubernetes.io/enforce'] -ne 'restricted') {
        throw "Namespace/$engine must enforce restricted pod security for the trace-only mount."
    }
    $policies = Read-Kube 'networkpolicy' '' $engine
    foreach ($policy in $policies.items) {
        if ($policy.metadata.name -ne 'loomspan-engine-workload-egress' -and
            ($policy.spec.policyTypes -contains 'Egress' -or $policy.spec.egress)) {
            throw "Review NetworkPolicy/$($policy.metadata.name) in $engine; additional egress policies can reopen direct access to the root NFS export."
        }
    }
}

function Read-LonghornStorage {
    $secret = Require-Kube 'secret' $passphraseName $management
    Assert-Storage ($secret.type -eq 'Opaque' -and $secret.immutable -and $secret.data.CRYPTO_KEY_VALUE -and
        $secret.data.CRYPTO_KEY_PROVIDER -ceq 'c2VjcmV0') "Secret/$passphraseName" 'expected the immutable Longhorn passphrase Secret'
    $class = Require-Kube 'storageclass' $storageClassName
    Assert-Storage ($class.provisioner -eq 'driver.longhorn.io' -and $class.parameters.encrypted -ceq 'true' -and
        $class.parameters.migratable -ceq 'false' -and $class.parameters.fsType -ceq 'ext4' -and
        $class.reclaimPolicy -eq 'Retain' -and $class.volumeBindingMode -eq 'Immediate') "StorageClass/$storageClassName" 'expected retained encrypted Longhorn filesystem'
    foreach ($operation in @('node-stage', 'node-publish', 'node-expand')) {
        Assert-Storage ($class.parameters["csi.storage.k8s.io/$operation-secret-name"] -ceq $passphraseName -and
            $class.parameters["csi.storage.k8s.io/$operation-secret-namespace"] -ceq $management) "StorageClass/$storageClassName" "expected $operation Secret reference"
    }
    $claim = Require-Kube 'pvc' $claimName $management
    Assert-Storage ($claim.status.phase -eq 'Bound' -and $claim.spec.volumeName -and $claim.spec.storageClassName -eq $storageClassName -and
        $claim.spec.volumeMode -eq 'Filesystem' -and ($claim.spec.accessModes -join ',') -eq 'ReadWriteMany') "PVC/$claimName" 'expected a bound RWX filesystem claim'
    $pv = Require-Kube 'pv' $claim.spec.volumeName
    $csi = $pv.spec.csi
    Assert-Storage ($pv.status.phase -eq 'Bound' -and $pv.spec.persistentVolumeReclaimPolicy -eq 'Retain' -and
        $pv.spec.storageClassName -eq $storageClassName -and $pv.spec.volumeMode -eq 'Filesystem' -and
        ($pv.spec.accessModes -join ',') -eq 'ReadWriteMany' -and $pv.spec.claimRef.name -eq $claimName -and
        $pv.spec.claimRef.namespace -eq $management -and $pv.spec.claimRef.uid -ceq $claim.metadata.uid -and
        $csi.driver -eq 'driver.longhorn.io' -and $csi.fsType -eq 'ext4' -and $csi.volumeHandle) "PV/$($pv.metadata.name)" 'expected tracked CSI binding, Retain and a Longhorn volume handle'
    foreach ($reference in @($csi.nodeStageSecretRef, $csi.nodePublishSecretRef, $csi.nodeExpandSecretRef)) {
        Assert-Storage ($reference.name -eq $passphraseName -and $reference.namespace -eq $management) "PV/$($pv.metadata.name)" 'expected node-side passphrase Secret references'
    }
    $volume = Require-Kube 'volumes.longhorn.io' $csi.volumeHandle $longhorn
    Assert-Storage ($volume.spec.encrypted -eq $true -and $volume.spec.accessMode -eq 'rwx' -and !$volume.spec.migratable) "Longhorn Volume/$($csi.volumeHandle)" 'expected regular encrypted RWX storage'
    return @{
        secretUID = $secret.metadata.uid
        storageClassUID = $class.metadata.uid
        claimUID = $claim.metadata.uid
        pvName = $pv.metadata.name
        pvUID = $pv.metadata.uid
        volumeHandle = $csi.volumeHandle
        volumeUID = $volume.metadata.uid
        capacity = $pv.spec.capacity.storage
    }
}

function Read-TraceEndpoint([string]$VolumeHandle) {
    $volume = Require-Kube 'volumes.longhorn.io' $VolumeHandle $longhorn
    $endpoint = $null
    if (![Uri]::TryCreate([string]$volume.status.shareEndpoint, [UriKind]::Absolute, [ref]$endpoint) -or
        $endpoint.Scheme -ne 'nfs' -or !$endpoint.IsDefaultPort -or $endpoint.HostNameType -ne 'IPv4' -or
        $endpoint.UserInfo -or $endpoint.Query -or $endpoint.Fragment -or $endpoint.AbsolutePath -cne "/$VolumeHandle") {
        throw "Longhorn Volume/$VolumeHandle needs its regular IPv4 NFS share endpoint before the trace projection can bind."
    }
    $service = Require-Kube 'service' $VolumeHandle $longhorn
    $nfsPort = @($service.spec.ports | Where-Object { $_.port -eq 2049 -and $_.protocol -eq 'TCP' })
    Assert-Storage ($service.spec.type -eq 'ClusterIP' -and $service.spec.clusterIP -ceq $endpoint.Host -and $nfsPort.Count -eq 1) "Longhorn Service/$VolumeHandle" 'expected live ClusterIP NFS TCP/2049'
    return @{ shareHost = $endpoint.Host; sharePath = "$($endpoint.AbsolutePath)/engine-traces"; shareServiceUID = $service.metadata.uid }
}

function Read-TraceProjection([hashtable]$Endpoint, [string]$Size) {
    $claim = Require-Kube 'pvc' $traceName $engine
    Assert-Storage ($claim.status.phase -eq 'Bound' -and $claim.spec.volumeName -eq $traceName -and
        $claim.spec.volumeMode -eq 'Filesystem' -and $claim.spec.storageClassName -ceq '' -and
        ($claim.spec.accessModes -join ',') -eq 'ReadWriteMany') "PVC/$traceName" 'expected a bound static RWX claim in the engine namespace'
    $pv = Require-Kube 'pv' $traceName
    # Kubernetes omits the PV's storageClassName when the volume has no class.
    Assert-Storage ($pv.status.phase -eq 'Bound' -and $pv.spec.persistentVolumeReclaimPolicy -eq 'Retain' -and
        ($pv.spec.storageClassName ?? '') -ceq '' -and $pv.spec.volumeMode -eq 'Filesystem' -and
        $pv.spec.capacity.storage -ceq $Size -and ($pv.spec.accessModes -join ',') -eq 'ReadWriteMany' -and
        $pv.spec.claimRef.name -eq $traceName -and $pv.spec.claimRef.namespace -eq $engine -and
        $pv.spec.claimRef.uid -ceq $claim.metadata.uid -and !$pv.spec.nfs.readOnly -and
        $pv.spec.nfs.server -ceq $Endpoint.shareHost -and $pv.spec.nfs.path -ceq $Endpoint.sharePath -and
        $pv.spec.mountOptions -and !(Compare-Object $mountOptions $pv.spec.mountOptions)) "PV/$traceName" 'expected the retained trace-only NFS projection and locking mount options'
    return @{ traceClaimUID = $claim.metadata.uid; tracePVUID = $pv.metadata.uid }
}

function Assert-FreshStorage {
    foreach ($resource in @(
        @('configmap', $stateName, $management), @('secret', $passphraseName, $management),
        @('storageclass', $storageClassName, ''), @('pvc', $claimName, $management), @('pvc', $traceName, $engine),
        @('job', 'loomspan-storage-bootstrap', $management), @('configmap', 'loomspan-initial-config', $management),
        @('deployment', 'loomspan-storage-keepalive', $management), @('deployment', 'loomspan-cloud', $management)
    )) {
        if (Read-Kube @resource) {
            throw "Found $($resource[0])/$($resource[1]). Use Reconcile for a complete install, or inspect and recover the partial installation before provisioning."
        }
    }
    $volumes = Read-Kube 'pv'
    foreach ($volume in $volumes.items) {
        if ($volume.metadata.name -in @($traceName, 'loomspan-recovered-data') -or $volume.spec.storageClassName -eq $storageClassName -or
            ($volume.spec.claimRef.namespace -eq $management -and $volume.spec.claimRef.name -eq $claimName) -or
            ($RecoveredVolume -and $volume.spec.csi.volumeHandle -ceq $RecoveredVolume)) {
            throw "Found retained PV/$($volume.metadata.name). Recover its backing data before provisioning new storage."
        }
    }
}

$isRecovery = $Mode -eq 'Recover'
if ($Mode -eq 'Prepare') {
    Apply-Manifest (Render 'namespaces')
    Write-Output "Prepared namespaces $management and $engine in $Context."
    exit 0
}
if (!$Hostname -or !$Image -or !$IngressTlsSecret -or !$PostgresSecret) {
    throw 'Hostname, Image, IngressTlsSecret and PostgresSecret are required.'
}
if ($IngressTlsSecret -in @($passphraseName, 'loomspan-management-client-tls') -or
    $PostgresSecret -in @($passphraseName, 'loomspan-management-client-tls', $IngressTlsSecret)) {
    throw 'Postgres, ingress TLS, engine client TLS and volume passphrase must use distinct Secrets.'
}
if (($isRecovery -and !$RecoveredVolume) -or (!$isRecovery -and $RecoveredVolume) -or ($Mode -ne 'Initialize' -and $InitialConfig)) {
    throw 'Recover requires a restored -RecoveredVolume and Initialize alone accepts -InitialConfig.'
}
$initialYaml = ''
if ($Mode -eq 'Initialize') {
    if (!$InitialConfig -or !(Test-Path -LiteralPath $InitialConfig -PathType Leaf)) {
        throw 'Initialize requires a readable -InitialConfig YAML file.'
    }
    $initialYaml = Get-Content -Raw -LiteralPath $InitialConfig
    if (!$initialYaml) { throw 'Initial configuration is empty.' }
}

Assert-ClusterProfile
if ($Mode -ne 'Reconcile') {
    Apply-Manifest (Render 'namespaces')
    Assert-FreshStorage
}
Assert-EngineBoundary
Assert-SecretInputs
$ingress = Render 'ingress' @{ HOSTNAME = $Hostname; INGRESS_TLS = "'$IngressTlsSecret'" }
$null = Invoke-Kube @('apply', '--server-side', '--dry-run=server', '--field-manager=loomspan-installer', '-f', '-') $ingress

if ($Mode -eq 'Reconcile') {
    $state = Require-Kube 'configmap' $stateName $management
    $storage = Read-LonghornStorage
    $endpoint = Read-TraceEndpoint $storage.volumeHandle
    $projection = Read-TraceProjection $endpoint $storage.capacity
    foreach ($pair in ($storage + $endpoint + $projection).GetEnumerator()) {
        Assert-Storage ($state.immutable -and $state.data[$pair.Key] -ceq [string]$pair.Value -and $pair.Value) "ConfigMap/$stateName" "$($pair.Key) must match the installed resource"
    }
} else {
    $recoveryBinding = ''
    $claimCapacity = $Capacity
    if ($isRecovery) {
        $restored = Require-Kube 'volumes.longhorn.io' $RecoveredVolume $longhorn
        $safeToAttach = $restored.spec.encrypted -eq $true -and $restored.spec.accessMode -eq 'rwx' -and
            !$restored.spec.migratable -and $restored.status.state -eq 'detached' -and !$restored.status.restoreRequired
        Assert-Storage $safeToAttach "Longhorn Volume/$RecoveredVolume" 'expected a fully restored, detached, unused encrypted RWX volume'
        $capacityBytes = [long]$restored.spec.size
        if ($capacityBytes -lt 1) { throw "Longhorn Volume/$RecoveredVolume has invalid capacity." }
        $claimCapacity = [string]$capacityBytes
        $recoveryBinding = 'volumeName: loomspan-recovered-data'
    }
    New-PassphraseSecret
    if ($isRecovery) {
        Create-Manifest (Render 'recovered-volume' @{ RECOVERED_VOLUME = "'$RecoveredVolume'"; CAPACITY = "'$claimCapacity'" })
    } else {
        Create-Manifest (New-ObjectDocument 'ConfigMap' 'loomspan-initial-config' $management @{ immutable = $true; data = @{ 'cloud.yaml' = $initialYaml } })
    }
    Create-Manifest (Render 'storage' @{ CAPACITY = "'$claimCapacity'"; RECOVERY_BINDING = $recoveryBinding })
    $null = Invoke-Kube @('wait', '--for=jsonpath={.status.phase}=Bound', '--timeout=180s', "pvc/$claimName", '-n', $management)
    $storage = Read-LonghornStorage
    Create-Manifest (Render 'storage-bootstrap' @{ IMAGE = "'$Image'"; RECOVERY = "$isRecovery".ToLowerInvariant() })
    $null = Invoke-Kube @('wait', '--for=condition=complete', '--timeout=320s', 'job/loomspan-storage-bootstrap', '-n', $management)
    Apply-Manifest (Render 'storage-keepalive' @{ IMAGE = "'$Image'" })
    $null = Invoke-Kube @('rollout', 'status', 'deployment/loomspan-storage-keepalive', '-n', $management, '--timeout=180s')
    $endpoint = Read-TraceEndpoint $storage.volumeHandle
    Create-Manifest (Render 'trace-projection' @{ CAPACITY = "'$($storage.capacity)'"; SHARE_HOST = "'$($endpoint.shareHost)'"; SHARE_PATH = "'$($endpoint.sharePath)'" })
    $null = Invoke-Kube @('wait', '--for=jsonpath={.status.phase}=Bound', '--timeout=180s', "pvc/$traceName", '-n', $engine)
    $projection = Read-TraceProjection $endpoint $storage.capacity
    Create-Manifest (New-ObjectDocument 'ConfigMap' $stateName $management @{
        immutable = $true
        data = ($storage + $endpoint + $projection)
    })
}

if (Read-Kube 'configmap' 'loomspan-initial-config' $management) {
    $null = Invoke-Kube @('delete', 'configmap', 'loomspan-initial-config', '-n', $management, '--ignore-not-found')
}
$caItem = ''
if ($PostgresCaKey) { $caItem = "- {key: '$PostgresCaKey', path: ca.crt}" }
Apply-Manifest (Render 'identity')
Apply-Manifest (Render 'storage-keepalive' @{ IMAGE = "'$Image'" })
Apply-Manifest (Render 'backend' @{
    IMAGE = "'$Image'"
    POSTGRES_SECRET = "'$PostgresSecret'"
    POSTGRES_KEY = "'$PostgresPasswordKey'"
    POSTGRES_CA_ITEM = $caItem
})
Apply-Manifest $ingress
Write-Output "Applied Full Cloud in $Context for https://$Hostname. Storage volume: $($storage.volumeHandle). Check backend readiness after the management client TLS Secret and database are available."
