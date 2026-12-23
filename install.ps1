# Installs khmer-font on Windows, for this user only. No administrator needed.
& {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue'
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

  $from = $env:KHMER_FONT_DOWNLOADS
  if (-not $from) { $from = 'https://github.com/MuyleangIng/khmer-font/releases/latest/download' }
  $cpu = $env:PROCESSOR_ARCHITEW6432
  if (-not $cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
  switch ($cpu) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { throw "khmer-font has no version for $cpu." }
  }
  $file = "khmer-font-windows-$arch.exe"
  $temp = Join-Path ([IO.Path]::GetTempPath()) ('khmer-font-' + [Guid]::NewGuid())
  New-Item -ItemType Directory $temp | Out-Null
  try {
    Write-Host 'Downloading khmer-font...'
    $program = Join-Path $temp 'khmer-font.exe'
    $list = Join-Path $temp 'checksums.txt'
    Invoke-WebRequest -UseBasicParsing "$from/$file" -OutFile $program
    Invoke-WebRequest -UseBasicParsing "$from/checksums.txt" -OutFile $list
    $want = Get-Content $list | ForEach-Object { $p = $_ -split '\s+'; if ($p[1] -eq $file) { $p[0] } }
    if (-not $want -or (Get-FileHash $program -Algorithm SHA256).Hash -ne $want) {
      throw 'The download is damaged. Nothing was installed.'
    }
    if ([Console]::IsInputRedirected -or [Console]::IsOutputRedirected) { & $program setup --keep } else { & $program setup }
    if ($LASTEXITCODE -ne 0) { throw 'khmer-font could not finish its setup.' }
  } finally {
    Remove-Item -Recurse -Force $temp -ErrorAction SilentlyContinue
  }
}
