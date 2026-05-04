<#
.SYNOPSIS
    Install jsi-topdir on Windows.

.DESCRIPTION
    Downloads the latest jsi-topdir release from GitHub, verifies its SHA256,
    and installs it to %LOCALAPPDATA%\Programs\jsi-topdir\.

.EXAMPLE
    irm https://raw.githubusercontent.com/sdejongh/jsi-topdir/master/install.ps1 | iex

.NOTES
    Environment overrides:
      $env:JSI_VERSION = 'v1.0.0'           # pin a specific release (default: latest)
      $env:JSI_INSTALL_DIR = 'C:\path'      # custom install location
#>

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$Repo       = 'sdejongh/jsi-topdir'
$InstallDir = if ($env:JSI_INSTALL_DIR) { $env:JSI_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\jsi-topdir' }
$Version    = if ($env:JSI_VERSION)     { $env:JSI_VERSION }     else { 'latest' }

# Detect arch
$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { 'amd64' }
    default { throw "Unsupported architecture: $($env:PROCESSOR_ARCHITECTURE)" }
}

$Asset = "jsi-topdir-windows-$arch.exe"

if ($Version -eq 'latest') {
    $BaseUrl = "https://github.com/$Repo/releases/latest/download"
} else {
    $BaseUrl = "https://github.com/$Repo/releases/download/$Version"
}
$AssetUrl     = "$BaseUrl/$Asset"
$ChecksumsUrl = "$BaseUrl/checksums.txt"

$Tmp = New-Item -ItemType Directory -Path (Join-Path $env:TEMP "jsi-install-$([System.Guid]::NewGuid())")
try {
    $AssetPath     = Join-Path $Tmp $Asset
    $ChecksumsPath = Join-Path $Tmp 'checksums.txt'

    Write-Host ">>> Downloading $Asset ($Version)"
    Invoke-WebRequest -Uri $AssetUrl     -OutFile $AssetPath     -UseBasicParsing
    Invoke-WebRequest -Uri $ChecksumsUrl -OutFile $ChecksumsPath -UseBasicParsing

    Write-Host ">>> Verifying SHA256"
    $Expected = (Get-Content $ChecksumsPath |
                 Where-Object { $_ -match "\s$([regex]::Escape($Asset))$" } |
                 ForEach-Object { ($_ -split '\s+')[0] } |
                 Select-Object -First 1)
    if (-not $Expected) { throw "no checksum entry for $Asset in checksums.txt" }
    $Actual = (Get-FileHash -Algorithm SHA256 -Path $AssetPath).Hash.ToLower()
    if ($Actual -ne $Expected.ToLower()) {
        throw "checksum mismatch (expected $Expected, got $Actual)"
    }

    if (-not (Test-Path $InstallDir)) {
        New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    }
    $Dest = Join-Path $InstallDir 'jsi-topdir.exe'
    Move-Item -Force -LiteralPath $AssetPath -Destination $Dest
    Write-Host ">>> Installed: $Dest"

    & $Dest --version

    # Suggest PATH update if needed
    $UserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (-not $UserPath -or ($UserPath -split ';' -notcontains $InstallDir)) {
        Write-Host ""
        Write-Host "Note: $InstallDir is not in your user PATH." -ForegroundColor Yellow
        Write-Host "Run this in PowerShell to add it (then restart your shell):"
        Write-Host ""
        Write-Host "  [Environment]::SetEnvironmentVariable('Path', `"$InstallDir;`" + [Environment]::GetEnvironmentVariable('Path','User'), 'User')"
        Write-Host ""
    }
} finally {
    Remove-Item -Recurse -Force -LiteralPath $Tmp -ErrorAction SilentlyContinue
}
