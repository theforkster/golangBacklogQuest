# Regenerates THIRD_PARTY_NOTICES.txt from the modules the exe is built from.
# Run from the repo root after changing dependencies: powershell -File tools\gen-notices.ps1
$ErrorActionPreference = 'Stop'
$mods = go list -deps -f '{{with .Module}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}' ./cmd/launcher |
  Where-Object { $_ -and -not $_.StartsWith('github.com/theforkster') } | Sort-Object -Unique
$out = New-Object System.Text.StringBuilder
[void]$out.AppendLine("THIRD-PARTY NOTICES")
[void]$out.AppendLine("Random Game Launcher and Backlog Manager includes the following open-source software.")
[void]$out.AppendLine("")
foreach ($m in $mods) {
  $path, $ver, $dir = $m.Split('|')
  $lic = Get-ChildItem $dir -File -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '^(LICEN[SC]E|COPYING)' } | Select-Object -First 1
  [void]$out.AppendLine(('=' * 78))
  [void]$out.AppendLine("$path $ver")
  [void]$out.AppendLine(('=' * 78))
  if ($lic) { [void]$out.AppendLine((Get-Content $lic.FullName -Raw).TrimEnd()) } else { [void]$out.AppendLine("(no licence file found in module)") }
  [void]$out.AppendLine("")
}
Set-Content -Path THIRD_PARTY_NOTICES.txt -Value $out.ToString() -Encoding utf8
Write-Host ("Wrote THIRD_PARTY_NOTICES.txt for {0} modules" -f $mods.Count)
