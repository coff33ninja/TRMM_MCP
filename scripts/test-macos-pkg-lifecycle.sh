#!/usr/bin/env bash
set -euo pipefail

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "This lifecycle test must run on macOS." >&2
  exit 2
fi
case "$(uname -m)" in
  arm64) arch=arm64 ;;
  x86_64) arch=amd64 ;;
  *) echo "Unsupported macOS test architecture: $(uname -m)" >&2; exit 2 ;;
esac

work="$(mktemp -d)"
trap 'sudo rm -f /usr/local/bin/trmm-mcp /usr/local/bin/trmm-mcp-update; sudo rm -rf /usr/local/share/doc/trmm-mcp; sudo pkgutil --forget io.github.coff33ninja.trmm-mcp >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

bash scripts/build-macos-pkg.sh 0.1.0 "$work/0.1.0" "$arch"
bash scripts/build-macos-pkg.sh 0.1.1 "$work/0.1.1" "$arch"
pkg0="$work/0.1.0/trmm-mcp_0.1.0_darwin_${arch}.pkg"
pkg1="$work/0.1.1/trmm-mcp_0.1.1_darwin_${arch}.pkg"

sudo installer -pkg "$pkg0" -target /
actual="$(/usr/local/bin/trmm-mcp -version)"
[[ "$actual" == *"trmm-mcp 0.1.0"* ]] || { echo "Initial PKG install mismatch: $actual" >&2; exit 1; }
test -x /usr/local/bin/trmm-mcp-update

sudo installer -pkg "$pkg1" -target /
actual="$(/usr/local/bin/trmm-mcp -version)"
[[ "$actual" == *"trmm-mcp 0.1.1"* ]] || { echo "PKG upgrade mismatch: $actual" >&2; exit 1; }

# Reinstalling the same package must restore a missing managed executable.
sudo rm -f /usr/local/bin/trmm-mcp-update
sudo installer -pkg "$pkg1" -target /
test -x /usr/local/bin/trmm-mcp-update

sudo rm -f /usr/local/bin/trmm-mcp /usr/local/bin/trmm-mcp-update
sudo rm -rf /usr/local/share/doc/trmm-mcp
sudo pkgutil --forget io.github.coff33ninja.trmm-mcp >/dev/null
! test -e /usr/local/bin/trmm-mcp
! test -e /usr/local/bin/trmm-mcp-update

echo "macOS PKG lifecycle passed on $arch: install, upgrade, reinstall/repair and uninstall."