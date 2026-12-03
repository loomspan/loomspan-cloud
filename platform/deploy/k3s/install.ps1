#Requires -Version 7.4
[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidateNotNullOrEmpty()][string]$Context,
    [Parameter(Mandatory)][ValidateSet('Prepare', 'Initialize', 'Reconcile', 'Recover')][string]$Mode,
    [ValidatePattern('^(?=.{1,253}$)[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$')][string]$Hostname,
    [ValidatePattern('^[A-Za-z0-9][A-Za-z0-9._/:@-]*$')][string]$Image,
    [ValidatePattern('^[A-Za-z0-9][A-Za-z0-9._/:@-]*$')][string]$EngineImage,
    [ValidatePattern('^(?=.{1,253}$)[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$')][string]$ClusterIssuer,
    [ValidatePattern('^[a-z0-9][a-z0-9.-]*$')][string]$IngressTlsSecret,
    [ValidatePattern('^[a-z0-9][a-z0-9.-]*$')][string]$PostgresSecret,
    [ValidatePattern('^[A-Za-z0-9_.-]+$')][string]$PostgresPasswordKey = 'password',
    [ValidatePattern('^[A-Za-z0-9_.-]+$')][string]$PostgresCaKey,
    [string]$InitialConfig,
    [ValidatePattern('^[1-9][0-9]*(?:Ki|Mi|Gi|Ti)$')][string]$Capacity = '10Gi',
    [ValidatePattern('^[a-z0-9][a-z0-9-]*$')][string]$RecoveredVolume,
    [ValidatePattern('^[1-9][0-9]*(?:Ki|Mi|Gi|Ti)$')][string]$HistoryCapacity = '10Gi',
    [ValidatePattern('^[a-z0-9][a-z0-9-]*$')][string]$RecoveredHistoryVolume,
    [switch]$StartEmptyHistory
)

$ErrorActionPreference = 'Stop'
$management = 'loomspan-management'
$engine = 'loomspan-engine'
$longhorn = 'longhorn-system'
$passphraseName = 'loomspan-volume-passphrase'
$consoleSecretName = 'loomspan-console-api-key'
$consoleKeyStateName = 'loomspan-console-key-initialized'
$variableKeySecretName = 'loomspan-variable-encryption-key'
$storageClassName = 'loomspan-encrypted-rwx'
$claimName = 'loomspan-data'
$historyStorageClass = 'loomspan-encrypted-history-rwo'
$historyClaim = 'loomspan-history'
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
    $result = Invoke-Kube ($arguments + @('-o', 'json', '--request-timeout=10s'))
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

function Read-MissionTimeoutPolicy {
    $name = 'loomspan-timeout-inspector-' + [guid]::NewGuid().ToString('N').Substring(0, 12)
    Create-Manifest (Render 'mission-timeout-inspector' @{ NAME = $name; IMAGE = "'$Image'" })
    try {
        $deadline = [System.Diagnostics.Stopwatch]::StartNew()
        do {
            $pod = Read-Kube 'pod' $name $management
            if ($pod.status.phase -in @('Succeeded', 'Failed')) { break }
            Start-Sleep -Milliseconds 500
        } while ($deadline.Elapsed.TotalSeconds -lt 100)
        if ($pod.status.phase -notin @('Succeeded', 'Failed')) {
            throw 'Timed out inspecting the mounted mission timeout policy. Check the Cloud image and config mount before retrying.'
        }
        $output = Invoke-Kube @('logs', $name, '-n', $management, '--limit-bytes=1024', '--request-timeout=10s')
        if ($pod.status.phase -eq 'Failed') {
            $reason = 'Check startup.mission-timeout-default and startup.mission-timeout-maximum in cloud.yaml.'
            if ($output -cmatch '^startup\.mission-timeout-(?:default|maximum)(?:: [A-Za-z0-9 ]+| must not exceed startup\.mission-timeout-maximum)\s*$') {
                $reason = $output.Trim()
            }
            throw "Mounted mission timeout policy inspection failed. $reason"
        }
        try {
            $selection = ConvertFrom-Json -InputObject $output -AsHashtable
        } catch {
            throw 'The Cloud policy inspector did not return valid JSON.'
        }
        if ($selection -isnot [System.Collections.IDictionary]) {
            throw 'The Cloud policy inspector did not return a policy record.'
        }
        foreach ($field in @('default', 'maximum', 'engine', 'public')) {
            if ($selection[$field] -isnot [string] -or $selection[$field] -cnotmatch '^[1-9][0-9]{0,18}(?:s|ns)$') {
                throw "The Cloud policy inspector did not return a canonical $field duration."
            }
        }
        if ($selection.publicNanoseconds -isnot [string] -or $selection.publicNanoseconds -cnotmatch '^[1-9][0-9]{0,18}$') {
            throw 'The Cloud policy inspector did not return a canonical public budget label.'
        }
        return $selection
    } finally {
        $null = Invoke-Kube @('delete', 'pod', $name, '-n', $management, '--ignore-not-found', '--timeout=30s')
    }
}

