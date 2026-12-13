#!/usr/bin/env bash
set -euo pipefail
tag="${1:?usage: sync-release-notes.sh TAG OWNER/REPO NOTES_FILE}"
repo="${2:?repository is required}"
notes_file="${3:?release notes file is required}"
if [[ ! "$repo" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]]; then echo "Invalid GitHub repository: $repo" >&2; exit 2; fi
if [[ ! -s "$notes_file" ]]; then echo "Release notes file is missing or empty: $notes_file" >&2; exit 1; fi
command -v gh >/dev/null || { echo "GitHub CLI (gh) is required" >&2; exit 2; }
gh release edit "$tag" --repo "$repo" --notes-file "$notes_file"
expected="$(cat "$notes_file")"
actual="$(gh release view "$tag" --repo "$repo" --json body --template '{{.body}}')"
if [[ "$actual" != "$expected" ]]; then
  echo "GitHub release notes for $tag do not match the notes file after synchronization." >&2
  diff -u <(printf '%s\n' "$expected") <(printf '%s\n' "$actual") >&2 || true
  exit 1
fi
echo "Synchronized and verified published release notes for $tag."
