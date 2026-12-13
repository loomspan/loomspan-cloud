# Trust the existing public server certificate for the current Windows user.
[CmdletBinding(SupportsShouldProcess)]
param([ValidateNotNullOrEmpty()][string]$Distribution = 'Ubuntu')

$ErrorActionPreference = 'Stop'
$pem = wsl.exe -d $Distribution --exec cat /usr/local/share/ca-certificates/loomspan-dev-https.crt
if ($LASTEXITCODE -ne 0) { throw "Check the WSL distribution name and run local-certificates.sh in $Distribution first." }
$der = [Convert]::FromBase64String(($pem | Where-Object { $_ -notmatch '^-----' }) -join '')
$cert = [System.Security.Cryptography.X509Certificates.X509Certificate2]::new($der)
$constraints = $cert.Extensions['2.5.29.19']
if (!$constraints -or $constraints.CertificateAuthority -or $cert.Subject -ne 'CN=cloud.loomspan.localhost' -or $cert.Issuer -ne $cert.Subject) {
    throw 'Expected the self-signed Loomspan development server certificate.'
}
$store = [System.Security.Cryptography.X509Certificates.X509Store]::new('Root','CurrentUser')
$store.Open('ReadOnly')
try { $trusted = $store.Certificates.Contains($cert) } finally { $store.Close() }
if (!$trusted) {
    if (!$PSCmdlet.ShouldProcess($cert.Thumbprint, 'Trust the local HTTPS certificate for the current Windows user')) { return }
    Write-Host "Windows will ask to trust $($cert.Subject). Check thumbprint $($cert.Thumbprint)."
    $store.Open('ReadWrite')
    try { $store.Add($cert) } finally { $store.Close() }
}
Write-Host "Windows trusts the development certificate through $($cert.NotAfter)."
