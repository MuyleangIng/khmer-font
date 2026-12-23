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
  # Some networks cannot reach every GitHub server. curl.exe leaves a silent one quickly.
  function Get-File($address, $path) {
    if (Get-Command curl.exe -ErrorAction SilentlyContinue) {
      curl.exe -fsSL --connect-timeout 5 --retry 5 $address -o $path
      if ($LASTEXITCODE -eq 0) { return }
    }
    Invoke-WebRequest -UseBasicParsing $address -OutFile $path
  }
  $file = "khmer-font-windows-$arch.exe"
  $temp = Join-Path ([IO.Path]::GetTempPath()) ('khmer-font-' + [Guid]::NewGuid())
  New-Item -ItemType Directory $temp | Out-Null
  try {
    Write-Host 'Downloading khmer-font (about 10 MB)...'
    $program = Join-Path $temp 'khmer-font.exe'
    $list = Join-Path $temp 'checksums.txt'
    Get-File "$from/$file" $program
    Get-File "$from/checksums.txt" $list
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
