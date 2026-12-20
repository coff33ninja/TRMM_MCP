# Release process

This document defines the release contract for the independent `trmm-mcp`
project. The project is not affiliated with or an official product of Tactical
RMM; the current Tactical API adapter is one integration. See
[`PROJECT_VISION.md`](PROJECT_VISION.md) for product identity and the longer-term
native packaging, installer, update and release-intelligence architecture.
This is the operator and AI-agent reference for release preparation. Do not
assume a planned feature is available until its implementation and tests exist.

## Source of truth

- Git history records source changes.
- A signed-off Git tag identifies the exact source revision used for a release.
- `VERSION` contains the current SemVer release line. The automatic development
  workflow preserves an existing prerelease identifier and appends a unique
  `.dev` run suffix; for a stable baseline it increments the patch and adds a
  unique `-dev` suffix. Manually created RC/stable tags must still match
  `VERSION` exactly after removing the leading `v`.
- `CHANGELOG.md` is the human-maintained record of user-visible changes.
- Build metadata records the version, full/short Git commit, and UTC build time.

A release must never be built from uncommitted changes. A tag must point to the
reviewed commit that passed CI. Do not move or overwrite a published tag.

## Version policy

Use Semantic Versioning (`MAJOR.MINOR.PATCH`):

- **MAJOR**: incompatible public behaviour or interface changes.
- **MINOR**: backward-compatible functionality.
- **PATCH**: backward-compatible bug fixes and security fixes.

Prereleases use SemVer identifiers, for example `0.2.0-rc.1`,
`0.2.0-rc.2`, and automated development builds such as
`0.2.0-rc.2.dev.104.1`. Git tags add the conventional `v` prefix:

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

### Automatic development prereleases

Every successful push to `main` automatically publishes a uniquely versioned
GitHub development prerelease, but only after the Linux test/race/vet/build/
vulnerability job and the native Ubuntu, Windows and macOS test/build matrix
have all passed. Pull requests never publish releases.

The workflow derives its version from `VERSION` and appends a unique run
identifier. If `VERSION` is already a prerelease, it appends `.dev.RUN_NUMBER.RUN_ATTEMPT`
(for the current `0.1.0-rc.2` baseline, the result looks like
`0.1.0-rc.2.dev.104.1`, which sorts after RC.2 under SemVer). If `VERSION` is a
stable version, it increments the patch component and adds
`-dev.RUN_NUMBER.RUN_ATTEMPT` (for example, `0.1.1-dev.104.1` after `0.1.0`).
It creates and pushes that tag from the exact tested commit,
then builds direct binaries and Linux packages, generates checksums, creates a
machine-readable release manifest, and signs/verifies that manifest using
GitHub OIDC and Cosign. Development releases are always prereleases and are
never marked as the latest release. Windows MSI packages for AMD64 and ARM64 are built and attached in this channel. Development release notes are extracted from `[Unreleased]` in the
changelog.

A failed validation job cannot create a tag or publish a release. If packaging
or signing fails after the tag is created, the run is failed and the tag is
retained for auditability; a subsequent workflow run receives a new unique
version. Do not move or delete the failed run's tag as a routine retry.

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

## Release security controls

The tagged release workflow applies the `stable-release` GitHub Environment only to stable SemVer tags. That environment requires a reviewer approval and has administrator bypass disabled. The repository currently has one collaborator, its owner; that owner is the configured reviewer and self-review is permitted. Add a second trusted repository collaborator and update the environment reviewer list if an independent second-person approval is required.

The repository ruleset `Protect version tags from updates and deletion` is active for `refs/tags/v*`. It blocks updates and deletion of version tags and has no bypass actors. New version tags can still be created by the validated release workflows.

The development publication job and tagged-release publication job share the global concurrency group `trmm-mcp-release-publication` with `cancel-in-progress: false`. This serializes writes to GitHub Releases, assets, checksums and manifests across both workflows without cancelling an active publication.

Every GitHub Action referenced by repository workflows is pinned to a verified full commit SHA. The human-readable version comment is informational; the immutable SHA is the executable reference. `scripts/check-release.sh` additionally blocks stable tags unless `docs/STABLE_RELEASE_READINESS.md` contains the exact `Status: READY` marker after the final audit. RC and development prereleases can still be used while stable readiness remains NOT READY.

## Build artifacts and native packaging

The already-published `v0.1.0-rc.2` remains an archive-based historical
candidate. The updated pipeline removes ZIP/TAR archives for subsequent
releases and publishes direct executable assets plus native packages:

