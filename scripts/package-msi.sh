#!/usr/bin/env bash
set -euo pipefail

output="${1:?usage: package-msi.sh OUTPUT.msi [amd64|arm64]}"
arch="${2:-amd64}"
: "${PACKAGE_VERSION:?PACKAGE_VERSION must be a stable x.y.z version}"
: "${BINARY_PATH:?BINARY_PATH must point to the Windows executable}"
: "${UPDATER_PATH:?UPDATER_PATH must point to the updater executable}"

if [[ ! "$PACKAGE_VERSION" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  echo "MSI packages are produced only for stable SemVer versions (x.y.z)." >&2
  exit 2
fi
IFS=. read -r major minor patch <<< "$PACKAGE_VERSION"
if (( major > 255 || minor > 255 || patch > 65535 )); then
  echo "MSI ProductVersion limits are major/minor <=255 and patch <=65535." >&2
  exit 2
fi
case "$arch" in
  amd64|arm64) ;;
  *) echo "Unsupported MSI architecture: $arch (expected amd64 or arm64)" >&2; exit 2 ;;
esac
if [[ ! -f "$UPDATER_PATH" ]]; then
  echo "Updater executable not found: $UPDATER_PATH" >&2
  exit 2
fi
if [[ ! -f "$BINARY_PATH" ]]; then
  echo "Windows executable not found: $BINARY_PATH" >&2
  exit 2
fi

PACKAGE_ARCH="$arch" \
  go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package \
    --config nfpm.msi.yaml \
    --packager msi \
    --target "$output"

test -s "$output"
echo "Created per-user Windows $arch MSI: $output"
