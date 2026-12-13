# Release process

This document defines the intended release contract for `trmm-mcp`. It is the
operator and AI-agent reference for release preparation. Automation is being
introduced in phases; do not assume a step is automated until its workflow is
implemented and tested.

## Source of truth

- Git history records source changes.
- A signed-off Git tag identifies the exact source revision used for a release.
- `VERSION` contains the version for the current development/release preparation
  state. It must match the version in a release tag after removing the leading
  `v`.
- `CHANGELOG.md` is the human-maintained record of user-visible changes.
- Build metadata records the version, full/short Git commit, and UTC build time.

A release must never be built from uncommitted changes. A tag must point to the
reviewed commit that passed CI. Do not move or overwrite a published tag.

## Version policy

Use Semantic Versioning (`MAJOR.MINOR.PATCH`):

- **MAJOR**: incompatible public behaviour or interface changes.
- **MINOR**: backward-compatible functionality.
- **PATCH**: backward-compatible bug fixes and security fixes.

Prereleases use SemVer identifiers, for example `0.2.0-rc.1` and
`0.2.0-rc.2`. Git tags add the conventional `v` prefix:

- Candidate: `v0.2.0-rc.1`
- Next candidate: `v0.2.0-rc.2`
- Stable: `v0.2.0`

Do not assume a version increment from commit count alone. Review the actual
changes and compatibility impact. If the intended increment is unclear, ask the
maintainer before changing `VERSION`.

## Changelog policy

Follow Keep a Changelog. Maintain these headings as applicable:

- Added
- Changed
- Deprecated
- Removed
- Fixed
- Security

Put ongoing work under `## [Unreleased]`. Entries should be concise, user-facing,
and supported by the actual code diff, tests, or audit evidence. Avoid internal
implementation noise unless it affects users or operators.

When preparing a candidate:

1. Review all changes since the previous release (or the initial baseline).
2. Move the completed release entries from `[Unreleased]` into a section whose
   heading exactly matches the candidate version, such as
   `## [0.2.0-rc.1] - 2026-12-13`.
3. Leave a fresh, empty `[Unreleased]` section at the top for subsequent work.
4. Use the matching versioned section as the release-note excerpt. Do not
   generate release notes from commit messages alone.

For a subsequent RC, update the candidate section to the new candidate version
and date, and include only changes that are actually present in that candidate.
For the final stable release, create/rename the section to the stable version
(e.g. `## [0.2.0] - YYYY-MM-DD`) and ensure it describes the final tagged code.
The release notes must be an excerpt of that exact section, not the entire
changelog.

Do not add a versioned historical section until a release candidate is actually
being prepared. Do not claim a release exists until its GitHub release is
published and verified.

## Release channels

### Continuous integration builds

Every pull request and push to the protected development branch should run
format/test, race, vet, build, and vulnerability checks. These are validation
builds, not releases. CI may retain temporary workflow artifacts for debugging,
but must not publish a GitHub Release or mint a version tag.

### Release candidates

A candidate is created from an explicit prerelease tag such as `v0.2.0-rc.1`.
The tag-triggered workflow should:

1. Check out the exact tag commit.
2. Verify the working source's `VERSION` matches the tag after stripping `v`.
3. Verify the changelog contains the matching version section.
4. Confirm the tagged commit is reachable from `main`, then run the complete CI checks, including native Ubuntu/Windows/macOS tests, Linux race detection, vet and govulncheck.
5. Build the supported OS/architecture artifacts from that exact tag.
6. Embed version, commit and UTC build timestamp in each binary.
7. Produce SHA-256 checksums for every distributable artifact.
8. Publish a GitHub prerelease with the matching changelog section and assets.

A candidate is for validation and feedback. It must be clearly marked as a
prerelease and must not replace a stable release.

### Stable releases

A stable tag such as `v0.2.0` follows candidate review. It must point to the
approved commit, pass the same checks, and have a matching stable changelog
section. Publish a non-prerelease GitHub Release with the same artifact and
checksum discipline. The stable release must not be cut from a different or
unreviewed tree merely to make the changelog fit.

## Build artifacts

The planned release matrix is:

| Operating system | Architectures | Initial priority |
|---|---|---|
| Windows | amd64, arm64 | amd64 first; arm64 after validation |
| Linux | amd64, arm64 | both |
| macOS | amd64, arm64 | both |

GoReleaser currently produces these names:

- `trmm-mcp_VERSION_windows_amd64.zip`
- `trmm-mcp_VERSION_windows_arm64.zip`
- `trmm-mcp_VERSION_linux_amd64.tar.gz`
- `trmm-mcp_VERSION_linux_arm64.tar.gz`
- `trmm-mcp_VERSION_darwin_amd64.tar.gz`
- `trmm-mcp_VERSION_darwin_arm64.tar.gz`
- `checksums.txt` (SHA-256 for all six archives)

