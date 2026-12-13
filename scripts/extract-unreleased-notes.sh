#!/usr/bin/env bash
set -euo pipefail

version="${1:?usage: extract-unreleased-notes.sh VERSION OUTPUT}"
output="${2:?output path is required}"
mkdir -p "$(dirname "$output")"
{
  printf 'Automated development prerelease %s, built from main.\n\n' "$version"
  awk '
    $0 == "## [Unreleased]" { capture=1; found=1; next }
    capture && /^## / { exit }
    capture { print }
    END { if (!found) exit 3 }
  ' CHANGELOG.md
} > "$output"
if ! grep -q '[^[:space:]]' "$output"; then
  echo 'No unreleased changelog content found.' >&2
  exit 1
fi
printf 'Generated development notes for %s at %s\n' "$version" "$output"
