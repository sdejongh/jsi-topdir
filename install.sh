#!/usr/bin/env bash
# Install jsi-topdir on Linux or macOS.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/sdejongh/jsi-topdir/master/install.sh | bash
#
# Environment overrides:
#   VERSION=v1.0.0      Pin a specific release (default: latest)
#   INSTALL_DIR=/path   Install location (default: $HOME/.local/bin)

set -euo pipefail

REPO="sdejongh/jsi-topdir"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${VERSION:-latest}"

err() { echo "error: $*" >&2; exit 1; }
info() { echo ">>> $*"; }

# Detect OS
case "$(uname -s)" in
  Linux*)  os="linux" ;;
  Darwin*) os="darwin" ;;
  *)       err "unsupported OS: $(uname -s)" ;;
esac

# Detect arch
case "$(uname -m)" in
  x86_64|amd64)   arch="amd64" ;;
  aarch64|arm64)  arch="arm64" ;;
  *)              err "unsupported architecture: $(uname -m)" ;;
esac

asset="jsi-topdir-${os}-${arch}"

# Build download URLs
if [ "$VERSION" = "latest" ]; then
  base_url="https://github.com/${REPO}/releases/latest/download"
else
  base_url="https://github.com/${REPO}/releases/download/${VERSION}"
fi
asset_url="${base_url}/${asset}"
checksums_url="${base_url}/checksums.txt"

# Pick a checksum tool (Linux has sha256sum; macOS has shasum)
if command -v sha256sum >/dev/null 2>&1; then
  hash_cmd="sha256sum"
elif command -v shasum >/dev/null 2>&1; then
  hash_cmd="shasum -a 256"
else
  err "neither sha256sum nor shasum found; cannot verify download"
fi

tmpdir=$(mktemp -d)
trap 'rm -rf "$tmpdir"' EXIT

info "Downloading ${asset} (${VERSION})"
curl -fsSL -o "${tmpdir}/${asset}"      "${asset_url}"
curl -fsSL -o "${tmpdir}/checksums.txt" "${checksums_url}"

info "Verifying SHA256"
expected=$(grep "  ${asset}$" "${tmpdir}/checksums.txt" | awk '{print $1}')
[ -n "$expected" ] || err "no checksum entry for ${asset} in checksums.txt"
actual=$(${hash_cmd} "${tmpdir}/${asset}" | awk '{print $1}')
[ "$actual" = "$expected" ] || err "checksum mismatch (expected ${expected}, got ${actual})"

mkdir -p "$INSTALL_DIR"
install -m 755 "${tmpdir}/${asset}" "${INSTALL_DIR}/jsi-topdir"
info "Installed: ${INSTALL_DIR}/jsi-topdir"

# Print version
"${INSTALL_DIR}/jsi-topdir" --version

# Suggest PATH update if needed
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    cat <<EOF

Note: ${INSTALL_DIR} is not in your PATH.
Add this line to your shell config (e.g. ~/.bashrc, ~/.zshrc):

  export PATH="${INSTALL_DIR}:\$PATH"

EOF
    ;;
esac
