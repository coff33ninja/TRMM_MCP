#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="${RUNNER_TEMP:-${TMPDIR:-/tmp}}/trmm-mcp-linux-package-lifecycle"
install_log="$work/install.log"
mkdir -p "$work"
cd "$root"

build_version() {
  local version="$1"
  local server="$work/trmm-mcp-$version"
  local ldflags="-s -w -X github.com/coff33ninja/trmm-mcp/internal/version.Version=$version -X github.com/coff33ninja/trmm-mcp/internal/version.Commit=installer-test -X github.com/coff33ninja/trmm-mcp/internal/version.Date=2026-12-13T00:00:00Z -X github.com/coff33ninja/trmm-mcp/internal/version.Dirty=false"
  go build -trimpath -ldflags "$ldflags" -o "$server" ./cmd/trmm-mcp
  export PACKAGE_VERSION="$version" PACKAGE_ARCH=amd64 BINARY_PATH="$server"
  go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package --config nfpm.linux.yaml --packager deb --target "$work/trmm-mcp_${version}_amd64.deb"
  go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package --config nfpm.linux.yaml --packager rpm --target "$work/trmm-mcp_${version}_amd64.rpm"
}

assert_icon_assets() {
  local base="/usr/share/icons/hicolor"
  for size in 16 32 48 64 128 256 512; do
    test -s "$base/${size}x${size}/apps/io.github.coff33ninja.trmm-mcp.png"
  done
  test -s "$base/scalable/apps/io.github.coff33ninja.trmm-mcp.svg"
  test -s /usr/share/metainfo/io.github.coff33ninja.trmm-mcp.metainfo.xml
}

assert_version() {
  local expected="$1"
  local actual
  actual="$(/usr/bin/trmm-mcp -version)"
  if [[ "$actual" != *"trmm-mcp $expected"* ]]; then
    echo "Expected trmm-mcp $expected, got: $actual" >&2
    exit 1
  fi
  [[ "$(/usr/bin/trmm-mcp update version)" == "trmm-mcp updater $expected" ]]
}

for version in 0.1.0 0.1.1; do build_version "$version"; done

# Exercise Debian package install, upgrade, and removal using dpkg itself.
sudo dpkg -i "$work/trmm-mcp_0.1.0_amd64.deb" | tee "$install_log"
assert_version 0.1.0
assert_icon_assets
sudo dpkg -i "$work/trmm-mcp_0.1.1_amd64.deb" | tee -a "$install_log"
assert_version 0.1.1
sudo dpkg -r trmm-mcp | tee -a "$install_log"
test ! -e /usr/bin/trmm-mcp
test ! -e /usr/share/icons/hicolor/512x512/apps/io.github.coff33ninja.trmm-mcp.png
test ! -e /usr/share/metainfo/io.github.coff33ninja.trmm-mcp.metainfo.xml

# Exercise RPM install, upgrade, and removal on the same disposable runner.
sudo rpm -Uvh "$work/trmm-mcp_0.1.0_amd64.rpm"
assert_version 0.1.0
assert_icon_assets
sudo rpm -Uvh "$work/trmm-mcp_0.1.1_amd64.rpm"
assert_version 0.1.1
sudo rpm -e trmm-mcp
test ! -e /usr/bin/trmm-mcp
test ! -e /usr/share/icons/hicolor/512x512/apps/io.github.coff33ninja.trmm-mcp.png
test ! -e /usr/share/metainfo/io.github.coff33ninja.trmm-mcp.metainfo.xml

echo "Linux package lifecycle passed: DEB and RPM install, upgrade, and removal."