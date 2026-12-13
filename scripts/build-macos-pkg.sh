#!/usr/bin/env bash
set -euo pipefail

version="${1:?usage: build-macos-pkg.sh VERSION OUTPUT_DIR [amd64|arm64|all]}"
output_dir="${2:?usage: build-macos-pkg.sh VERSION OUTPUT_DIR [amd64|arm64|all]}"
requested_arch="${3:-all}"
pkg_id="io.github.coff33ninja.trmm-mcp"

if [[ "$version" == *-* ]]; then
  echo "macOS PKG packages are stable-only; prerelease versions are not supported." >&2
  exit 2
fi

case "$requested_arch" in
  amd64|arm64) arches=("$requested_arch") ;;
  all) arches=(amd64 arm64) ;;
  *) echo "Unsupported architecture: $requested_arch" >&2; exit 2 ;;
esac

mkdir -p "$output_dir"
commit="$(git rev-parse HEAD)"
date="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
ldflags="-s -w -X github.com/coff33ninja/trmm-mcp/internal/version.Version=$version -X github.com/coff33ninja/trmm-mcp/internal/version.Commit=$commit -X github.com/coff33ninja/trmm-mcp/internal/version.Date=$date -X github.com/coff33ninja/trmm-mcp/internal/version.Dirty=false"

for arch in "${arches[@]}"; do
  work="$(mktemp -d)"
  trap 'rm -rf "$work"' EXIT
  server="$work/trmm-mcp"
  pkgroot="$work/root"
  scripts_dir="$work/scripts"
  pkg="$output_dir/trmm-mcp_${version}_darwin_${arch}.pkg"

  GOOS=darwin GOARCH="$arch" CGO_ENABLED=0 go build -trimpath -ldflags "$ldflags" -o "$server" ./cmd/trmm-mcp

  mkdir -p "$pkgroot/usr/local/bin" "$pkgroot/usr/local/share/doc/trmm-mcp"
  install -m 0755 "$server" "$pkgroot/usr/local/bin/trmm-mcp"
  install -m 0644 README.md CHANGELOG.md config.example.toml "$pkgroot/usr/local/share/doc/trmm-mcp/"

  mkdir -p "$scripts_dir"
  cat > "$scripts_dir/postinstall" <<'EOF'
#!/bin/sh
# Remove the standalone updater shipped by older releases. Its functionality
# is now embedded in the trmm-mcp executable.
rm -f /usr/local/bin/trmm-mcp-update
exit 0
EOF
  chmod 0755 "$scripts_dir/postinstall"

  pkgbuild --root "$pkgroot" --scripts "$scripts_dir" --identifier "$pkg_id" --version "$version" \
    --install-location / --ownership recommended "$pkg"
  test -s "$pkg"
  echo "Created unsigned macOS installer: $pkg"
  rm -rf "$work"
  trap - EXIT
done