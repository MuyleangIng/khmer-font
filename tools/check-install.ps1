# Installs from dist/, changes the font, updates, and uninstalls. Changes this user's real
# settings, so use it only on a test machine.
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true') { throw 'Only for test machines.' }
Set-Location (Join-Path $PSScriptRoot '..')
$server = Start-Process python -ArgumentList '-m http.server 8479 --bind 127.0.0.1 --directory dist' -PassThru -WindowStyle Hidden
function Check($ok, $what) { if (-not $ok) { throw "FAILED: $what" }; Write-Host "ok: $what" }
try {
  $env:KHMER_FONT_DOWNLOADS = 'http://127.0.0.1:8479'
  foreach ($try in 1..60) { # slow computers need a moment
    try { Invoke-WebRequest -UseBasicParsing "$env:KHMER_FONT_DOWNLOADS/checksums.txt" | Out-Null; break } catch { Start-Sleep 1 }
  }
  $before = [Environment]::GetEnvironmentVariable('Path', 'User')
  Get-Content -Raw install.ps1 | Invoke-Expression
  $kf = Join-Path $env:LOCALAPPDATA 'khmer-font\bin\khmer-font.exe'
  $addOn = Join-Path $env:LOCALAPPDATA 'Microsoft\Windows Terminal\Fragments\khmer-font\khmer-font.json'
  $fonts = 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\Fonts'
  Check (Test-Path $kf) 'program installed'
  Check (Test-Path (Get-ItemProperty $fonts).'Khmer Cells (TrueType)') 'font installed'
  & $kf font Battambang; Check ($LASTEXITCODE -eq 0) 'font from Google'
  & $kf size large; Check ($LASTEXITCODE -eq 0) 'size'
  & $kf on; Check ((Get-Content -Raw $addOn) -match 'powershell.exe') 'Windows Terminal add-on'
  Check ((& $kf update | Out-String) -match 'newest') 'update'
  & $kf uninstall --yes; Check ($LASTEXITCODE -eq 0) 'uninstall'
  Check (-not (Test-Path (Split-Path (Split-Path $kf)))) 'program removed'
  Check (-not (Test-Path $addOn)) 'add-on removed'
  Check (-not (Get-ItemProperty $fonts).'Khmer Cells (TrueType)') 'font removed'
  Check ([Environment]::GetEnvironmentVariable('Path', 'User') -eq $before) 'PATH restored'
} finally {
  Stop-Process $server -ErrorAction SilentlyContinue
}
