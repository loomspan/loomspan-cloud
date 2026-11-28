[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [string] $FrameworkSource
)

$ErrorActionPreference = 'Stop'
$source = (Resolve-Path -LiteralPath $FrameworkSource).Path
$module = Split-Path -Parent $PSScriptRoot
$web = Join-Path $module 'web'
$executable = if ($IsWindows) { 'build/loomspan-console.exe' } else { 'build/loomspan-console' }
$lock = Get-Content -Raw -LiteralPath (Join-Path $module 'framework-inputs.lock') | ConvertFrom-Json
if ($lock.commit -cnotmatch '^[0-9a-f]{40}$') {
    throw 'framework-inputs.lock must identify a full Framework commit'
}
if (!(Test-Path -LiteralPath (Join-Path $module $executable)) -or
    !(Test-Path -LiteralPath (Join-Path $web 'node_modules/@playwright/test/cli.js'))) {
    throw 'Build Console and install the locked Playwright Chromium before running the Framework smoke'
}

$root = [IO.Directory]::CreateTempSubdirectory('loomspan-framework-browser-').FullName
$previousWeb = $env:LOOMSPAN_CONSOLE_SMOKE_WEB
try {
    $archive = Join-Path $root 'framework.tar'
    git --no-replace-objects -C $source archive --format=tar --output=$archive $lock.commit -- pom.xml .mvn src loomspan-console-fixtures
    if ($LASTEXITCODE) { throw "Could not archive Framework commit $($lock.commit)" }
    tar -xf $archive -C $root
    if ($LASTEXITCODE) { throw 'Could not extract the pinned Framework source' }
    $javaTest = 'src/test/java/ai/loomspan/internal/observability/web/ConsoleKnownRunSmokeTest.java'
    Copy-Item -LiteralPath (Join-Path $web 'e2e/fixtures/framework/ConsoleKnownRunSmokeTest.java') -Destination (Join-Path $root $javaTest)
    $env:LOOMSPAN_CONSOLE_SMOKE_WEB = $web
    Push-Location -LiteralPath $root
    try {
        mvn --batch-mode '-Dtest=ConsoleKnownRunSmokeTest' test
        if ($LASTEXITCODE) { throw "Pinned Framework smoke failed with Maven exit code $LASTEXITCODE" }
    }
    finally {
        Pop-Location
    }
}
finally {
    $env:LOOMSPAN_CONSOLE_SMOKE_WEB = $previousWeb
    [IO.Directory]::Delete($root, $true)
}
