#!/usr/bin/env bash
set -euo pipefail

version="${1:-}"
changelog="${2:-CHANGELOG.md}"
output="${3:-dist/release-notes.md}"
if [[ -z "$version" ]]; then
  echo "usage: $0 VERSION [CHANGELOG.md] [OUTPUT.md]" >&2
  exit 2
fi
if [[ ! -f "$changelog" ]]; then
  echo "changelog not found: $changelog" >&2
  exit 1
fi
mkdir -p "$(dirname "$output")"
awk -v heading="## [$version]" '
  $0 == heading || index($0, heading " - ") == 1 { capture=1; found=1; next }
  capture && /^## / { exit }
  capture { print }
  END { if (!found) exit 3 }
' "$changelog" > "$output"
if [[ ! -s "$output" ]]; then
  echo "release section [$version] is empty." >&2
  exit 1
fi
printf 'Extracted [%s] release notes to %s\n' "$version" "$output"
