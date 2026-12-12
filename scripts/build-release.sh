#!/usr/bin/env bash
# Builds the release archives and checksums.txt into dist/.
# Usage: scripts/build-release.sh <version>   (with or without leading "v")
# Asset names must match what scripts/install.sh, scripts/install.ps1 and
# "ghox update" download: ghox-<os>-<arch>.tar.gz / ghox-windows-<arch>.zip
set -euo pipefail

VERSION="${1:?usage: build-release.sh <version>}"
VERSION="${VERSION#v}"
if ! [[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]]; then
    echo "invalid version: $VERSION (expected X.Y.Z or X.Y.Z-suffix)" >&2
    exit 1
fi

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIST="$ROOT/dist"
COMMIT="$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
PLATFORMS=(
    "linux amd64"
    "linux arm64"
    "darwin amd64"
    "darwin arm64"
    "windows amd64"
    "windows arm64"
)

rm -rf "$DIST"
mkdir -p "$DIST"

for platform in "${PLATFORMS[@]}"; do
    read -r GOOS GOARCH <<< "$platform"
    STAGE="$(mktemp -d)"
    BINARY="ghox"
    [ "$GOOS" = "windows" ] && BINARY="ghox.exe"

    echo "Building $GOOS/$GOARCH..."
    (cd "$ROOT" && CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath \
        -ldflags="-s -w -X main.Version=$VERSION -X main.Commit=$COMMIT" \
        -o "$STAGE/$BINARY" ./cmd/ghox)
    cp "$ROOT/README.md" "$ROOT/LICENSE" "$ROOT/CHANGELOG.md" "$STAGE/"

    if [ "$GOOS" = "windows" ]; then
        if command -v zip >/dev/null 2>&1; then
            (cd "$STAGE" && zip -q -X "$DIST/ghox-$GOOS-$GOARCH.zip" "$BINARY" README.md LICENSE CHANGELOG.md)
        else
            (cd "$STAGE" && python3 -m zipfile -c "$DIST/ghox-$GOOS-$GOARCH.zip" "$BINARY" README.md LICENSE CHANGELOG.md)
        fi
    else
        tar -C "$STAGE" -czf "$DIST/ghox-$GOOS-$GOARCH.tar.gz" "$BINARY" README.md LICENSE CHANGELOG.md
    fi
    rm -rf "$STAGE"
done

cd "$DIST"
sha256sum ghox-*.tar.gz ghox-*.zip > checksums.txt
cat checksums.txt
