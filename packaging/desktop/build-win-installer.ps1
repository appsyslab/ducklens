param(
    [Parameter(Mandatory = $true)]
    [string]$Version,

    [Parameter(Mandatory = $true)]
    [string]$BinaryPath,

    [string]$OutputDir = "dist"
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path $BinaryPath)) {
    throw "Binary not found at $BinaryPath"
}

$iscc = Get-Command "ISCC.exe" -ErrorAction SilentlyContinue
if (-not $iscc) {
    throw "Inno Setup compiler (ISCC.exe) not found in PATH. Install Inno Setup 6+ first."
}

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$issPath = Join-Path $scriptDir "ducklens.iss"

New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null

& $iscc.Source `
    "/DAppVersion=$Version" `
    "/DBinaryPath=$BinaryPath" `
    "/O$OutputDir" `
    $issPath

Write-Host "Built DuckLens-$Version-windows-amd64-setup.exe in $OutputDir"
