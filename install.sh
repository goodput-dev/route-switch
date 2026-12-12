#!/bin/sh
# Install route-switch from a GitHub release.
#
#   curl -fsSL https://raw.githubusercontent.com/goodput-dev/route-switch/main/install.sh | sh
#
# Environment:
#   INSTALL_DIR   where to put the binary (default: ~/.local/bin)
#   VERSION       release tag to install, e.g. v0.1.0 (default: latest)
#   ROUTE_SWITCH_DOWNLOAD_URL  base URL of the release assets (default: GitHub)
#
# Supported: Linux (glibc) and macOS, amd64 and arm64. For anything else use
#   go install github.com/goodput-dev/route-switch@latest
set -eu

REPO="goodput-dev/route-switch"
BIN="route-switch"

usage() {
  sed -n '2,12p' "$0" 2>/dev/null | sed 's/^# \{0,1\}//' || true
  echo "Options: --help    show this help"
}

case "${1:-}" in
  -h|--help) usage; exit 0 ;;
  "") ;;
  *) echo "install.sh: unknown option: $1" >&2; exit 2 ;;
esac

say() { printf 'route-switch: %s\n' "$*"; }
die() { printf 'route-switch: error: %s\n' "$*" >&2; exit 1; }

need() { command -v "$1" >/dev/null 2>&1 || die "$1 is required"; }
need curl
need tar
need uname

os=$(uname -s)
case "$os" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) die "no prebuilt binary for $os; use: go install github.com/$REPO@latest" ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) die "no prebuilt binary for $arch; use: go install github.com/$REPO@latest" ;;
esac

if [ "$os" = linux ] && [ -e /etc/alpine-release ]; then
  die "the Linux binaries need glibc (Alpine uses musl); use the Docker image ghcr.io/$REPO or go install"
fi

version="${VERSION:-latest}"
if [ -n "${ROUTE_SWITCH_DOWNLOAD_URL:-}" ]; then
  base="$ROUTE_SWITCH_DOWNLOAD_URL"
elif [ "$version" = latest ]; then
  base="https://github.com/$REPO/releases/latest/download"
else
  base="https://github.com/$REPO/releases/download/$version"
fi

asset="$BIN-$os-$arch.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

say "downloading $asset ($version)"
curl -fsSL "$base/$asset" -o "$tmp/$asset" || die "download failed: $base/$asset"
curl -fsSL "$base/$asset.sha256" -o "$tmp/$asset.sha256" || die "download failed: $base/$asset.sha256"

expected=$(awk '{print $1}' "$tmp/$asset.sha256")
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp/$asset" | awk '{print $1}')
elif command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "$tmp/$asset" | awk '{print $1}')
else
  die "sha256sum or shasum is required to verify the download"
fi
[ "$expected" = "$actual" ] || die "checksum mismatch for $asset (expected $expected, got $actual)"
say "checksum ok"

tar -xzf "$tmp/$asset" -C "$tmp"
dir="${INSTALL_DIR:-$HOME/.local/bin}"
mkdir -p "$dir"
cp "$tmp/$BIN-$os-$arch/$BIN" "$dir/$BIN.tmp"
chmod 755 "$dir/$BIN.tmp"
mv "$dir/$BIN.tmp" "$dir/$BIN"
say "installed $("$dir/$BIN" --version 2>/dev/null || echo "$BIN") to $dir/$BIN"

case ":$PATH:" in
  *":$dir:"*) ;;
  *) say "add $dir to your PATH, e.g. export PATH=\"$dir:\$PATH\"" ;;
esac
