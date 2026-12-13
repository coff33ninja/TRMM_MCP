#!/usr/bin/env bash
set -euo pipefail

app_id="io.github.coff33ninja.trmm-mcp"
work="$(mktemp -d)"
trap 'flatpak uninstall --user --noninteractive --delete-data "$app_id" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

bash scripts/build-flatpak.sh 0.1.0 "$work/0.1.0"
bash scripts/build-flatpak.sh 0.1.1 "$work/0.1.1"

bundle0="$work/0.1.0/trmm-mcp_0.1.0_linux_amd64.flatpak"
bundle1="$work/0.1.1/trmm-mcp_0.1.1_linux_amd64.flatpak"
flatpak install --user --noninteractive --bundle "$bundle0"
actual="$(flatpak run --user "$app_id" -version)"
[[ "$actual" == *"trmm-mcp 0.1.0"* ]] || { echo "Initial Flatpak install mismatch: $actual" >&2; exit 1; }
flatpak run --user --command=sh "$app_id" -c \
  'trmm-mcp -config "$XDG_CONFIG_HOME/trmm-mcp/config.toml" -init >/dev/null'

# Reinstall the newer bundle through Flatpak. App-private config must survive.
flatpak install --user --noninteractive --bundle --reinstall "$bundle1"
actual="$(flatpak run --user "$app_id" -version)"
[[ "$actual" == *"trmm-mcp 0.1.1"* ]] || { echo "Flatpak upgrade mismatch: $actual" >&2; exit 1; }
updater="$(flatpak run --user --command=trmm-mcp-update "$app_id" version)"
[[ "$updater" == "trmm-mcp-update 0.1.1" ]] || { echo "Flatpak updater mismatch: $updater" >&2; exit 1; }
flatpak run --user --command=sh "$app_id" -c \
  'test -s "$XDG_CONFIG_HOME/trmm-mcp/config.toml"'

flatpak uninstall --user --noninteractive --delete-data "$app_id"
echo "Flatpak lifecycle passed: install, bundle reinstall/upgrade, config persistence and uninstall."