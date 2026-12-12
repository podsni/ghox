#!/bin/bash
# GHOX Installer Script
# Usage: curl -sSL https://raw.githubusercontent.com/podsni/ghox/main/scripts/install.sh | bash
# Options: GHOX_VERSION=v0.2.0 (pin a release), GHOX_INSTALL_DIR=~/.local/bin (install location)
#   e.g. curl -sSL .../install.sh | GHOX_VERSION=v0.2.0 bash

set -e

REPO="podsni/ghox"
BINARY_NAME="ghox"
INSTALL_DIR="${GHOX_INSTALL_DIR:-/usr/local/bin}"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

print_banner() {
    echo -e "${BLUE}"
    echo " ██████╗ ██╗  ██╗ ██████╗ ██╗  ██╗"
    echo "██╔════╝ ██║  ██║██╔═══██╗╚██╗██╔╝"
    echo "██║  ███╗███████║██║   ██║ ╚███╔╝ "
    echo "██║   ██║██╔══██║██║   ██║ ██╔██╗ "
    echo "╚██████╔╝██║  ██║╚██████╔╝██╔╝ ██╗"
    echo " ╚═════╝ ╚═╝  ╚═╝ ╚═════╝ ╚═╝  ╚═╝"
    echo -e "${NC}"
    echo "GitHub Account Switcher & Universal Downloader"
    echo ""
}

info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

error() {
    echo -e "${RED}[ERROR]${NC} $1"
    exit 1
}

detect_os() {
    OS=$(uname -s | tr '[:upper:]' '[:lower:]')
    case "$OS" in
        linux*)  OS="linux" ;;
        darwin*) OS="darwin" ;;
        mingw*|msys*|cygwin*) OS="windows" ;;
        *) error "Unsupported OS: $OS" ;;
    esac
    echo "$OS"
}

detect_arch() {
    ARCH=$(uname -m)
    case "$ARCH" in
        x86_64|amd64) ARCH="amd64" ;;
        aarch64|arm64) ARCH="arm64" ;;
        *) error "Unsupported architecture: $ARCH" ;;
    esac
    echo "$ARCH"
}

get_latest_version() {
    curl -sSL "https://api.github.com/repos/${REPO}/releases/latest" | \
        grep '"tag_name":' | \
        sed -E 's/.*"([^"]+)".*/\1/'
}

download_and_install() {
    local version=$1
    local os=$2
    local arch=$3
    
    local ext="tar.gz"
    if [ "$os" = "windows" ]; then
        ext="zip"
    fi
    
    local filename="ghox-${os}-${arch}.${ext}"
    local url="https://github.com/${REPO}/releases/download/${version}/${filename}"
    
    info "Downloading ${filename}..."
    
    local tmp_dir=$(mktemp -d)
    cd "$tmp_dir"
    
    if ! curl -fsSLO "$url"; then
        error "Failed to download from $url"
    fi
    
    # Verify the download when the release publishes checksums
    if curl -sSLf -o checksums.txt "https://github.com/${REPO}/releases/download/${version}/checksums.txt"; then
        local expected actual
        expected=$(awk -v f="$filename" '$2 == f || $2 == "*" f {print $1}' checksums.txt | head -n1)
        if command -v sha256sum >/dev/null 2>&1; then
            actual=$(sha256sum "$filename" | awk '{print $1}')
        elif command -v shasum >/dev/null 2>&1; then
            actual=$(shasum -a 256 "$filename" | awk '{print $1}')
        fi
        if [ -z "$expected" ]; then
            error "checksums.txt has no entry for ${filename}"
        elif [ -z "$actual" ]; then
            warn "sha256sum/shasum not found; could not verify ${filename}"
        elif [ "$expected" != "$actual" ]; then
            error "Checksum mismatch for ${filename} (expected ${expected}, got ${actual})"
        else
            success "Checksum verified"
        fi
    else
        warn "No checksums.txt published for ${version}; skipping verification"
    fi

    info "Extracting..."
    if [ "$ext" = "tar.gz" ]; then
        tar -xzf "$filename"
    else
        unzip -q "$filename"
    fi
    
    # Binary name from goreleaser is just "ghox" (or "ghox.exe" on windows)
    local binary="ghox"
    if [ "$os" = "windows" ]; then
        binary="ghox.exe"
    fi
    
    if [ ! -f "$binary" ]; then
        error "Binary '$binary' not found after extraction. Files in archive: $(ls -1)"
    fi
    
    info "Installing to ${INSTALL_DIR}..."
    
    if [ "$os" = "windows" ]; then
        BINARY_NAME="ghox.exe"
    fi

    chmod +x "$binary"
    if [ -d "$INSTALL_DIR" ] && [ -w "$INSTALL_DIR" ]; then
        mv -f "$binary" "${INSTALL_DIR}/${BINARY_NAME}"
    elif command -v sudo >/dev/null 2>&1; then
        sudo mkdir -p "$INSTALL_DIR"
        sudo mv -f "$binary" "${INSTALL_DIR}/${BINARY_NAME}"
    else
        # No root access: fall back to a per-user directory
        INSTALL_DIR="$HOME/.local/bin"
        warn "No write access and no sudo; installing to ${INSTALL_DIR}"
        mkdir -p "$INSTALL_DIR"
        mv -f "$binary" "${INSTALL_DIR}/${BINARY_NAME}"
    fi
    
    cd - > /dev/null
    rm -rf "$tmp_dir"
}

verify_installation() {
    local installed="${INSTALL_DIR}/${BINARY_NAME}"
    if [ -x "$installed" ]; then
        local installed_version=$("$installed" --version 2>/dev/null || echo "unknown")
        success "GHOX installed successfully!"
        echo ""
        echo "  Version: ${installed_version}"
        echo "  Location: ${installed}"
        echo ""
        local on_path=$(command -v ghox 2>/dev/null || true)
        if [ -z "$on_path" ]; then
            warn "${INSTALL_DIR} is not in your PATH; add it to run 'ghox' directly"
        elif [ "$on_path" != "$installed" ]; then
            warn "'ghox' on your PATH is ${on_path}, not the copy just installed; remove it or reorder PATH"
        fi
        echo "Run 'ghox --help' to get started."
        echo ""
        echo "To update GHOX later, run: ghox update"
        if command -v ghex &> /dev/null; then
            echo ""
            warn "An older 'ghex' binary is still installed at $(which ghex); GHEX has been renamed to GHOX."
        fi
    else
        warn "Installation completed but ${installed} is missing or not executable"
    fi
}

main() {
    print_banner
    
    local os arch
    os=$(detect_os) || exit 1
    arch=$(detect_arch) || exit 1

    info "Detected OS: ${os}, Architecture: ${arch}"
    
    local version=${1:-${GHOX_VERSION:-$(get_latest_version)}}
    if [ -z "$version" ]; then
        error "Could not determine latest version"
    fi
    case "$version" in
        v*) ;;
        *) version="v${version}" ;;
    esac
    
    info "Installing GHOX ${version}..."
    
    download_and_install "$version" "$os" "$arch"
    verify_installation
}

main "$@"
