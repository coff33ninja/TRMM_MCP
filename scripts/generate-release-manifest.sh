#!/usr/bin/env bash
set -euo pipefail

tag="${1:?usage: generate-release-manifest.sh TAG OWNER/REPO OUTPUT}"
repo="${2:?repository is required}"
output="${3:?output path is required}"

if [[ ! "$repo" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]]; then
  echo "Invalid GitHub repository: $repo" >&2
  exit 2
fi
command -v gh >/dev/null || { echo "GitHub CLI (gh) is required" >&2; exit 2; }
command -v go >/dev/null || { echo "Go is required" >&2; exit 2; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
gh release download "$tag" --repo "$repo" --pattern checksums.txt --dir "$tmp"
go run ./cmd/release-manifest -tag "$tag" -repository "$repo" -checksums "$tmp/checksums.txt" -output "$output"