| Platform | Artifacts | Release channel |
|---|---|---|
| Windows AMD64/ARM64 | Standalone `.exe` | Stable and prerelease |
| Windows AMD64/ARM64 | Per-user MSI | Stable and prerelease |
| Linux AMD64/ARM64 | Standalone binary, `.deb`, `.rpm` | Stable and prerelease |
| Linux AMD64/ARM64 | Flatpak CLI bundle | Development prereleases and stable/RC releases; not Flathub |
| macOS AMD64/ARM64 | Standalone binary | Stable and prerelease |
| macOS AMD64/ARM64 | Unsigned `.pkg` installer | Stable only |

GoReleaser uses the `binary` format for direct executable assets. Each
supported OS/architecture pair publishes one `trmm-mcp` executable with the MCP server and signed-update CLI integrated. Linux DEB/RPM, Flatpak and macOS PKG installers package that core executable. Windows MSI packages additionally bundle the architecture-matched `trmm-mcp-setup.exe` helper, built from the separate `client-installer/` Go module. nFPM
builds the Linux packages. `nfpm.msi.yaml` and
`scripts/package-msi.sh` create per-user MSI packages using pinned nFPM
v2.49.2. MSI packages install both executables and documentation under the
current user's Programs directory. The MSI is currently unsigned with Authenticode; the signed release manifest and SHA-256 checksum protect artifact identity but do not remove Windows SmartScreen warnings. They do not create a service, alter firewall
rules, register AI clients, or write credentials. Windows Installer accepts only a three-part numeric ProductVersion. The MSI uses the numeric x.y.z base of the full SemVer release as its ProductVersion, while nFPM retains the full prerelease identity for unique ProductCodes. Its allow_same_version upgrade policy is lifecycle-tested so successive development releases and the final stable release can replace one another safely.

The GoReleaser snapshot build was locally validated for all six direct binaries
and all four Linux packages. The x64 and ARM64 MSI packages were generated; the
x64 MSI was installed, upgraded from 0.1.0 to 0.1.1, and uninstalled
successfully. The CI workflow now exercises Windows MSI install, major upgrade, repair and uninstall on disposable runners, including MSI payload inspection and execution/version checks for the bundled AI-client helper; it also tests Linux DEB/RPM install, upgrade and removal. Run `49139423098` passed the Windows MSI, Linux DEB/RPM and Flatpak, and macOS PKG lifecycle suites. The first successful main-branch run (`49114122324`) published
the six direct binaries, four Linux packages, checksums, signed manifest and
Sigstore bundle. All 12 checksummed artifacts were downloaded and verified.
The core server and updater CLI are now one executable; no separate updater binaries or package payloads are published. As of 2026-12-15, the latest published automatic prerelease is `v0.1.0-rc.2.dev.34.1`. It contains 17 assets: six direct binaries, four Linux DEB/RPM packages, two Flatpak bundles, two Windows MSI packages, checksums, a release manifest and its Sigstore bundle. CI run `49524592742` from commit `3b3d5d13bcca74d92e9e8bf461e56fff4b6231d9` completed successfully, including the automatic prerelease publication job. No stable release has been published as of this date. macOS PKG remains stable-only.

Flatpak bundle generation is implemented in `scripts/build-flatpak.sh` and
included in CI/release automation. It packages AMD64/ARM64 CLI bundles with
network-only permissions and app-private XDG configuration. The lifecycle
suite passed in run `49139423098`; both bundles are published in development
prereleases and included in stable/RC release automation. They are not on
Flathub. Package-managed updates use Flatpak's own install/reinstall
mechanism, never binary replacement. See [`FLATPAK.md`](FLATPAK.md). A
macOS PKG packages are built for both architectures on stable tags and
install the server/updater under `/usr/local/bin`. They are currently unsigned
and not notarized; Apple Developer ID signing remains pending. No public
Homebrew tap is published; that distribution channel remains deferred. See
[`MACOS.md`](MACOS.md).

Application identity assets are part of the packaging contract. Windows server builds
embed the multi-resolution ICO as a PE icon resource. Linux DEB/RPM and Flatpak
include the shared hicolor PNG/SVG set and AppStream metadata. macOS PKG remains
a CLI package, so the ICNS export is retained for a future `.app` wrapper rather
than installed as an unused system file. CI validates the source formats and
cross-builds both Windows architectures with their resources.

Every distributable must have a SHA-256 entry and map to the same immutable
tagged source. The release workflow appends MSI, macOS PKG and Flatpak checksums to
GoReleaser's checksum file, uploads those assets, then generates and signs
the release manifest.

## Installer lifecycle validation

