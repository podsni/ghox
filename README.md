# 🎯 GHOX - Beautiful GitHub Account Switcher & Universal Downloader

[![Go](https://img.shields.io/badge/Go-1.21+-00ADD8?style=for-the-badge&logo=go&logoColor=white)](https://go.dev)
[![License](https://img.shields.io/badge/License-MIT-green?style=for-the-badge)](LICENSE)
[![Release](https://img.shields.io/github/v/release/podsni/ghox?style=for-the-badge)](https://github.com/podsni/ghox/releases)
[![CI](https://img.shields.io/github/actions/workflow/status/podsni/ghox/ci.yml?style=for-the-badge&label=CI)](https://github.com/podsni/ghox/actions)

*✨ A beautiful, interactive CLI tool for seamlessly managing multiple GitHub accounts per repository with universal download capabilities*

> **Renamed:** this project was previously called `ghex` (and its config lived in `~/.config/ghe`). On first run `ghox` automatically migrates an existing `ghe`/`github-switch` config to `~/.config/ghox`; the old files are left untouched. Remove the old `ghex` binary manually if you still have it.

## 🚀 Quick Start

```bash
# Start interactive mode
ghox

# Clone repository with account selection
ghox https://github.com/user/repo.git

# Download any file
ghox dlx https://example.com/file.zip

# Check version
ghox version
```

## 📦 Installation

### Quick Install (Recommended)

**Linux/macOS:**
```bash
curl -fsSL https://raw.githubusercontent.com/podsni/ghox/main/scripts/install.sh | bash
```

**Windows (PowerShell):**
```powershell
iwr -useb https://raw.githubusercontent.com/podsni/ghox/main/scripts/install.ps1 | iex
```

Both installers verify the archive against `checksums.txt` from the release. Set `GHOX_VERSION` (e.g. `v0.2.0`) to pin a release and `GHOX_INSTALL_DIR` to change the install location (default: `/usr/local/bin`, falling back to `~/.local/bin` without sudo; `%LOCALAPPDATA%\ghox` on Windows, which is added to your user PATH).

### Manual Download

Download from [GitHub Releases](https://github.com/podsni/ghox/releases):

| Platform | Architecture | Download |
|----------|--------------|----------|
| Linux | x64 | `ghox-linux-amd64.tar.gz` |
| Linux | ARM64 | `ghox-linux-arm64.tar.gz` |
| macOS | Intel | `ghox-darwin-amd64.tar.gz` |
| macOS | Apple Silicon | `ghox-darwin-arm64.tar.gz` |
| Windows | x64 | `ghox-windows-amd64.zip` |
| Windows | ARM64 | `ghox-windows-arm64.zip` |

**Linux/macOS Manual Install:**
```bash
# Download (replace with your platform)
curl -LO https://github.com/podsni/ghox/releases/latest/download/ghox-linux-amd64.tar.gz

# Extract
tar -xzf ghox-linux-amd64.tar.gz

# Install
sudo mv ghox-linux-amd64 /usr/local/bin/ghox
chmod +x /usr/local/bin/ghox
```

**Windows Manual Install:**
1. Download `ghox-windows-amd64.zip` from releases
2. Extract to a folder (e.g., `C:\Program Files\ghox`)
3. Add the folder to your PATH environment variable

### From Source

```bash
git clone https://github.com/podsni/ghox.git
cd ghox
make build
sudo make install
```

### Verify Installation

```bash
ghox version
```

### Update GHOX

```bash
# Update to latest version
ghox update

# Check for updates without installing
ghox update --check

# Go back to the version before the last update
ghox update --rollback
```

`GHOX_GITHUB_API` overrides the GitHub API root used by `ghox update` (for a mirror or for testing).

### Uninstall

**Using CLI (Recommended):**
```bash
# Uninstall with confirmation
ghox uninstall

# Uninstall and remove config files
ghox uninstall --purge

# Uninstall without confirmation
ghox uninstall --force
```

**Using Scripts:**

Linux/macOS:
```bash
curl -fsSL https://raw.githubusercontent.com/podsni/ghox/main/scripts/uninstall.sh | bash

# With options
curl -fsSL https://raw.githubusercontent.com/podsni/ghox/main/scripts/uninstall.sh | bash -s -- --purge
```

Windows (PowerShell):
```powershell
iwr -useb https://raw.githubusercontent.com/podsni/ghox/main/scripts/uninstall.ps1 | iex
```

**Manual Uninstall:**

Linux/macOS:
```bash
sudo rm /usr/local/bin/ghox
rm -rf ~/.config/ghox
```

Windows:
1. Delete `%LOCALAPPDATA%\ghox` folder
2. Remove the folder from PATH environment variable
3. Optionally delete `%APPDATA%\ghox` for config files

## 🌟 Features

### Account Management
- 🔄 **Multi-Account Support** - Switch between different GitHub accounts
- 🔐 **Dual Authentication** - SSH keys and Personal Access Tokens
- 📁 **Per-Repository Config** - Different accounts for different repos
- 📦 **Git Clone Integration** - Clone with account selection
- 🏥 **Health Check** - Verify all account connections
- 🌐 **Global SSH Switch** - Change default SSH key for platforms
- 🧪 **Connection Testing** - Test SSH/Token authentication with detailed feedback
- 🎯 **Multi-Platform** - GitHub, GitLab, Bitbucket, Gitea, Codeberg support

### Universal Downloader (dlx)
- 📥 **Any URL Download** - Download files from any HTTP/HTTPS URL
- 📄 **Git File Download** - Download single files from GitHub/GitLab
- 📁 **Git Directory Download** - Download entire directories
- 🏷️ **Release Download** - Download GitHub release assets
- 📋 **Batch Download** - Download from URL list file

### Other Features
- 🎨 **Beautiful Terminal UI** - Colorful and intuitive interface with keyboard navigation (↑/k ↓/j)
- ⚡ **Single Binary** - No runtime dependencies
- 🖥️ **Cross-Platform** - Windows, Linux, macOS support
- 📜 **Activity Log** - Track account switches and operations

## 🛠️ Commands

### Interactive Mode
```bash
ghox              # Start interactive menu
```

### Account Management
```bash
ghox list         # List all accounts
ghox status       # Show current repo status
ghox switch       # Switch account for current repo (interactive)
ghox switch work  # Switch to specific account
ghox switch work --method token   # Pick the auth method (ssh|token)
ghox switch lab --force           # Allow changing the remote's host (e.g. github.com -> gitlab.lab.io)
ghox add          # Add new account (self-hosted GitLab/Gitea domains, optional key generation)
ghox edit [name]  # Edit account (name, identity, domain, SSH key, token)
ghox remove [name] [-y]  # Remove account (also drops its stored token)
ghox health       # Check health of all accounts
ghox log          # View activity log
```

### SSH Management
```bash
ghox ssh              # SSH management menu
ghox ssh generate [account]           # Generate a key for an account and print the public key
ghox ssh import [account] [key-file]  # Copy an existing private key into ~/.ssh
ghox ssh test         # Test SSH connection
ghox ssh global       # Switch SSH globally
ghox ssh list         # List SSH keys
ghox global-ssh       # Quick switch SSH globally
ghox test [account]   # Test connection (SSH/Token); with a name, tests every configured method
```

**How switching works:** an SSH switch pins the account's key for that repository only
(`core.sshCommand = ssh -i <key> -o IdentitiesOnly=yes`), so other repositories on the same host keep
their own keys and `~/.ssh/config` is not rewritten. A token switch stores the token in `~/.git-credentials`
and points the repository's `credential.helper` at it. Identity (`user.name`/`user.email`) is set per
repository; values the account doesn't define are cleared so the previous account's identity doesn't linger.
`ghox global-ssh` is the explicit way to change the default key for a host in `~/.ssh/config`.

### Download (dlx)
```bash
# Download any file
ghox dlx https://example.com/file.zip
ghox dlx -o myfile.zip https://example.com/file.zip
ghox dlx -d ./downloads https://example.com/file.zip
# The name comes from Content-Disposition, then the final URL after redirects;
# existing files are kept unless -w/--overwrite is given

# Download from Git repository
ghox dlx file https://github.com/user/repo/blob/main/README.md
ghox dlx file https://raw.githubusercontent.com/user/repo/main/README.md
ghox dlx dir https://github.com/user/repo/tree/main/src
ghox dlx release https://github.com/user/repo          # pick an asset interactively
ghox dlx release https://github.com/user/repo -a linux # download every matching asset, no prompt
ghox dlx release https://github.com/user/repo -l       # list assets only

# Download from URL list
ghox dlx list urls.txt -d ./downloads   # one URL per line, # comments allowed
```

### Git Shortcuts
```bash
ghox gs           # git status
ghox gb           # git branch
ghox gba          # git branch -a
ghox gbr          # git branch -r
ghox gf           # git fetch origin
ghox gp           # git pull
ghox gpr          # git pull --rebase
ghox gco main     # git checkout main
ghox gcb feature  # git checkout -b feature
ghox gl           # git log --oneline
ghox gd           # git diff
ghox gds          # git diff --staged
ghox gst          # git stash
ghox gstp         # git stash pop
ghox greset       # git reset HEAD
ghox shove "msg"  # git add, commit, push
ghox shovenc "msg"# git add, commit, push (no confirm)
```

### Git Config
```bash
ghox setname "John Doe"      # Set global user.name
ghox setmail john@email.com  # Set global user.email
ghox showconfig              # Show git config
```

### Update & Uninstall
```bash
ghox update              # Update to latest version
ghox update --check      # Check for updates only
ghox uninstall           # Uninstall with confirmation
ghox uninstall --purge   # Uninstall and remove config
ghox uninstall --force   # Uninstall without confirmation
ghox uninstall --dry-run # Preview what will be removed
```

## 🔧 Building

```bash
# Build for current platform
make build

# Build for all platforms
make build-all

# Run tests
make test

# Install to /usr/local/bin
sudo make install

# Clean build artifacts
make clean
```

## 📄 License

MIT License - see [LICENSE](LICENSE) for details.

## 🙏 Acknowledgments

- Built with [Cobra](https://github.com/spf13/cobra) for CLI
- UI powered by [Charm](https://charm.sh) libraries (lipgloss, bubbletea)
