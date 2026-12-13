#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/assets"
printf 'flatpak fixture payload\n' > "$work/assets/example.flatpak"

(cd "$work/assets" && sha256sum example.flatpak > checksums.txt)
bash "$root/scripts/verify-release-checksums.sh" "$work/assets" >/dev/null

printf 'flatpak fixture payload\n' > "$work/assets/example.flatpak"
hash="$(sha256sum "$work/assets/example.flatpak" | cut -d' ' -f1)"
printf '%s  dist/example.flatpak\n' "$hash" > "$work/assets/checksums.txt"
if bash "$root/scripts/verify-release-checksums.sh" "$work/assets" >/dev/null 2>&1; then
  echo 'Verifier accepted a dist/-prefixed checksum path.' >&2
  exit 1
fi

printf '%s  example.flatpak\n' "$hash" > "$work/assets/checksums.txt"
printf 'tampered\n' >> "$work/assets/example.flatpak"
if bash "$root/scripts/verify-release-checksums.sh" "$work/assets" >/dev/null 2>&1; then
  echo 'Verifier accepted an asset with a mismatched SHA-256.' >&2
  exit 1
fi

echo 'Release checksum verifier tests passed: valid assets, path-prefix rejection and hash mismatch rejection.'
