#!/usr/bin/env sh
set -eu

ROOT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
TOOLS_DIR="${ROOT_DIR}/.tools"
GO_ROOT="${TOOLS_DIR}/go"
GO_BIN="${GO_ROOT}/bin/go"

GO_VERSION="${GO_VERSION:-1.22.12}"
GO_DOWNLOAD_BASE_URL="${GO_DOWNLOAD_BASE_URL:-https://go.dev/dl}"

if [ -x "$GO_BIN" ]; then
  "$GO_BIN" version
  echo "Go is ready: ${GO_ROOT}"
  exit 0
fi

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$(uname -m)" in
  x86_64|amd64) arch="amd64" ;;
  aarch64|arm64) arch="arm64" ;;
  *) echo "Unsupported CPU architecture: $(uname -m)" >&2; exit 1 ;;
esac

case "$os" in
  linux) ext="tar.gz" ;;
  darwin) ext="tar.gz" ;;
  *) echo "Unsupported OS: ${os}" >&2; exit 1 ;;
esac

mkdir -p "$TOOLS_DIR"
file="go${GO_VERSION}.${os}-${arch}.${ext}"
archive="${TOOLS_DIR}/${file}"
url="${GO_DOWNLOAD_BASE_URL}/${file}"

if [ ! -f "$archive" ]; then
  echo "Downloading ${url}"
  if command -v curl >/dev/null 2>&1; then
    curl -fL "$url" -o "$archive"
  elif command -v wget >/dev/null 2>&1; then
    wget -O "$archive" "$url"
  else
    echo "curl or wget is required to download Go." >&2
    exit 1
  fi
fi

tmp="${TOOLS_DIR}/go-extract"
rm -rf "$tmp"
mkdir -p "$tmp"

echo "Extracting ${archive}"
tar -C "$tmp" -xzf "$archive"
rm -rf "$GO_ROOT"
mv "$tmp/go" "$GO_ROOT"
rm -rf "$tmp"

"$GO_BIN" version
echo "Go is ready: ${GO_ROOT}"
echo "Shell usage:"
echo "  export GOROOT=\"${GO_ROOT}\""
echo "  export PATH=\"${GO_ROOT}/bin:\$PATH\""
