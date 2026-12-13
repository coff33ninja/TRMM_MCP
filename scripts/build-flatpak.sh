#!/usr/bin/env bash
set -euo pipefail

version="${1:?usage: build-flatpak.sh VERSION OUTPUT_DIR [DIST_DIR]}"
output_dir="${2:?usage: build-flatpak.sh VERSION OUTPUT_DIR [DIST_DIR]}"
dist_dir="${3:-}"
app_id="io.github.coff33ninja.trmm-mcp"
runtime_version="25.08"
work="$(mktemp -d)"
repo="$work/repo"
mkdir -p "$output_dir"

cleanup() {
  rm -rf "$work"
}
trap cleanup EXIT

if ! command -v flatpak >/dev/null 2>&1; then
  echo "flatpak is required (install the flatpak package first)." >&2
  exit 2
fi

flatpak remote-add --user --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo

build_one() {
  local flatpak_arch="$1"
  local go_arch="$2"
  local goreleaser_arch="$3"
  local server updater build_dir bundle

  if [[ -n "$dist_dir" ]]; then
    server="$dist_dir/trmm-mcp_linux_${goreleaser_arch}/trmm-mcp"
    updater="$dist_dir/trmm-mcp-update_linux_${goreleaser_arch}/trmm-mcp-update"
  else
    server="$work/trmm-mcp-$go_arch"
    updater="$work/trmm-mcp-update-$go_arch"
    local commit date ldflags
    commit="$(git rev-parse HEAD)"
    date="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    ldflags="-s -w -X github.com/coff33ninja/trmm-mcp/internal/version.Version=$version -X github.com/coff33ninja/trmm-mcp/internal/version.Commit=$commit -X github.com/coff33ninja/trmm-mcp/internal/version.Date=$date -X github.com/coff33ninja/trmm-mcp/internal/version.Dirty=false"
    GOOS=linux GOARCH="$go_arch" CGO_ENABLED=0 go build -trimpath -ldflags "$ldflags" -o "$server" ./cmd/trmm-mcp
    GOOS=linux GOARCH="$go_arch" CGO_ENABLED=0 go build -trimpath -ldflags "$ldflags" -o "$updater" ./cmd/trmm-mcp-update
  fi
  test -s "$server"
  test -s "$updater"

  flatpak install --user --noninteractive --arch="$flatpak_arch" flathub \
    "org.freedesktop.Platform//$runtime_version" \
    "org.freedesktop.Sdk//$runtime_version"

  build_dir="$work/build-$flatpak_arch"
  flatpak build-init --arch="$flatpak_arch" "$build_dir" "$app_id" \
    org.freedesktop.Sdk org.freedesktop.Platform "$runtime_version"
  mkdir -p "$build_dir/files/bin"
  install -m 0755 "$server" "$build_dir/files/bin/trmm-mcp"
  install -m 0755 "$updater" "$build_dir/files/bin/trmm-mcp-update"

  # No host filesystem, home directory, D-Bus, device, or service access.
  # Config and cache remain in Flatpak's private per-app XDG directories.
  flatpak build-finish --no-inherit-permissions --command=trmm-mcp \
    --share=network "$build_dir"
  flatpak build-export "$repo" "$build_dir" stable

  bundle="$output_dir/trmm-mcp_${version}_linux_${go_arch}.flatpak"
  flatpak build-bundle --arch="$flatpak_arch" --runtime-repo=https://dl.flathub.org/repo/flathub.flatpakrepo "$repo" "$bundle" "$app_id" stable
  test -s "$bundle"

  if [[ "$flatpak_arch" == "x86_64" ]]; then
    flatpak install --user --noninteractive --bundle "$bundle"
    actual="$(flatpak run --user "$app_id" -version)"
    [[ "$actual" == *"trmm-mcp $version"* ]] || {
      echo "Flatpak server version mismatch: $actual" >&2
      exit 1
    }
    updater_version="$(flatpak run --user --command=trmm-mcp-update "$app_id" version)"
    [[ "$updater_version" == "trmm-mcp-update $version" ]] || {
      echo "Flatpak updater version mismatch: $updater_version" >&2
      exit 1
    }
    flatpak run --user --command=sh "$app_id" -c \
      'trmm-mcp -config "$XDG_CONFIG_HOME/trmm-mcp/config.toml" -init >/dev/null'
    flatpak run --user --command=sh "$app_id" -c \
      'test -s "$XDG_CONFIG_HOME/trmm-mcp/config.toml"'

    permissions="$(flatpak info --user --show-permissions "$app_id")"
    grep -q 'shared=network;' <<< "$permissions" || {
      echo "Flatpak network permission missing: $permissions" >&2
      exit 1
    }
    if grep -Eq 'filesystems=.*(home|host)' <<< "$permissions"; then
      echo "Flatpak unexpectedly grants broad host filesystem access: $permissions" >&2
      exit 1
    fi
    flatpak uninstall --user --noninteractive --delete-data "$app_id"
  fi
  echo "Built Flatpak bundle: $bundle"
}

build_one x86_64 amd64 amd64_v1
build_one aarch64 arm64 arm64_v8.0