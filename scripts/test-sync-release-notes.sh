#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin"
export MOCK_RELEASE_BODY="$work/release-body.md"
export MOCK_GH_LOG="$work/gh.log"
cat > "$work/bin/gh" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
case "${1:-} ${2:-}" in
  "release edit")
    shift 2; tag="$1"; shift
    while (($#)); do
      case "$1" in
        --repo) repo="$2"; shift 2 ;;
        --notes-file) notes="$2"; shift 2 ;;
        *) echo "unexpected gh release edit argument: $1" >&2; exit 2 ;;
      esac
    done
    printf 'edit %s %s\n' "$tag" "$repo" >> "$MOCK_GH_LOG"
    cp "$notes" "$MOCK_RELEASE_BODY"
    ;;
  "release view")
    shift 2; tag="$1"; shift
    printf 'view %s\n' "$tag" >> "$MOCK_GH_LOG"
    if [[ "${MOCK_GH_FAIL_VIEW:-0}" == 1 ]]; then echo 'mock GitHub read-back failure' >&2; exit 1; fi
    if [[ "${MOCK_GH_MISMATCH:-0}" == 1 ]]; then printf 'stale release notes\n'; else cat "$MOCK_RELEASE_BODY"; fi
    ;;
  *) echo "unexpected gh invocation: $*" >&2; exit 2 ;;
esac
MOCK
chmod +x "$work/bin/gh"
export PATH="$work/bin:$PATH"
notes="$work/release-notes.md"
printf 'Release notes fixture\n\n- MSI and package assets included.\n' > "$notes"
bash "$root/scripts/sync-release-notes.sh" v1.2.3 owner/repo "$notes" >/dev/null
cmp "$notes" "$MOCK_RELEASE_BODY"
expected_log=$'edit v1.2.3 owner/repo\nview v1.2.3'
actual_log="$(cat "$MOCK_GH_LOG")"
[[ "$actual_log" == "$expected_log" ]] || { echo 'Release notes synchronization did not update before read-back.' >&2; exit 1; }
if MOCK_GH_MISMATCH=1 bash "$root/scripts/sync-release-notes.sh" v1.2.3 owner/repo "$notes" >/dev/null 2>&1; then echo 'Synchronizer accepted a release-description mismatch.' >&2; exit 1; fi
if MOCK_GH_FAIL_VIEW=1 bash "$root/scripts/sync-release-notes.sh" v1.2.3 owner/repo "$notes" >/dev/null 2>&1; then echo 'Synchronizer accepted a failed GitHub read-back.' >&2; exit 1; fi
: > "$work/empty.md"
if bash "$root/scripts/sync-release-notes.sh" v1.2.3 owner/repo "$work/empty.md" >/dev/null 2>&1; then echo 'Synchronizer accepted an empty notes file.' >&2; exit 1; fi
echo 'Release-notes synchronization tests passed: update/read-back ordering, exact content, mismatch rejection, API failure and empty-file rejection.'
