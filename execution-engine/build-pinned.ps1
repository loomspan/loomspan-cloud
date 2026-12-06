#Requires -Version 7.4
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$FrameworkSource
)

$ErrorActionPreference = 'Stop'
$source = (Resolve-Path -LiteralPath $FrameworkSource).Path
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
    Invoke-Checked git @('--no-replace-objects', '-C', $source, 'archive', '--format=tar', "--output=$archive",
        $lock.commit, 'pom.xml', '.mvn', 'src', 'ai/scripts/install-jslt.ps1', 'third-party/jslt')
    Invoke-Checked tar @('-xf', $archive, '-C', $framework)
    $pomPath = Join-Path $framework 'pom.xml'
    if ((Get-FileHash -Algorithm SHA256 -LiteralPath $pomPath).Hash -ine $lock.files.'pom.xml') {
        throw 'The pinned Framework POM differs from the input lock.'
    }
    [xml]$pom = Get-Content -Raw -LiteralPath $pomPath
    $version = [string]$pom.project.version
    if ($version -cnotmatch '^[a-zA-Z0-9][a-zA-Z0-9.-]+$' -or $pom.project.artifactId -cne 'loomspan-spring-boot-starter') {
        throw 'The locked Framework root POM must declare the starter and a literal version.'
    }
    Push-Location -LiteralPath $platform
    try {
        Invoke-Checked go @('run', './internal/buildtool', 'framework-inputs', 'materialize', '--source', $source)
        $platformVersion = Invoke-Checked go @('run', './internal/buildtool', 'framework-inputs', 'version')
        if ($platformVersion -cne $version) { throw 'The verified Framework compatibility version differs from the pinned starter POM.' }
    } finally { Pop-Location }

    Invoke-Checked pwsh @('-NoProfile', '-File', (Join-Path $framework 'ai/scripts/install-jslt.ps1'),
        '-BuildDirectory', (Join-Path $build 'jslt'), '-MavenRepository', $repository)
    Push-Location -LiteralPath $framework
    try {
        Invoke-Checked mvn ($maven + @('-Dmaven.test.skip=true', 'clean', 'install'))
    } finally { Pop-Location }
    $starterName = "loomspan-spring-boot-starter-$version.jar"
    $starter = Join-Path $repository "ai/loomspan/loomspan-spring-boot-starter/$version/$starterName"
    $starterHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $starter).Hash
    Push-Location -LiteralPath $PSScriptRoot
    try {
        Invoke-Checked mvn ($maven + @("-Dloomspan.version=$version", 'clean', 'verify'))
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
            if ($embeddedHash -cne $starterHash) { throw 'The embedded starter does not match the pinned build.' }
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