function Stop-Workload([string]$Namespace, [string]$Name) {
    $deployment = Read-Kube 'deployment' $Name $Namespace
    if ($deployment -and $deployment.spec.replicas -ne 0) {
        $null = Invoke-Kube @('scale', "deployment/$Name", '--replicas=0', '-n', $Namespace, '--request-timeout=10s')
    }
    $deadline = [System.Diagnostics.Stopwatch]::StartNew()
    do {
        $deployment = Read-Kube 'deployment' $Name $Namespace
        $observed = !$deployment -or ($deployment.spec.replicas -eq 0 -and [long]$deployment.status.replicas -eq 0 -and
            [long]$deployment.status.observedGeneration -ge [long]$deployment.metadata.generation)
        if ($observed) {
            $selected = Invoke-Kube @('get', 'pods', '-n', $Namespace, '-l', "app.kubernetes.io/name=$Name", '-o', 'json', '--request-timeout=10s')
            if (!(ConvertFrom-Json -InputObject $selected -AsHashtable).items) { return }
        }
        Start-Sleep -Milliseconds 500
    } while ($deadline.Elapsed.TotalSeconds -lt 120)
    throw "Timed out waiting for deployment/$Name ($Namespace) and its pods to stop. Check workload termination before retrying."
}

function Remove-ObsoleteInvokeServices([string]$Current) {
    $services = Invoke-Kube @('get', 'service', '-n', $management, '-l',
        'app.kubernetes.io/managed-by=loomspan-installer,app.kubernetes.io/component=invoke', '-o', 'json', '--request-timeout=10s')
    foreach ($service in (ConvertFrom-Json -InputObject $services -AsHashtable).items) {
        $name = $service.metadata.name
        if ($service.metadata.namespace -ceq $management -and $name -cne $Current -and $name -cmatch '^loomspan-invoke-[1-9][0-9]{0,18}$' -and
            $service.metadata.labels['app.kubernetes.io/managed-by'] -ceq 'loomspan-installer' -and
            $service.metadata.labels['app.kubernetes.io/component'] -ceq 'invoke') {
            $null = Invoke-Kube @('delete', 'service', $name, '-n', $management, '--ignore-not-found', '--timeout=30s')
        }
    }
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

function Assert-CertificateIssuer {
    $crd = Require-Kube 'crd' 'certificates.cert-manager.io'
    if (!($crd.spec.versions | Where-Object { $_.name -ceq 'v1' -and $_.served })) {
        throw 'cert-manager must serve Certificate resources at cert-manager.io/v1.'
    }
    $issuer = Require-Kube 'clusterissuer' $ClusterIssuer
    if (!($issuer.status.conditions | Where-Object { $_.type -ceq 'Ready' -and $_.status -ceq 'True' -and
        (!$_.observedGeneration -or $_.observedGeneration -eq $issuer.metadata.generation) })) {
        throw "cert-manager ClusterIssuer/$ClusterIssuer is not Ready for the installation certificates."
    }
}

function Read-ConsoleKey([string]$Namespace) {
    $secret = Read-Kube 'secret' $consoleSecretName $Namespace
    if (!$secret) { return }
    $value = ''
    if ($secret.type -ceq 'Opaque' -and $secret.immutable -eq $true -and $secret.data.Count -eq 1) {
        try { $value = [Text.Encoding]::ASCII.GetString([Convert]::FromBase64String($secret.data['api-key'])) }
        catch { $value = '' }
    }
    if ($value -cnotmatch '\A[a-f0-9]{64}\z') {
        throw "Secret/$consoleSecretName in $Namespace must contain one immutable installation Console key."
    }
    return $value
}

function Test-ConsoleKeyReference([string]$Namespace, [string]$Deployment) {
    $workload = Read-Kube 'deployment' $Deployment $Namespace
    if (!$workload) { return $false }
    $pod = $workload.spec.template.spec
    return ($pod.volumes.secret.secretName -ccontains $consoleSecretName -or
        $pod.containers.env.valueFrom.secretKeyRef.name -ccontains $consoleSecretName)
}

function Confirm-ConsoleKeys {
    $managementKey = Read-ConsoleKey $management
    $engineKey = Read-ConsoleKey $engine
    if ($managementKey -and $engineKey -and $managementKey -cne $engineKey) {
        throw 'The installed Cloud and engine Console keys disagree. Restore the original installation key before retrying.'
    }
    if (!$managementKey -and !$engineKey -and
        ((Read-Kube 'configmap' $consoleKeyStateName $management) -or
        (Test-ConsoleKeyReference $management 'loomspan-cloud') -or (Test-ConsoleKeyReference $engine 'execution-engine'))) {
        throw 'Both installation Console keys are missing after becoming workload inputs. Restore the original key before retrying.'
    }
    return $managementKey, $engineKey
}

function Set-ConsoleKeys {
    $managementKey, $engineKey = Confirm-ConsoleKeys
    $value = if ($managementKey) { $managementKey } elseif ($engineKey) { $engineKey } else {
        [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32)).ToLowerInvariant()
    }
    foreach ($namespace in @($management, $engine)) {
        $stored = if ($namespace -ceq $management) { $managementKey } else { $engineKey }
        if ($stored) { continue }
        # A concurrent writer must win a retry through the normal read/equality
        # checks. Never replace the winner's key after a create conflict.
        Create-Manifest (New-ObjectDocument 'Secret' $consoleSecretName $namespace @{
            immutable = $true
            type = 'Opaque'
            stringData = @{ 'api-key' = $value }
        })
    }
    $managementKey, $engineKey = Confirm-ConsoleKeys
    if ($managementKey -cne $value -or $engineKey -cne $value) {
        throw 'The installation Console keys changed during reconciliation. Inspect the Secret state before retrying.'
    }
    # Keep a credential-free record even if both Deployments are later removed.
    $keyState = Read-Kube 'configmap' $consoleKeyStateName $management
    if (!$keyState) {
        Create-Manifest (New-ObjectDocument 'ConfigMap' $consoleKeyStateName $management @{
            immutable = $true
            data = @{ version = '1' }
        })
    } elseif (!$keyState.immutable -or $keyState.data.version -cne '1') {
        throw "ConfigMap/$consoleKeyStateName does not match the installation key state contract."
    }
}

