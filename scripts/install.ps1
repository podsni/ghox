# GHOX Installer Script for Windows
# Usage: iwr -useb https://raw.githubusercontent.com/podsni/ghox/main/scripts/install.ps1 | iex
# Options: $env:GHOX_VERSION (e.g. "v0.2.0"), $env:GHOX_INSTALL_DIR (default %LOCALAPPDATA%\ghox)

$ErrorActionPreference = "Stop"
# Invoke-WebRequest is very slow with the progress bar on Windows PowerShell 5.1
$ProgressPreference = "SilentlyContinue"
# Windows PowerShell 5.1 may default to TLS 1.0, which GitHub rejects
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
} catch { }

$Repo = "podsni/ghox"
$BinaryName = "ghox.exe"
$InstallDir = if ($env:GHOX_INSTALL_DIR) { $env:GHOX_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "ghox" }

function Write-Banner {
    Write-Host @"
 ██████╗ ██╗  ██╗ ██████╗ ██╗  ██╗
██╔════╝ ██║  ██║██╔═══██╗╚██╗██╔╝
██║  ███╗███████║██║   ██║ ╚███╔╝ 
██║   ██║██╔══██║██║   ██║ ██╔██╗ 
╚██████╔╝██║  ██║╚██████╔╝██╔╝ ██╗
 ╚═════╝ ╚═╝  ╚═╝ ╚═════╝ ╚═╝  ╚═╝
"@ -ForegroundColor Cyan
    Write-Host "GitHub Account Switcher & Universal Downloader" -ForegroundColor White
    Write-Host ""
}

function Write-Info {
    param([string]$Message)
    Write-Host "[INFO] " -ForegroundColor Blue -NoNewline
    Write-Host $Message
}

function Write-Success {
    param([string]$Message)
    Write-Host "[SUCCESS] " -ForegroundColor Green -NoNewline
    Write-Host $Message
}

function Write-Warn {
    param([string]$Message)
    Write-Host "[WARN] " -ForegroundColor Yellow -NoNewline
    Write-Host $Message
}

function Write-ErrorMsg {
    param([string]$Message)
    Write-Host "[ERROR] " -ForegroundColor Red -NoNewline
    Write-Host $Message
    # throw instead of exit: this script usually runs via "iex", where exit
    # would close the user's PowerShell window
    throw $Message
}

function Get-Architecture {
    # A 32-bit/emulated PowerShell reports the native architecture here
    $arch = $env:PROCESSOR_ARCHITEW6432
    if (-not $arch) { $arch = $env:PROCESSOR_ARCHITECTURE }
    switch ($arch) {
        "AMD64" { return "amd64" }
        "ARM64" { return "arm64" }
        default { Write-ErrorMsg "Unsupported architecture: $arch" }
    }
}

function Get-LatestVersion {
    try {
        $response = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest"
        return $response.tag_name
    }
    catch {
        Write-ErrorMsg "Failed to get latest version: $_"
    }
}

