# Builds launcher.exe and the installer: dist\RandomSteamLauncher-Setup.exe
# Needs Inno Setup 6 (winget install JRSoftware.InnoSetup).
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
Set-Location $root

$version = (Get-Content cmd/launcher/versioninfo.json -Raw | ConvertFrom-Json).StringFileInfo.ProductVersion

$iscc = @(
  (Get-Command iscc -ErrorAction SilentlyContinue).Source,
  "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe",
  "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
  "$env:ProgramFiles\Inno Setup 6\ISCC.exe"
) | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
if (-not $iscc) { throw 'Inno Setup 6 not found. Install it with: winget install JRSoftware.InnoSetup' }

go build -trimpath -ldflags "-H=windowsgui -s -w" -o launcher.exe ./cmd/launcher
if ($LASTEXITCODE -ne 0) { throw 'go build failed' }

& $iscc "/DAppVersion=$version" installer\RandomSteamLauncher.iss
if ($LASTEXITCODE -ne 0) { throw 'ISCC failed' }
Write-Host "Built dist\RandomSteamLauncher-Setup.exe ($version)"