function Test-VariableKey([string]$Value) {
    if ($Value -cnotmatch '\A[A-Za-z0-9+/]{43}=\z') { return $false }
    $bytes = [Convert]::FromBase64String($Value)
    return $bytes.Length -eq 32 -and [Convert]::ToBase64String($bytes) -ceq $Value
}

function New-VariableKeySecret([string]$Value) {
    Create-Manifest (New-ObjectDocument 'Secret' $variableKeySecretName $management @{
        immutable = $true
        type = 'Opaque'
        stringData = @{ key = $Value }
    })
}

function Confirm-VariableKeySecret {
    $secret = Read-Kube 'secret' $variableKeySecretName $management
    $value = ''
    if ($secret -and $secret.immutable -and $secret.type -ceq 'Opaque' -and $secret.data.Count -eq 1) {
        try { $value = [Text.Encoding]::ASCII.GetString([Convert]::FromBase64String($secret.data['key'])) }
        catch { $value = '' }
    }
    if (!(Test-VariableKey $value)) {
        throw "Secret/$variableKeySecretName is missing or invalid. Restore the original variable key from the protected operator recovery copy before retrying."
    }
}

function Restore-VariableKeySecret {
    $pod = 'loomspan-variable-key-recovery-' + [guid]::NewGuid().ToString('N').Substring(0, 12)
    Create-Manifest (Render 'variable-key-recovery' @{ NAME = $pod; IMAGE = "'$Image'" })
    try {
        $null = Invoke-Kube @('wait', '--for=condition=Ready', '--timeout=90s', "pod/$pod", '-n', $management)
        $read = 'set -eu; p=/recovery/variable-encryption-key; test ! -L /recovery; test "$(stat -c %u:%g:%a /recovery)" = 0:0:700; test ! -L "$p"; test -f "$p"; test "$(stat -c %u:%g:%a:%s "$p")" = 0:0:400:44; head -c 45 "$p"'
        $value = Invoke-Kube @('exec', '-n', $management, $pod, '--', '/bin/sh', '-c', $read)
        if (!(Test-VariableKey $value)) {
            throw 'The protected variable encryption recovery copy is invalid. Restore the original key before retrying.'
        }
        New-VariableKeySecret $value
    } finally {
        $null = Invoke-Kube @('delete', 'pod', $pod, '-n', $management, '--ignore-not-found', '--timeout=30s')
    }
}