Installer Tests run only on disposable GitHub-hosted runners. They must not
install packages onto a developer workstation or a managed endpoint.

- **Windows MSI:** the lifecycle test builds two development prereleases, their matching stable release, and the next stable version. It installs into the default per-user directory, verifies Windows Installer registration, exercises same-version prerelease upgrades and prerelease-to-stable replacement, then tests a stable major upgrade, repair after deleting the updater executable, and uninstall.
- **Linux DEB/RPM:** `scripts/test-linux-package-lifecycle.sh` uses `dpkg` and
  `rpm` to install, upgrade and remove each package on Ubuntu.
- **Flatpak:** `scripts/build-flatpak.sh` creates AMD64 and ARM64 bundles with
  network-only permissions. `scripts/test-flatpak-lifecycle.sh` tests install,
  bundle reinstall/upgrade, app-private config persistence and removal on the
  native x86_64 runner.
- **macOS PKG:** `scripts/build-macos-pkg.sh` builds stable-only AMD64/ARM64
  installers. `scripts/test-macos-pkg-lifecycle.sh` tests native-architecture
  install, upgrade, reinstall and removal. The package remains unsigned and
  not notarized until Apple signing credentials are configured.
## Machine-readable release metadata

Schema version 1 is defined in
[`release-manifest.schema.json`](release-manifest.schema.json). The Go model
and validator live in `internal/releases`; the generator is
`cmd/release-manifest`, with a thin workflow wrapper at
`scripts/generate-release-manifest.sh`.

After GoReleaser publishes the tagged binaries and `checksums.txt`, the release
workflow downloads the checksum asset, fetches the exact GitHub release
metadata, resolves the full commit for the tag, generates
`release-manifest.json`, validates its fields and SHA-256 entries, and attaches
it to that same release. A manifest is rejected if its tag/version, channel,
commit, artifact names, URLs or checksums do not validate.

The manifest records project/component, SemVer version and channel, tag, full
commit, publication time, source/release/changelog URLs, release notes, and
artifact names/formats/platforms/architectures/download URLs/sizes/SHA-256
hashes. The schema is versioned independently from the binary.

The MCP server exposes read-only `project_info`, `release_latest`,
`release_history`, `release_notes` and `update_check` tools. The latest
release response includes the manifest when present and validates it against
GitHub's release tag and prerelease channel. Update checks compare SemVer
versions and never download or install anything.

The historical `v0.1.0-rc.2` release predates signed manifests and remains
unchanged. The earlier `v0.1.0-rc.2.dev.27.1` release remains the documented
end-to-end signer-identity and published-checksum verification record. As of
2026-12-15, the latest published development release is
`v0.1.0-rc.2.dev.34.1`, from commit
`3b3d5d13bcca74d92e9e8bf461e56fff4b6231d9`; its successful CI run
`49524592742` published 17 assets, including 14 payloads, checksums, a release
manifest and a Sigstore bundle. The tagged RC/stable workflow contains the
same release-note synchronization and signing sequence; a tagged run remains
the final end-to-end validation for that separate workflow.

### Latest verified development release (2026-12-20)

The successful main-branch workflow run `50679683190` published
`v0.1.0-rc.2.dev.38.1` from commit
`9515adf04add9ce7abc786afdbdb2666b24aeb7b`. All workflow jobs completed
successfully, including native platform validation, Linux race/vet/security
checks, packaging, release publication, manifest signing and published-asset
checksum verification. The Windows AMD64 MSI was downloaded and independently
matched against the GitHub asset digest and the release `checksums.txt`.

The separate `client-installer` module remains a distinct Go module and is built independently, but its Windows helper is bundled inside both AMD64 and ARM64 MSI packages rather than published as a separate release asset. The MSI includes the MIT License as its interactive install-UI license, the current changelog, project notice, and user/operator documentation. The helper provides an interactive documentation menu and requires separate license acceptance and project-notice acknowledgement before applying client registrations. The MSI lifecycle test verifies the license dialog, documentation payload, helper presence and version through install, upgrade, repair and uninstall.

The repository is public. Standalone MCP deployments can request release
metadata without authentication within GitHub's rate limits. An optional
`TRMM_RELEASE_GITHUB_TOKEN` with read-only access can raise those limits; the
token is used only for GitHub API reads and is never included in tool results
or logs.

