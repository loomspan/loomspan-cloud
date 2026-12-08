#Requires -Version 7.4
[CmdletBinding()]
param(
    [string]$FrameworkSource,
    [switch]$VerifyConsoleTarget
)

$ErrorActionPreference = 'Stop'
$platform = Join-Path $PSScriptRoot '../platform'
$lock = Get-Content -Raw -LiteralPath (Join-Path $platform 'framework-inputs.lock') | ConvertFrom-Json
if ($lock.commit -cnotmatch '^[a-f0-9]{40}$') { throw 'The Framework lock must identify a full Git commit.' }
$build = [IO.Directory]::CreateTempSubdirectory('loomspan-engine-build-').FullName
$framework = Join-Path $build 'framework'
$repository = Join-Path $build 'repository'
$archive = Join-Path $build 'framework.tar'
$maven = @('--batch-mode', '--no-transfer-progress', '--no-snapshot-updates', "-Dmaven.repo.local=$repository")

function Invoke-Checked([string]$Program, [string[]]$Arguments) {
    & $Program @Arguments
    if ($LASTEXITCODE) { throw "$Program failed with exit $LASTEXITCODE." }
}

try {
    $null = New-Item -ItemType Directory -Path $framework, $repository
    if ($FrameworkSource) {
        $source = (Resolve-Path -LiteralPath $FrameworkSource).Path
    } else {
        $source = Join-Path $build 'framework.git'
        Invoke-Checked go @('-C', $platform, 'run', './internal/buildtool', 'framework-inputs', 'fetch', $source)
    }
    Invoke-Checked git @('--no-replace-objects', '-C', $source, 'archive', '--format=tar', "--output=$archive",
        $lock.commit, 'ai/scripts/install-jslt.ps1', 'third-party/jslt')
    Invoke-Checked tar @('-xf', $archive, '-C', $framework)
    [xml]$pom = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'pom.xml')
    $version = [string]$pom.project.properties.'loomspan.version'
    $starterHash = [string]$pom.project.properties.'loomspan.starter.sha256'
    Push-Location -LiteralPath $platform
    try {
        Invoke-Checked go @('run', './internal/buildtool', 'framework-inputs', 'materialize', '--source', $source)
        $platformVersion = Invoke-Checked go @('run', './internal/buildtool', 'framework-inputs', 'version')
        if ($platformVersion -cne $version) { throw 'The engine dependency version differs from the verified Framework fixtures.' }
    } finally { Pop-Location }
    Invoke-Checked pwsh @('-NoProfile', '-File', (Join-Path $framework 'ai/scripts/install-jslt.ps1'),
        '-BuildDirectory', (Join-Path $build 'jslt'), '-MavenRepository', $repository)
    $starterName = "loomspan-spring-boot-starter-$version.jar"
    Push-Location -LiteralPath $PSScriptRoot
    try {
        Invoke-Checked mvn ($maven + @('clean', 'verify'))
        if ($VerifyConsoleTarget) {
            Invoke-Checked mvn ($maven + @('-Dtest=ConsoleKnownRunSmokeIT', 'test'))
        }
    } finally { Pop-Location }
    $wrapper = Join-Path $PSScriptRoot 'target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar'
    $jar = [IO.Compression.ZipFile]::OpenRead($wrapper)
    try {
        $entries = @($jar.Entries | Where-Object { $_.FullName -like 'BOOT-INF/lib/loomspan-spring-boot-starter-*.jar' })
        if ($entries.Count -ne 1 -or $entries[0].Name -cne $starterName) {
            throw 'The wrapper must bundle exactly one starter with the locked version.'
        }
        $entry = $entries[0].Open()
        try {
            $embeddedHash = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($entry))
            if ($embeddedHash -ine $starterHash) { throw 'The embedded starter differs from the published Maven Central JAR.' }
        } finally { $entry.Dispose() }
    } finally { $jar.Dispose() }
    $proof = [ordered]@{
        frameworkCommit = $lock.commit
        frameworkVersion = $version
        starterSha256 = $starterHash.ToLowerInvariant()
        wrapperSha256 = (Get-FileHash -Algorithm SHA256 -LiteralPath $wrapper).Hash.ToLowerInvariant()
    } | ConvertTo-Json
    Set-Content -LiteralPath (Join-Path $PSScriptRoot 'target/pinned-framework.json') -Value $proof -Encoding utf8NoBOM
    Write-Output $proof
} finally {
    $resolved = (Resolve-Path -LiteralPath $build).Path
    $temp = (Resolve-Path -LiteralPath ([IO.Path]::GetTempPath())).Path
    if (![IO.Path]::GetDirectoryName($resolved).Equals($temp.TrimEnd([IO.Path]::DirectorySeparatorChar),
        [StringComparison]::OrdinalIgnoreCase) -or [IO.Path]::GetFileName($resolved) -notlike 'loomspan-engine-build-*') {
        throw "Unexpected temporary build directory: $resolved"
    }
    Remove-Item -LiteralPath $resolved -Recurse -Force
}