function Assert-EngineBoundary {
    $namespace = Require-Kube 'namespace' $engine
    if ($namespace.metadata.labels['pod-security.kubernetes.io/enforce'] -ne 'restricted') {
        throw "Namespace/$engine must enforce restricted pod security for the trace-only mount."
    }
    $policies = Read-Kube 'networkpolicy' '' $engine
    foreach ($policy in $policies.items) {
        $spec = $policy.spec
        switch -CaseSensitive ($policy.metadata.name) {
            'loomspan-engine-workload-egress' {
                $ranges = @($spec.egress.ports | ForEach-Object { "$($_.protocol)/$($_.port)-$($_.endPort)" } | Sort-Object)
                if (($spec.policyTypes -join ',') -cne 'Egress' -or $spec.podSelector.Count -ne 0 -or
                    $spec.egress.Count -ne 1 -or $spec.egress[0].to -or
                    ($ranges -join ',') -cne 'TCP/1-2048,TCP/2050-65535,UDP/1-2048,UDP/2050-65535') {
                    throw 'The installed engine egress NetworkPolicy differs from the maintained trace-only boundary.'
                }
            }
            'loomspan-engine-api-ingress' {
                $rule = $spec.ingress[0]
                $peer = $rule.from[0]
                if (($spec.policyTypes -join ',') -cne 'Ingress' -or $spec.egress -or
                    !(Test-OnlyLabel $spec.podSelector 'app.kubernetes.io/name' 'execution-engine') -or
                    $spec.ingress.Count -ne 1 -or $rule.from.Count -ne 1 -or $rule.ports.Count -ne 1 -or
                    !(Test-OnlyLabel $peer.namespaceSelector 'kubernetes.io/metadata.name' $management) -or
                    !(Test-OnlyLabel $peer.podSelector 'app.kubernetes.io/name' 'loomspan-cloud') -or $peer.ipBlock -or
                    $rule.ports[0].protocol -cne 'TCP' -or $rule.ports[0].port -ne 8443 -or $rule.ports[0].endPort) {
                    throw 'The installed engine ingress NetworkPolicy differs from the maintained Go backend boundary.'
                }
            }
            default {
                if ($spec.ingress -or $spec.egress -or $spec.policyTypes -contains 'Egress') {
                    throw "Review NetworkPolicy/$($policy.metadata.name) in $engine; additional policies can reopen engine ingress or direct NFS export access."
                }
            }
        }
    }
}

function Test-OnlyLabel($Selector, [string]$Key, [string]$Value) {
    return ($Selector -and $Selector.Count -eq 1 -and $Selector.matchLabels.Count -eq 1 -and $Selector.matchLabels[$Key] -ceq $Value)
}