The embedded `trmm-mcp update` CLI verifies the Sigstore manifest, selects the host's portable core binary, checks its SHA-256 and embedded build identity, and stages it after explicit `--yes` approval. Windows portable EXE activation is separately available with signature re-verification and rollback. MSI, DEB, RPM, PKG and Flatpak installations use their native installers or package managers. See
[`UPDATE_AGENT_SPEC.md`](UPDATE_AGENT_SPEC.md) and
[`PROJECT_VISION.md`](PROJECT_VISION.md).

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
- Release publishing requires `contents: write` only in the development-release and tagged-release jobs; validation jobs remain read-only.
- Do not expose Tactical RMM credentials or local config to CI.
- Do not run live Tactical integration tests in release CI unless a separate,
  explicitly configured and approved secret environment exists. Normal release
  validation must not make changes to customer machines.
- Automatic `-dev` tags are created only by the successful main-branch release job described above. Manual RC and stable tags still require explicit maintainer approval. Never manually move, overwrite or delete a published tag.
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
- [ ] Verify SHA-256 checksums for every binary, package, manifest and signature bundle.
- [ ] Verify the manifest Sigstore bundle against the exact repository/workflow/tag identity and GitHub OIDC issuer.
- [ ] Confirm the Windows MSI signing status is accurately disclosed; the current packages are unsigned.
- [ ] Review the generated release-note excerpt against the changelog.
- [ ] For manual RC/stable releases, obtain explicit approval before creating/pushing the tag or publishing. Main-branch development prereleases are automated after CI.
- [ ] After publishing, verify release classification, assets, checksums and notes.
- [ ] Record the final tag, commit, workflow run and artifact list.

## Current implementation status

- **Build provenance:** `VERSION` is the local build input. `scripts/build.ps1` embeds version, Git commit, UTC timestamp and dirty status, and supports clean-tree and exact-tag guards. The version formatter and MCP server-info build identity have regression tests.
- **Direct binaries and Linux packages:** GoReleaser v2.20.6 builds six direct Windows/Linux/macOS AMD64/ARM64 binaries and four Linux DEB/RPM packages. ZIP/TAR archives are not the preferred release format.
- **Windows MSI:** per-user AMD64/ARM64 MSI packages are built for development prereleases, RCs and stable tags. The full SemVer release identity is retained while the numeric MSI ProductVersion uses its x.y.z base; same-version upgrades are enabled for distinct release identities. The disposable Windows CI lifecycle test covers two same-version prereleases, prerelease-to-stable replacement, a stable major upgrade, repair and uninstall. MSI packages remain unsigned by Authenticode.
- **Linux DEB/RPM:** disposable Ubuntu CI tests passed package installation, upgrade and removal through `dpkg` and `rpm`.
- **Flatpak:** AMD64/ARM64 CLI bundles are built with network-only permissions and app-private configuration. CI passed bundle creation, install, upgrade/reinstall, configuration persistence, permission checks and uninstall. The first automatic development release containing Flatpak is `v0.1.0-rc.2.dev.18.1`; bundles are also included in tagged RC/stable automation. They are not published on Flathub.
- **macOS PKG:** stable-only AMD64/ARM64 packages install the single `trmm-mcp` executable under `/usr/local/bin`. Native macOS CI passed install, upgrade, reinstall/repair and uninstall. Packages are currently unsigned and not notarized; Apple Developer ID signing remains pending.
- **Release integrity:** successful main-branch CI publishes uniquely versioned development prereleases. Both development and tagged-release workflows generate a manifest covering every distributable, append checksums using exact asset basenames, sign with Cosign keyless GitHub OIDC, verify the expected repository/workflow identity, and attach the manifest plus Sigstore bundle. Run `49147533311` passed after the release-note synchronization change and published `v0.1.0-rc.2.dev.27.1` from commit `2f842182aa866e837b52b7ea0950f8d05ba8c211`. The release contains 17 assets, including 14 distributable payloads and the checksums, signed manifest and Sigstore bundle.
- **Installer lifecycle CI:** `scripts/test-msi-lifecycle.ps1`, `scripts/test-linux-package-lifecycle.sh`, `scripts/test-flatpak-lifecycle.sh` and `scripts/test-macos-pkg-lifecycle.sh` run only on disposable GitHub-hosted runners. They must never install packages on a developer workstation or a managed endpoint.
- **Update activation:** the embedded update CLI verifies and stages signed portable binaries. Explicit Windows portable EXE activation re-verifies the manifest, rejects MSI-managed and standard Program Files installs, retains a rollback copy and restores the prior executable if post-swap version/commit verification fails. MSI/DEB/RPM/PKG/Flatpak updates remain the responsibility of their native installer/package manager.
- **Deferred distribution/signing:** Authenticode signing, Apple Developer ID signing/notarization, a public Homebrew tap, and Flathub publication remain deferred. The GitHub-hosted Flatpak bundles are available directly from releases.
