# Requirements Document

## Introduction

Fitur uninstall untuk GHOX CLI tool yang memungkinkan pengguna menghapus aplikasi GHOX beserta file konfigurasi terkait dari sistem mereka. Fitur ini mendukung platform Linux, macOS, dan Windows dengan opsi untuk menghapus konfigurasi atau mempertahankannya.

## Glossary

- **GHOX**: GitHub Account Switcher & Universal Downloader CLI tool
- **Config Directory**: Direktori yang menyimpan konfigurasi GHOX (biasanya `~/.config/ghox` atau `%APPDATA%\ghox`)
- **Binary**: File executable GHOX yang terinstall di sistem
- **Install Directory**: Lokasi binary GHOX (`/usr/local/bin` untuk Linux/macOS, `%LOCALAPPDATA%\ghox` untuk Windows)

## Requirements

### Requirement 1

**User Story:** As a user, I want to uninstall GHOX from my system, so that I can cleanly remove the application when I no longer need it.

#### Acceptance Criteria

1. WHEN a user runs `ghox uninstall` THEN the System SHALL display a confirmation prompt before proceeding with uninstallation
2. WHEN a user confirms uninstallation THEN the System SHALL remove the GHOX binary from the install directory
3. WHEN a user runs `ghox uninstall --force` THEN the System SHALL skip the confirmation prompt and proceed with uninstallation
4. WHEN uninstallation completes successfully THEN the System SHALL display a success message with details of removed files

### Requirement 2

**User Story:** As a user, I want to optionally remove my configuration files during uninstall, so that I can choose whether to keep my settings for potential reinstallation.

#### Acceptance Criteria

1. WHEN a user runs `ghox uninstall` THEN the System SHALL prompt whether to remove configuration files
2. WHEN a user runs `ghox uninstall --purge` THEN the System SHALL remove both binary and configuration directory
3. WHEN a user runs `ghox uninstall --keep-config` THEN the System SHALL remove only the binary and preserve configuration files
4. WHEN configuration files are removed THEN the System SHALL display the path of removed configuration directory

### Requirement 3

**User Story:** As a user, I want the uninstall process to work on my operating system, so that I can remove GHOX regardless of my platform.

#### Acceptance Criteria

1. WHEN running on Linux or macOS THEN the System SHALL remove binary from `/usr/local/bin/ghox`
2. WHEN running on Windows THEN the System SHALL remove binary from `%LOCALAPPDATA%\ghox\ghox.exe`
3. WHEN running on Windows THEN the System SHALL remove the install directory from PATH environment variable
4. WHEN elevated permissions are required THEN the System SHALL inform the user and provide instructions for manual removal

### Requirement 4

**User Story:** As a user, I want to have an uninstall script available, so that I can uninstall GHOX even if the binary is corrupted or missing.

#### Acceptance Criteria

1. WHEN a user runs the uninstall shell script on Linux/macOS THEN the System SHALL remove GHOX binary and optionally config files
2. WHEN a user runs the uninstall PowerShell script on Windows THEN the System SHALL remove GHOX binary, directory, and PATH entry
3. WHEN the uninstall script runs THEN the System SHALL detect the current platform and use appropriate removal methods
4. WHEN files cannot be removed due to permissions THEN the System SHALL display clear error messages with remediation steps

### Requirement 5

**User Story:** As a user, I want to see what will be removed before uninstalling, so that I can verify the uninstall will not affect other files.

#### Acceptance Criteria

1. WHEN a user runs `ghox uninstall --dry-run` THEN the System SHALL display all files and directories that would be removed without actually removing them
2. WHEN displaying removal preview THEN the System SHALL show binary path, config directory path, and any PATH modifications
3. WHEN dry-run completes THEN the System SHALL not modify any files or system settings