function Read-LonghornStorage([string]$StorageClass, [string]$Claim, [string]$AccessMode, [string]$LonghornMode) {
    $secret = Require-Kube 'secret' $passphraseName $management
    Assert-Storage ($secret.type -eq 'Opaque' -and $secret.immutable -and $secret.data.CRYPTO_KEY_VALUE -and
        $secret.data.CRYPTO_KEY_PROVIDER -ceq 'c2VjcmV0') "Secret/$passphraseName" 'expected the immutable Longhorn passphrase Secret'
    $class = Require-Kube 'storageclass' $StorageClass
    Assert-Storage ($class.provisioner -eq 'driver.longhorn.io' -and $class.parameters.encrypted -ceq 'true' -and
        $class.parameters.migratable -ceq 'false' -and $class.parameters.fsType -ceq 'ext4' -and
        $class.reclaimPolicy -eq 'Retain' -and $class.volumeBindingMode -eq 'Immediate') "StorageClass/$StorageClass" 'expected retained encrypted Longhorn filesystem'
    foreach ($operation in @('node-stage', 'node-publish', 'node-expand')) {
        Assert-Storage ($class.parameters["csi.storage.k8s.io/$operation-secret-name"] -ceq $passphraseName -and
            $class.parameters["csi.storage.k8s.io/$operation-secret-namespace"] -ceq $management) "StorageClass/$StorageClass" "expected $operation Secret reference"
    }
    $binding = Require-Kube 'pvc' $Claim $management
    Assert-Storage ($binding.status.phase -eq 'Bound' -and $binding.spec.volumeName -and $binding.spec.storageClassName -eq $StorageClass -and
        $binding.spec.volumeMode -eq 'Filesystem' -and ($binding.spec.accessModes -join ',') -eq $AccessMode) "PVC/$Claim" "expected a bound $AccessMode filesystem claim"
    $pv = Require-Kube 'pv' $binding.spec.volumeName
    $csi = $pv.spec.csi
    Assert-Storage ($pv.status.phase -eq 'Bound' -and $pv.spec.persistentVolumeReclaimPolicy -eq 'Retain' -and
        $pv.spec.storageClassName -eq $StorageClass -and $pv.spec.volumeMode -eq 'Filesystem' -and
        ($pv.spec.accessModes -join ',') -eq $AccessMode -and $pv.spec.claimRef.name -eq $Claim -and
        $pv.spec.claimRef.namespace -eq $management -and $pv.spec.claimRef.uid -ceq $binding.metadata.uid -and
        $csi.driver -eq 'driver.longhorn.io' -and $csi.fsType -eq 'ext4' -and $csi.volumeHandle) "PV/$($pv.metadata.name)" 'expected tracked CSI binding, Retain and a Longhorn volume handle'
    foreach ($reference in @($csi.nodeStageSecretRef, $csi.nodePublishSecretRef, $csi.nodeExpandSecretRef)) {
        Assert-Storage ($reference.name -eq $passphraseName -and $reference.namespace -eq $management) "PV/$($pv.metadata.name)" 'expected node-side passphrase Secret references'
    }
    $volume = Require-Kube 'volumes.longhorn.io' $csi.volumeHandle $longhorn
    Assert-Storage ($volume.spec.encrypted -eq $true -and $volume.spec.accessMode -eq $LonghornMode -and !$volume.spec.migratable) "Longhorn Volume/$($csi.volumeHandle)" "expected regular encrypted $LonghornMode storage"
    return @{
        secretUID = $secret.metadata.uid
        storageClassUID = $class.metadata.uid
        claimUID = $binding.metadata.uid
        pvName = $pv.metadata.name
        pvUID = $pv.metadata.uid
        volumeHandle = $csi.volumeHandle
        volumeUID = $volume.metadata.uid
        capacity = $pv.spec.capacity.storage
    }
}