A local clean snapshot successfully cross-compiled all six targets and verified
all checksums. CI additionally runs native tests/builds on Ubuntu, Windows and
macOS runners, while the Linux race detector runs on Ubuntu. Cross-compilation
is not proof of runtime support on every architecture: candidate feedback and
native testing should be reviewed before declaring every architecture stable.
Package a concise README/config example with each archive.

## Build identity

Each executable should report:

- semantic version, including prerelease suffix where applicable;
- Git commit identifier;
- UTC build timestamp;
- clean/dirty source-tree state for local builds.

The same identity is shown by the executable's `-version` command and the
MCP `trmm_server_info` tool, so a connected assistant can identify the exact
server build without shell access.

Examples:

```text
trmm-mcp 0.2.0-rc.1 (a1b2c3d, 2026-12-13T12:00:00Z)
trmm-mcp 0.2.0 (d4e5f6a, 2026-12-14T09:30:00Z)
```

Local builds from a dirty or untagged tree must be clearly identifiable as
local/development builds. Release builds must be reproducible from the tag and
must not silently fall back to a hardcoded version.

## Permissions and safety

- CI workflows use the minimum GitHub token permissions required.
- Test workflows use read-only repository permissions.
- Release publishing requires `contents: write` only in the release job.
- Do not expose Tactical RMM credentials or local config to CI.
- Do not run live Tactical integration tests in release CI unless a separate,
  explicitly configured and approved secret environment exists. Normal release
  validation must not make changes to customer machines.
- Never publish or create tags without explicit maintainer approval.
- Do not force-push, move tags, delete releases, or overwrite assets as a routine
  retry strategy. Diagnose and correct the workflow first.

## Release checklist

- [ ] Confirm intended SemVer increment and release scope.
- [ ] Review `git status` and the complete diff; no unrelated changes included.
- [ ] Confirm no credentials, local config, or machine-specific files are tracked.
- [ ] Update `VERSION` to the exact candidate/stable version.
- [ ] Update `CHANGELOG.md` with the matching release section and fresh `[Unreleased]` section.
- [ ] Run `gofmt`, `go test ./...`, `go vet ./...`, production build, and `govulncheck ./...`.
- [ ] Confirm GitHub Actions passes, including Linux `go test -race ./...`.
- [ ] Confirm the tag points to the reviewed, CI-passing commit.
- [ ] Build and inspect all intended platform artifacts.
- [ ] Verify embedded version, commit and build timestamp.
- [ ] Verify SHA-256 checksums.
- [ ] Review the generated release-note excerpt against the changelog.
- [ ] Obtain explicit approval before creating/pushing the tag or publishing.
- [ ] After publishing, verify release classification, assets, checksums and notes.
- [ ] Record the final tag, commit, workflow run and artifact list.

## Current implementation status

- Phase 1 documentation and version baseline: complete.
- Phase 2 build provenance and version validation: implemented and tested locally. `scripts/build.ps1` reads `VERSION`, embeds version/commit/UTC timestamp/dirty status, and supports clean-tree and exact-tag guards. The version formatter has unit tests, and `trmm_server_info` reports the running MCP build identity.
- Phase 3 packaging: `.goreleaser.yaml` validated with GoReleaser v2.20.6. A clean isolated snapshot built all six Windows/Linux/macOS AMD64/ARM64 targets, produced ZIP/TAR.GZ archives and SHA-256 checksums, and passed checksum verification. The Windows AMD64 artifact was executed to verify embedded build identity.
- Phase 4 release automation: `.github/workflows/release.yml` validates tag/version/changelog consistency, runs Linux race tests, vet and govulncheck, extracts the exact Keep a Changelog section outside the GoReleaser clean directory, and publishes with pinned GoReleaser v2.20.6. Workflow syntax passes actionlint.
- Release validation helpers: `scripts/check-release.sh` validates SemVer, VERSION, changelog section, clean source and exact tag commit. `scripts/extract-release-notes.sh` extracts only the matching version section. Both passed positive/negative fixture tests.
- CI workflow includes Go formatting, race tests, vet, build and pinned govulncheck.
- Main-branch CI passed twice, including run `49103390564` for the candidate-preparation commit. The first candidate tag `v0.1.0-rc.1` passed all validation and six-target build steps, but its publication attempt failed because the workflow passed an unresolved `${RUNNER_TEMP}` literal to GoReleaser. No GitHub release was created. The corrected workflow uses the resolved `${{ runner.temp }}` context; `0.1.0-rc.2` is prepared as the next candidate.
