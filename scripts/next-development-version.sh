#!/usr/bin/env bash
set -euo pipefail

version_file="${1:-VERSION}"
run_number="${GITHUB_RUN_NUMBER:?GITHUB_RUN_NUMBER is required}"
run_attempt="${GITHUB_RUN_ATTEMPT:?GITHUB_RUN_ATTEMPT is required}"
if [[ ! "$run_number" =~ ^[1-9][0-9]*$ || ! "$run_attempt" =~ ^[1-9][0-9]*$ ]]; then
  echo "GitHub run number and attempt must be positive integers." >&2
  exit 2
fi

baseline="$(tr -d '\r\n' < "$version_file" | sed 's/+.*$//')"
if [[ ! "$baseline" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-([0-9A-Za-z.-]+))?$ ]]; then
  echo "VERSION is not valid SemVer: $baseline" >&2
  exit 1
fi

major="${BASH_REMATCH[1]}"
minor="${BASH_REMATCH[2]}"
patch="${BASH_REMATCH[3]}"
prerelease="${BASH_REMATCH[5]:-}"
if [[ -n "$prerelease" ]]; then
  printf '%s.%s.%s-%s.dev.%s.%s\n' "$major" "$minor" "$patch" "$prerelease" "$run_number" "$run_attempt"
else
  next_patch=$((10#$patch + 1))
  printf '%s.%s.%s-dev.%s.%s\n' "$major" "$minor" "$next_patch" "$run_number" "$run_attempt"
fi
