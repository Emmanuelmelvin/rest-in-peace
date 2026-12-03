#!/bin/sh
# Installs the rip CLI (RIP BASIC) on Linux and macOS.
#
#   curl -fsSL https://raw.githubusercontent.com/Emmanuelmelvin/rest-in-peace/main/install.sh | sh
#
# Settings, as environment variables:
#   RIP_VERSION       a release tag such as v0.1.0 (default: the latest release)
#   RIP_INSTALL_DIR   where to put rip (default: ~/.local/bin)
#   RIP_BASE_URL      where to download from (default: GitHub releases)
#
# It downloads rip_<os>_<arch>.tar.gz and checksums.txt from the release,
# checks the SHA-256, and installs the one binary. Nothing else is changed:
# if the install directory is not on your PATH, it tells you what to add.

set -eu

REPO="Emmanuelmelvin/rest-in-peace"
VERSION="${RIP_VERSION:-latest}"
INSTALL_DIR="${RIP_INSTALL_DIR:-$HOME/.local/bin}"
GO_MIN_MINOR=26

say() { printf '%s\n' "$*"; }
fail() { printf '?INSTALL ERROR — %s\n' "$*" >&2; exit 1; }

if [ -n "${RIP_BASE_URL:-}" ]; then
  BASE_URL="$RIP_BASE_URL"
elif [ "$VERSION" = "latest" ]; then
  BASE_URL="https://github.com/$REPO/releases/latest/download"
else
  BASE_URL="https://github.com/$REPO/releases/download/$VERSION"
fi

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  MINGW* | MSYS* | CYGWIN*) fail "this is Windows: use install.ps1 in PowerShell instead" ;;
  *) fail "unsupported OS $(uname -s); install with: go install github.com/$REPO/cmd/rip@latest" ;;
esac

case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) fail "unsupported CPU $(uname -m); install with: go install github.com/$REPO/cmd/rip@latest" ;;
esac

if command -v curl >/dev/null 2>&1; then
  fetch() { curl -fsSL -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
  fetch() { wget -q -O "$2" "$1"; }
else
  fail "need curl or wget to download rip"
fi

if command -v sha256sum >/dev/null 2>&1; then
  sha256() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
  sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
  fail "need sha256sum or shasum to check the download"
fi

archive="rip_${os}_${arch}.tar.gz"
tmp="$(mktemp -d 2>/dev/null || mktemp -d -t rip)"
trap 'rm -rf "$tmp"' EXIT INT TERM

say "Downloading $archive ($VERSION)..."
fetch "$BASE_URL/$archive" "$tmp/$archive" || fail "could not download $BASE_URL/$archive"
fetch "$BASE_URL/checksums.txt" "$tmp/checksums.txt" || fail "could not download $BASE_URL/checksums.txt"

want="$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/checksums.txt")"
[ -n "$want" ] || fail "$archive is not listed in checksums.txt"
got="$(sha256 "$tmp/$archive")"
[ "$want" = "$got" ] || fail "checksum mismatch for $archive (expected $want, got $got)"

tar -xzf "$tmp/$archive" -C "$tmp" rip || fail "could not unpack $archive"
mkdir -p "$INSTALL_DIR"
# Install through a temporary name, so a running rip is never half-written.
cp "$tmp/rip" "$INSTALL_DIR/.rip.new"
chmod 755 "$INSTALL_DIR/.rip.new"
mv -f "$INSTALL_DIR/.rip.new" "$INSTALL_DIR/rip"

say "Installed $("$INSTALL_DIR/rip" version) to $INSTALL_DIR/rip"

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    say ""
    say "$INSTALL_DIR is not on your PATH. Add this line to ~/.zshrc or ~/.bashrc:"
    say "  export PATH=\"$INSTALL_DIR:\$PATH\""
    ;;
esac

# rip writes Go and calls the Go toolchain, so it needs Go to compile.
say ""
if command -v go >/dev/null 2>&1; then
  minor="$(go env GOVERSION 2>/dev/null | sed -n 's/^go1\.\([0-9][0-9]*\).*/\1/p')"
  if [ -n "$minor" ] && [ "$minor" -lt "$GO_MIN_MINOR" ]; then
    say "Warning: rip needs Go 1.$GO_MIN_MINOR or newer to compile, and you have $(go env GOVERSION)."
    say "Update it from https://go.dev/dl/"
  else
    say "Next:  rip new shop && cd shop && rip dev"
  fi
else
  say "Warning: Go is not installed. rip needs Go 1.$GO_MIN_MINOR+ to compile your programs"
  say "(the binaries it builds don't). Install it from https://go.dev/dl/"
fi
say ""
say "READY."
