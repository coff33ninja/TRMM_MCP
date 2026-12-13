#!/usr/bin/env bash
set -euo pipefail

tag="${1:?usage: verify-published-release-checksums.sh TAG OWNER/REPO}"
repo="${2:?repository is required}"

if [[ ! "$repo" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]]; then
  echo "Invalid GitHub repository: $repo" >&2
  exit 2
fi
command -v gh >/dev/null || { echo "GitHub CLI (gh) is required" >&2; exit 2; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

gh release download "$tag" --repo "$repo" --dir "$tmp"
bash "$(dirname "${BASH_SOURCE[0]}")/verify-release-checksums.sh" "$tmp"
