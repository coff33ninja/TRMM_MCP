#!/usr/bin/env bash
set -euo pipefail

tag="${1:-${GITHUB_REF_NAME:-}}"
if [[ -z "$tag" ]]; then
  echo "usage: $0 vMAJOR.MINOR.PATCH[-PRERELEASE]" >&2
  exit 2
fi

if [[ ! "$tag" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$ ]]; then
  echo "invalid SemVer release tag: $tag" >&2
  exit 1
fi

tag_version="${tag#v}"
file_version="$(tr -d '\r\n' < VERSION)"
if [[ "$file_version" != "$tag_version" ]]; then
  echo "VERSION ($file_version) does not match tag ($tag_version)." >&2
  exit 1
fi

if ! grep -Fqx "## [$tag_version]" CHANGELOG.md &&    ! grep -Fq "## [$tag_version] - " CHANGELOG.md; then
  echo "CHANGELOG.md has no dated or undated section for [$tag_version]." >&2
  exit 1
fi

if [[ "$tag_version" != *-* ]]; then
  readiness_file="docs/STABLE_RELEASE_READINESS.md"
  if [[ ! -f "$readiness_file" ]] || ! grep -Fqx "Status: READY" "$readiness_file"; then
    echo "stable release blocked: $readiness_file must contain the exact line 'Status: READY' after the final audit." >&2
    exit 1
  fi
fi

if [[ -n "$(git status --porcelain)" ]]; then
  echo "release source tree is not clean." >&2
  git status --short >&2
  exit 1
fi

tag_commit="$(git rev-list -n 1 "$tag")"
head_commit="$(git rev-parse HEAD)"
if [[ "$tag_commit" != "$head_commit" ]]; then
  echo "checked-out HEAD does not match tag $tag." >&2
  exit 1
fi

echo "Release source validated: $tag at $head_commit"
