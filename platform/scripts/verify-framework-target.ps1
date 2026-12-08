[CmdletBinding()]
param(
    [string] $FrameworkSource
)

$ErrorActionPreference = 'Stop'
$module = Split-Path -Parent $PSScriptRoot
$web = Join-Path $module 'web'
$executable = if ($IsWindows) { 'build/loomspan-console.exe' } else { 'build/loomspan-console' }
if (!(Test-Path -LiteralPath (Join-Path $module $executable)) -or
    !(Test-Path -LiteralPath (Join-Path $web 'node_modules/@playwright/test/cli.js'))) {
    throw 'Build Console and install the locked Playwright Chromium before running the Framework smoke'
}

$previousWeb = $env:LOOMSPAN_CONSOLE_SMOKE_WEB
try {
    $env:LOOMSPAN_CONSOLE_SMOKE_WEB = $web
    & (Join-Path $module '../execution-engine/build-pinned.ps1') -FrameworkSource $FrameworkSource -VerifyConsoleTarget
} finally {
    $env:LOOMSPAN_CONSOLE_SMOKE_WEB = $previousWeb
}