function Read-HistoryStorage {
    $binding = Read-LonghornStorage $historyStorageClass $historyClaim 'ReadWriteOnce' 'rwo'
    $identities = @{}
    foreach ($pair in $binding.GetEnumerator()) {
        $key = [string]$pair.Key
        if ($key -eq 'secretUID') { continue }
        $identities["history$($key.Substring(0, 1).ToUpperInvariant())$($key.Substring(1))"] = $pair.Value
    }
    return $identities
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
        @('configmap', $consoleKeyStateName, $management),
        @('secret', $variableKeySecretName, $management),
        @('storageclass', $storageClassName, ''), @('pvc', $claimName, $management), @('pvc', $traceName, $engine),
        @('storageclass', $historyStorageClass, ''), @('pvc', $historyClaim, $management),
        @('job', 'loomspan-history-bootstrap', $management),
        @('cronjob', 'loomspan-retention', $management),
        @('job', 'loomspan-storage-bootstrap', $management), @('configmap', 'loomspan-initial-config', $management),
        @('deployment', 'loomspan-storage-keepalive', $management), @('deployment', 'loomspan-cloud', $management),
        @('deployment', 'execution-engine', $engine)
    )) {
        if (Read-Kube @resource) {
            throw "Found $($resource[0])/$($resource[1]). Use Reconcile for a complete install, or inspect and recover the partial installation before provisioning."
        }
    }
    $volumes = Read-Kube 'pv'
    foreach ($volume in $volumes.items) {
        if ($volume.metadata.name -in @($traceName, 'loomspan-recovered-data', 'loomspan-recovered-history') -or
            $volume.spec.storageClassName -in @($storageClassName, $historyStorageClass) -or
            ($volume.spec.claimRef.namespace -eq $management -and $volume.spec.claimRef.name -in @($claimName, $historyClaim)) -or
            ($volume.spec.csi.volumeHandle -and $volume.spec.csi.volumeHandle -cin @($RecoveredVolume, $RecoveredHistoryVolume))) {
            throw "Found retained PV/$($volume.metadata.name). Recover its backing data before provisioning new storage."
        }
    }
}

$isRecovery = $Mode -eq 'Recover'
if (($isRecovery -and ([bool]$RecoveredHistoryVolume -eq [bool]$StartEmptyHistory)) -or
    (!$isRecovery -and ($RecoveredHistoryVolume -or $StartEmptyHistory))) {
    throw 'Recover requires exactly one of -RecoveredHistoryVolume or -StartEmptyHistory. Other modes accept neither.'
}
if ($Mode -eq 'Prepare') {
    Apply-Manifest (Render 'namespaces')
    Write-Output "Prepared namespaces $management and $engine in $Context."
    exit 0
}
if (!$Hostname -or !$Image -or !$EngineImage -or !$ClusterIssuer -or !$IngressTlsSecret -or !$PostgresSecret) {
    throw 'Hostname, Image, EngineImage, ClusterIssuer, IngressTlsSecret and PostgresSecret are required.'
}
$Hostname = $Hostname.ToLowerInvariant()
$ownedSecrets = @($passphraseName, 'loomspan-management-client-tls', 'loomspan-retention-server-tls',
    'loomspan-retention-worker-tls', $consoleSecretName, $variableKeySecretName)
