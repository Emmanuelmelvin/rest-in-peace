# Installs the rip CLI (RIP BASIC) on Windows.
#
#   irm https://raw.githubusercontent.com/Emmanuelmelvin/rest-in-peace/main/install.ps1 | iex
#
# Settings, as environment variables:
#   RIP_VERSION          a release tag such as v0.1.0 (default: the latest release)
#   RIP_INSTALL_DIR      where to put rip.exe (default: %LOCALAPPDATA%\Programs\rip)
#   RIP_NO_MODIFY_PATH   set to 1 to leave your user PATH alone
#   RIP_BASE_URL         where to download from (default: GitHub releases)
#
# It downloads rip_windows_<arch>.zip and checksums.txt from the release,
# checks the SHA-256, installs rip.exe and adds its folder to your user PATH.

& {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue'  # Invoke-WebRequest is far slower with the progress bar
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

  $repo = 'Emmanuelmelvin/rest-in-peace'
  $goMinMinor = 26
  $version = if ($env:RIP_VERSION) { $env:RIP_VERSION } else { 'latest' }
  $installDir = if ($env:RIP_INSTALL_DIR) { $env:RIP_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\rip' }

  if ($env:RIP_BASE_URL) {
    $baseUrl = $env:RIP_BASE_URL.TrimEnd('/')
  } elseif ($version -eq 'latest') {
    $baseUrl = "https://github.com/$repo/releases/latest/download"
  } else {
    $baseUrl = "https://github.com/$repo/releases/download/$version"
  }

  # A 32-bit PowerShell on 64-bit Windows reports x86; the real CPU is in PROCESSOR_ARCHITEW6432.
  $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
  switch ($cpu) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { throw "?INSTALL ERROR - unsupported CPU $cpu; install with: go install github.com/$repo/cmd/rip@latest" }
  }

  $archive = "rip_windows_$arch.zip"
  $tmp = Join-Path ([IO.Path]::GetTempPath()) ("rip-install-" + [Guid]::NewGuid().ToString('N'))
  New-Item -ItemType Directory -Path $tmp | Out-Null
  try {
    Write-Host "Downloading $archive ($version)..."
    $zip = Join-Path $tmp $archive
    $sums = Join-Path $tmp 'checksums.txt'
    try {
      Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/$archive" -OutFile $zip
      Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/checksums.txt" -OutFile $sums
    } catch {
      throw "?INSTALL ERROR - could not download from ${baseUrl}: $($_.Exception.Message)"
    }

    $line = Get-Content $sums | Where-Object { ($_ -split '\s+')[1] -eq $archive } | Select-Object -First 1
    if (-not $line) { throw "?INSTALL ERROR - $archive is not listed in checksums.txt" }
    $want = ($line -split '\s+')[0].ToLowerInvariant()
    $got = (Get-FileHash -Algorithm SHA256 -Path $zip).Hash.ToLowerInvariant()
    if ($want -ne $got) { throw "?INSTALL ERROR - checksum mismatch for $archive (expected $want, got $got)" }

    Expand-Archive -Path $zip -DestinationPath (Join-Path $tmp 'out') -Force
    New-Item -ItemType Directory -Force -Path $installDir | Out-Null
    $target = Join-Path $installDir 'rip.exe'
    # Windows can't overwrite a running .exe, but it can rename one. Move the
    # old binary aside so an open `rip dev` or `rip lsp` doesn't block the update.
    # .NET file calls rather than Move-Item and Copy-Item: Windows PowerShell's
    # cmdlets fail on 8.3 short paths such as C:\Users\JOHNDO~1.
    $old = Join-Path $installDir 'rip.exe.old'
    if ([IO.File]::Exists($target)) {
      # A rip.exe.old left by an update while rip was running may still be in use.
      try { [IO.File]::Delete($old) } catch { }
      if ([IO.File]::Exists($old)) { $old = Join-Path $installDir ("rip.exe.old-" + [Guid]::NewGuid().ToString('N')) }
      [IO.File]::Move($target, $old)
    }
    [IO.File]::Copy((Join-Path $tmp 'out\rip.exe'), $target, $true)
    # Removing the old binary fails while it is still running; the next update cleans it up.
    Get-ChildItem -LiteralPath $installDir -Filter 'rip.exe.old*' | ForEach-Object { try { [IO.File]::Delete($_.FullName) } catch { } }
  } finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
  }

  Write-Host "Installed $(& $target version) to $target"

  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  $entries = @($userPath -split ';' | Where-Object { $_ })
  if ($entries -notcontains $installDir) {
    if ($env:RIP_NO_MODIFY_PATH -eq '1') {
      Write-Host ""
      Write-Host "$installDir is not on your PATH. Add it to use rip from any terminal."
    } else {
      [Environment]::SetEnvironmentVariable('Path', (($entries + $installDir) -join ';'), 'User')
      Write-Host "Added $installDir to your user PATH. Open a new terminal to use rip."
    }
  }
  if (($env:Path -split ';') -notcontains $installDir) { $env:Path = "$env:Path;$installDir" }

  # rip writes Go and calls the Go toolchain, so it needs Go to compile.
  Write-Host ""
  $go = Get-Command go -ErrorAction SilentlyContinue
  if ($go) {
    $goVersion = (& go env GOVERSION 2>$null)
    if ($goVersion -match '^go1\.(\d+)' -and [int]$Matches[1] -lt $goMinMinor) {
      Write-Host "Warning: rip needs Go 1.$goMinMinor or newer to compile, and you have $goVersion." -ForegroundColor Yellow
      Write-Host "Update it from https://go.dev/dl/ or with: winget upgrade GoLang.Go"
    } else {
      Write-Host "Next:  rip new shop; cd shop; rip dev"
    }
  } else {
    Write-Host "Warning: Go is not installed. rip needs Go 1.$goMinMinor+ to compile your programs" -ForegroundColor Yellow
    Write-Host "(the binaries it builds don't). Install it from https://go.dev/dl/ or with: winget install GoLang.Go"
  }
  Write-Host ""
  Write-Host "READY."
}
