#!/usr/bin/env bash
set -euo pipefail

asset_dir="${1:?usage: verify-release-checksums.sh DOWNLOADED_ASSET_DIRECTORY}"
checksums="$asset_dir/checksums.txt"

if [[ ! -s "$checksums" ]]; then
  echo "Release checksum file is missing or empty: $checksums" >&2
  exit 2
fi

# Release assets are downloaded into one directory. A path prefix here means
# the checksum was generated from a build workspace path rather than an asset
# basename, and would fail for users downloading the release normally.
if grep -Eq '^[[:xdigit:]]{64}[[:space:]]+[^[:space:]]*/' "$checksums"; then
  echo "Release checksums must contain asset basenames, not directory paths." >&2
  exit 1
fi

(cd "$asset_dir" && sha256sum --check --strict checksums.txt)