if ($IngressTlsSecret -in $ownedSecrets -or $PostgresSecret -in ($ownedSecrets + $IngressTlsSecret)) {
    throw 'Postgres, ingress TLS, Console key, engine client TLS, retention TLS, variable key and volume passphrase must use distinct Secrets.'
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
Assert-CertificateIssuer
if ($Mode -ne 'Reconcile') {
    Apply-Manifest (Render 'namespaces')
    Assert-FreshStorage
}
Assert-EngineBoundary
Assert-SecretInputs
$null = Confirm-ConsoleKeys
$certificates = Render 'engine-certificates' @{ CLUSTER_ISSUER = "'$ClusterIssuer'" }
$null = Invoke-Kube @('apply', '--server-side', '--dry-run=server', '--field-manager=loomspan-installer', '-f', '-') $certificates
$retentionCertificates = Render 'retention-certificates' @{ CLUSTER_ISSUER = "'$ClusterIssuer'" }
$null = Invoke-Kube @('apply', '--server-side', '--dry-run=server', '--field-manager=loomspan-installer', '-f', '-') $retentionCertificates
$retention = Render 'retention' @{ IMAGE = "'$Image'" }
$null = Invoke-Kube @('apply', '--server-side', '--dry-run=server', '--field-manager=loomspan-installer', '-f', '-') $retention
if ($Mode -eq 'Reconcile') {
    $state = Require-Kube 'configmap' $stateName $management
    $storage = Read-LonghornStorage $storageClassName $claimName 'ReadWriteMany' 'rwx'
    $history = Read-HistoryStorage
    $endpoint = Read-TraceEndpoint $storage.volumeHandle
    $projection = Read-TraceProjection $endpoint $storage.capacity
    foreach ($pair in ($storage + $history + $endpoint + $projection).GetEnumerator()) {
        Assert-Storage ($state.immutable -and $state.data[$pair.Key] -ceq [string]$pair.Value -and $pair.Value) "ConfigMap/$stateName" "$($pair.Key) must match the installed resource"
    }
    Confirm-VariableKeySecret
} else {
    $recoveryBinding = ''
    $claimCapacity = $Capacity
    $historyBinding = ''
    $historyVolumeCapacity = $HistoryCapacity
    $historyOperation = '--initialize-history'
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
    if ($RecoveredHistoryVolume) {
        $restoredHistory = Require-Kube 'volumes.longhorn.io' $RecoveredHistoryVolume $longhorn
        $safeHistory = $restoredHistory.spec.encrypted -eq $true -and $restoredHistory.spec.accessMode -eq 'rwo' -and
            !$restoredHistory.spec.migratable -and $restoredHistory.status.state -eq 'detached' -and !$restoredHistory.status.restoreRequired
        Assert-Storage $safeHistory "Longhorn Volume/$RecoveredHistoryVolume" 'expected a fully restored, detached, unused encrypted RWO volume'
        $historyBytes = [long]$restoredHistory.spec.size
        if ($historyBytes -lt 1) { throw "Longhorn Volume/$RecoveredHistoryVolume has invalid capacity." }
        $historyVolumeCapacity = [string]$historyBytes
        $historyBinding = 'volumeName: loomspan-recovered-history'
        $historyOperation = '--check-history'
    }
    New-PassphraseSecret
    if ($isRecovery) {
        Create-Manifest (Render 'recovered-volume' @{ RECOVERED_VOLUME = "'$RecoveredVolume'"; CAPACITY = "'$claimCapacity'" })
    } else {
        New-VariableKeySecret ([Convert]::ToBase64String([Security.Cryptography.RandomNumberGenerator]::GetBytes(32)))
        Create-Manifest (New-ObjectDocument 'ConfigMap' 'loomspan-initial-config' $management @{ immutable = $true; data = @{ 'cloud.yaml' = $initialYaml } })
    }
    if ($RecoveredHistoryVolume) {
        Create-Manifest (Render 'history-recovered-volume' @{
            RECOVERED_VOLUME = "'$RecoveredHistoryVolume'"; CAPACITY = "'$historyVolumeCapacity'"
        })
    }
    Create-Manifest (Render 'history-storage' @{ CAPACITY = "'$historyVolumeCapacity'"; RECOVERY_BINDING = $historyBinding })
    $null = Invoke-Kube @('wait', '--for=jsonpath={.status.phase}=Bound', '--timeout=180s', "pvc/$historyClaim", '-n', $management)
    $history = Read-HistoryStorage
    Create-Manifest (Render 'history-bootstrap' @{ IMAGE = "'$Image'"; HISTORY_OPERATION = $historyOperation })
    try {
        $null = Invoke-Kube @('wait', '--for=condition=complete', '--timeout=320s', 'job/loomspan-history-bootstrap', '-n', $management)
    } catch {
        throw "Application history $historyOperation did not finish. Inspect job/loomspan-history-bootstrap and verify its volume and database before retrying."
    }
    Create-Manifest (Render 'storage' @{ CAPACITY = "'$claimCapacity'"; RECOVERY_BINDING = $recoveryBinding })
    $null = Invoke-Kube @('wait', '--for=jsonpath={.status.phase}=Bound', '--timeout=180s', "pvc/$claimName", '-n', $management)
    $storage = Read-LonghornStorage $storageClassName $claimName 'ReadWriteMany' 'rwx'
    Create-Manifest (Render 'storage-bootstrap' @{ IMAGE = "'$Image'"; RECOVERY = "$isRecovery".ToLowerInvariant() })
    try {
        $null = Invoke-Kube @('wait', '--for=condition=complete', '--timeout=320s', 'job/loomspan-storage-bootstrap', '-n', $management)
    } catch {
        if ($isRecovery) {
            throw 'Restored storage bootstrap did not finish. Verify restored config and the protected variable key copy before retrying.'
        }
        throw
    }
    if ($isRecovery) { Restore-VariableKeySecret }
    Apply-Manifest (Render 'storage-keepalive' @{ IMAGE = "'$Image'" })
    $null = Invoke-Kube @('rollout', 'status', 'deployment/loomspan-storage-keepalive', '-n', $management, '--timeout=180s')
    $endpoint = Read-TraceEndpoint $storage.volumeHandle
    Create-Manifest (Render 'trace-projection' @{ CAPACITY = "'$($storage.capacity)'"; SHARE_HOST = "'$($endpoint.shareHost)'"; SHARE_PATH = "'$($endpoint.sharePath)'" })
    $null = Invoke-Kube @('wait', '--for=jsonpath={.status.phase}=Bound', '--timeout=180s', "pvc/$traceName", '-n', $engine)
    $projection = Read-TraceProjection $endpoint $storage.capacity
    Create-Manifest (New-ObjectDocument 'ConfigMap' $stateName $management @{
        immutable = $true
        data = ($storage + $history + $endpoint + $projection)
    })
}

$policy = Read-MissionTimeoutPolicy
$mcpBudget = if ([uint64]$policy.publicNanoseconds -gt 210000000000) { $policy.public } else { '210s' }
$ingress = Render 'ingress' @{
    HOSTNAME = $Hostname
    INGRESS_TLS = "'$IngressTlsSecret'"
    PUBLIC_BUDGET = $policy.public
    MCP_BUDGET = $mcpBudget
    PUBLIC_NANOS = $policy.publicNanoseconds
}
$null = Invoke-Kube @('apply', '--server-side', '--dry-run=server', '--field-manager=loomspan-installer', '-f', '-') $ingress
if (Read-Kube 'configmap' 'loomspan-initial-config' $management) {
    $null = Invoke-Kube @('delete', 'configmap', 'loomspan-initial-config', '-n', $management, '--ignore-not-found')
}
$caItem = ''
if ($PostgresCaKey) { $caItem = "- {key: '$PostgresCaKey', path: ca.crt}" }
Apply-Manifest (Render 'identity')
Apply-Manifest (Render 'engine-network-policy')
Apply-Manifest $certificates
Apply-Manifest $retentionCertificates
Set-ConsoleKeys
Apply-Manifest (Render 'storage-keepalive' @{ IMAGE = "'$Image'" })

if ($Mode -eq 'Reconcile') {
    $backend = Read-Kube 'deployment' 'loomspan-cloud' $management
    $previousArguments = @($backend.spec.template.spec.containers | Where-Object name -CEQ 'cloud' | ForEach-Object args)
    $installed = @('--expect-mission-timeout', $policy.default, $policy.maximum)
    if (($previousArguments -join ',') -cne ($installed -join ',')) {
        Stop-Workload $engine 'execution-engine'
        Stop-Workload $management 'loomspan-cloud'
    }
}
Apply-Manifest (Render 'invoke-service' @{ PUBLIC_NANOS = $policy.publicNanoseconds })
Apply-Manifest $ingress
Remove-ObsoleteInvokeServices "loomspan-invoke-$($policy.publicNanoseconds)"
Apply-Manifest (Render 'engine' @{ ENGINE_IMAGE = "'$EngineImage'" })
Apply-Manifest (Render 'backend' @{
    IMAGE = "'$Image'"
    PUBLIC_ORIGIN = "https://$Hostname"
    POSTGRES_SECRET = "'$PostgresSecret'"
    POSTGRES_KEY = "'$PostgresPasswordKey'"
    POSTGRES_CA_ITEM = $caItem
    MISSION_DEFAULT = $policy.default
    MISSION_MAXIMUM = $policy.maximum
    PUBLIC_NANOS = $policy.publicNanoseconds
})
Apply-Manifest $retention
Write-Output "Applied Full Cloud in $Context for https://$Hostname. Data volume: $($storage.volumeHandle). History volume: $($history.historyVolumeHandle). Check certificate issuance, the engine snapshot probe and backend readiness."