function Install-Ghox {
    param(
        [string]$Version,
        [string]$Arch
    )
    
    $filename = "ghox-windows-$Arch.zip"
    $url = "https://github.com/$Repo/releases/download/$Version/$filename"
    
    Write-Info "Downloading $filename..."
    
    $tempDir = New-Item -ItemType Directory -Path (Join-Path $env:TEMP "ghox-install-$(Get-Random)")
    $zipPath = Join-Path $tempDir $filename
    
    try {
        Invoke-WebRequest -Uri $url -OutFile $zipPath -UseBasicParsing

        # Verify the archive against the release checksums
        $checksumsPath = Join-Path $tempDir "checksums.txt"
        $checksumsUrl = "https://github.com/$Repo/releases/download/$Version/checksums.txt"
        $haveChecksums = $true
        try {
            Invoke-WebRequest -Uri $checksumsUrl -OutFile $checksumsPath -UseBasicParsing
        }
        catch {
            $haveChecksums = $false
            Write-Warn "No checksums.txt published for $Version; skipping verification"
        }
        if ($haveChecksums) {
            $expected = $null
            foreach ($line in Get-Content $checksumsPath) {
                $parts = $line.Trim() -split '\s+'
                if ($parts.Count -ge 2 -and $parts[1].TrimStart('*') -eq $filename) {
                    $expected = $parts[0].ToLower()
                    break
                }
            }
            if (-not $expected) {
                Write-ErrorMsg "checksums.txt has no entry for $filename"
            }
            $actual = (Get-FileHash -Path $zipPath -Algorithm SHA256).Hash.ToLower()
            if ($actual -ne $expected) {
                Write-ErrorMsg "Checksum mismatch for $filename (expected $expected, got $actual)"
            }
            Write-Success "Checksum verified"
        }

        Write-Info "Extracting..."
        Expand-Archive -Path $zipPath -DestinationPath $tempDir -Force
        
        # Release zips hold ghox.exe at the top level (scripts/build-release.sh)
        $binary = Join-Path $tempDir "ghox.exe"
        
        if (-not (Test-Path $binary)) {
            Write-ErrorMsg "Binary 'ghox.exe' not found after extraction"
        }
        
        Write-Info "Installing to $InstallDir..."
        
        if (-not (Test-Path $InstallDir)) {
            New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
        }
        
        $destPath = Join-Path $InstallDir $BinaryName
        try {
            Copy-Item -Path $binary -Destination $destPath -Force
        }
        catch {
            Write-ErrorMsg "Could not write $destPath. Close any running ghox and try again. ($_)"
        }

        # Add to the user PATH if not already there (exact entry match)
        $currentPath = [Environment]::GetEnvironmentVariable("Path", "User")
        $entries = @()
        if ($currentPath) { $entries = $currentPath -split ';' | Where-Object { $_ -ne '' } }
        $already = $entries | Where-Object { $_.TrimEnd('\') -ieq $InstallDir.TrimEnd('\') }
        if (-not $already) {
            Write-Info "Adding $InstallDir to your user PATH..."
            $newPath = (@($entries) + $InstallDir) -join ';'
            [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
            $env:Path = "$env:Path;$InstallDir"
        }
    }
    finally {
        Remove-Item -Path $tempDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

function Test-Installation {
    $ghoxPath = Join-Path $InstallDir $BinaryName
    if (Test-Path $ghoxPath) {
        Write-Success "GHOX installed successfully!"
        try { Write-Info ("Installed version: " + (& $ghoxPath --version)) } catch { }
        Write-Host ""
        Write-Host "  Location: $ghoxPath" -ForegroundColor White
        Write-Host ""
        Write-Host "Please restart your terminal to use 'ghox' command." -ForegroundColor Yellow
        Write-Host "Or run: " -NoNewline
        Write-Host "$ghoxPath --help" -ForegroundColor Cyan
        Write-Host ""
        Write-Host "To update GHOX later, run: ghox update" -ForegroundColor Green
    }
    else {
        Write-Warn "Installation completed but binary not found at expected location"
    }
}

function Main {
    param([string]$Version)
    
    Write-Banner
    
    $arch = Get-Architecture
    Write-Info "Detected Architecture: $arch"
    
    if (-not $Version) {
        $Version = Get-LatestVersion
    }
    
    if (-not $Version) {
        Write-ErrorMsg "Could not determine latest version"
    }
    if (-not $Version.StartsWith("v")) { $Version = "v$Version" }
    
    Write-Info "Installing GHOX $Version..."
    
    Install-Ghox -Version $Version -Arch $arch
    Test-Installation
}

# Run main. Pin a version with an argument or $env:GHOX_VERSION:
#   $env:GHOX_VERSION = "v0.2.0"; iwr -useb .../install.ps1 | iex
$requested = if ($args.Count -gt 0 -and $args[0]) { $args[0] } else { $env:GHOX_VERSION }
Main -Version $requested
