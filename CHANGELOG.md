# Changelog

All notable changes to GHOX (formerly GHEX) will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-12

### Windows & Linux
- Release archives for Linux, macOS and Windows (amd64 + arm64) with `checksums.txt`, built by one script (`scripts/build-release.sh`) shared by both release workflows; CI now tests on Linux, Windows and macOS
- Windows: ANSI colors/spinner enabled in cmd.exe and Windows PowerShell; self-update stages the new `.exe` and swaps it via rename (old binary cleaned up on next start); `ghox uninstall` can remove the running `.exe` and its user PATH entry
- Windows: SSH private key ACL restricted with `icacls` (OpenSSH ignores chmod); `IdentityFile` paths written with forward slashes
- Git credential helper points at the exact `.git-credentials` file ghox writes (`store --file`), so HOME vs USERPROFILE differences no longer break token auth
- Installers: checksum verification in `install.ps1`, no `exit` that closes the PowerShell window, TLS 1.2 on Windows PowerShell 5.1, ARM64 detection under emulation, exact PATH entry matching; `install.sh` fails on HTTP errors and falls back to `~/.local/bin` without sudo; `uninstall.ps1` no longer crashes on its final message
- Project moved to `github.com/podsni/ghox`

### Renamed
- Project, module, binary and release assets renamed from `ghex` to `ghox`. Config now lives in `~/.config/ghox` (existing `ghe` / `github-switch` configs are migrated automatically). Self-update still accepts legacy `ghex-*` release assets.

### Security
- Config (with tokens) is written atomically with 0600/0700 permissions; tokens are no longer passed to `curl` on the command line (native HTTP client)
- Self-update now requires a matching checksum when `checksums.txt` is published; binary replacement is atomic
- SSH: `StrictHostKeyChecking=accept-new` instead of `no`; only real private keys are chmod-ed; key import/generate never overwrites or truncates an existing key
- Downloads sanitize file names (no path traversal) and write via temp file + rename

### Fixed
- GitLab subgroup remotes, Codeberg/Gitea default hosts, scp-style URL parsing in `internal/git/remote.go`
- Credential-store host matching and escaping; `credential.helper` now configured in the target repository
- SSH config block updates no longer swallow following `Match` blocks
- Prompts accept values with spaces; token input is hidden
- Commands return non-zero exit codes on failure; `remove`/`edit` honor an account argument; git shortcuts propagate git failures
- Health check results are saved; several nil-pointer/slice panics removed
- Prerelease-aware semver comparison; uninstall reports what it really removed
- Windows `%VAR%` path expansion

### Added
- Enhanced account management with duplicate validation
- Platform icons for GitHub (🐙), GitLab (🦊), Bitbucket (🪣), Gitea (🍵)
- Active account detection with confidence scoring
- Health indicators for SSH keys and tokens
- Enhanced table display for account listing
- Case-insensitive duplicate checking
- Support for custom domains (self-hosted GitLab, Gitea, etc.)
- Comprehensive test suite

### Changed
- Improved account switching with platform-specific URL handling
- Better error messages and warnings for duplicate accounts
- Enhanced status display with match confidence percentage

### Fixed
- Case-sensitive account name comparison
- SSH key path normalization for duplicate detection

## [1.0.0] - 2024-XX-XX

### Added
- Initial release
- Multi-account management for Git platforms
- SSH and Token authentication support
- Interactive account switching
- Repository status display
- Activity logging
- Support for GitHub, GitLab, Bitbucket, Gitea
- Cross-platform support (Windows, Linux, macOS)

---

## Version History

| Version | Date | Description |
|---------|------|-------------|
| 1.0.0 | TBD | Initial stable release |

## Upgrade Guide

### From 0.x to 1.0

No breaking changes. Simply replace the binary with the new version.

```bash
# Linux/macOS
curl -sSL https://raw.githubusercontent.com/dwirx/ghex/main/scripts/install.sh | bash

# Windows
iwr -useb https://raw.githubusercontent.com/dwirx/ghex/main/scripts/install.ps1 | iex
```
