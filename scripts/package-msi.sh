#!/usr/bin/env bash
set -euo pipefail

output="${1:?usage: package-msi.sh OUTPUT.msi [amd64|arm64]}"
arch="${2:-amd64}"
: "${PACKAGE_VERSION:?PACKAGE_VERSION must be a SemVer version}"
: "${BINARY_PATH:?BINARY_PATH must point to the Windows executable}"

# MSI ProductVersion is numeric x.y.z. Keep the complete SemVer value as the
# nFPM release identity so every prerelease receives its own ProductCode.
if [[ ! "$PACKAGE_VERSION" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$ ]]; then
  echo "Invalid package SemVer version: $PACKAGE_VERSION" >&2
  exit 2
fi

base_version="${PACKAGE_VERSION%%[-+]*}"
MSI_PRODUCT_VERSION="${MSI_PRODUCT_VERSION:-$base_version}"
if [[ "$MSI_PRODUCT_VERSION" != "$base_version" ]]; then
  echo "MSI_PRODUCT_VERSION must match the numeric base of PACKAGE_VERSION ($base_version)." >&2
  exit 2
fi
if [[ ! "$MSI_PRODUCT_VERSION" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  echo "MSI_PRODUCT_VERSION must be a numeric x.y.z version." >&2
  exit 2
fi

IFS=. read -r major minor patch <<< "$MSI_PRODUCT_VERSION"
if (( major > 255 || minor > 255 || patch > 65535 )); then
  echo "MSI ProductVersion limits are major/minor <=255 and patch <=65535." >&2
  exit 2
fi

case "$arch" in
  amd64) goarch=amd64 ;;
  arm64) goarch=arm64 ;;
  *)
    echo "Unsupported MSI architecture: $arch (expected amd64 or arm64)" >&2
    exit 2
    ;;
esac

if [[ ! -f "$BINARY_PATH" ]]; then
  echo "Windows executable not found: $BINARY_PATH" >&2
  exit 2
fi

# The AI-client registration helper remains its own Go module, but is shipped
# beside the server in every MSI. Build it for the exact MSI architecture when
# the release pipeline has not supplied a prebuilt helper.
build_dir=""
if [[ -z "${SETUP_BINARY_PATH:-}" ]]; then
  build_dir="$(mktemp -d)"
  trap '[[ -z "$build_dir" ]] || rm -rf "$build_dir"' EXIT
  SETUP_BINARY_PATH="$build_dir/trmm-mcp-setup.exe"
  GOOS=windows GOARCH="$goarch" go -C client-installer build -trimpath -ldflags "-X main.version=$PACKAGE_VERSION" -o "$SETUP_BINARY_PATH" ./cmd/trmm-mcp-setup
fi

if [[ ! -f "$SETUP_BINARY_PATH" ]]; then
  echo "AI-client installer executable not found: $SETUP_BINARY_PATH" >&2
  exit 2
fi

export MSI_PRODUCT_VERSION SETUP_BINARY_PATH
PACKAGE_ARCH="$arch" \
  go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package \
    --config nfpm.msi.yaml \
    --packager msi \
    --target "$output"

test -s "$output"
echo "Created per-user Windows $arch MSI: $output (release $PACKAGE_VERSION; ProductVersion $MSI_PRODUCT_VERSION; includes trmm-mcp-setup.exe)"
