# TRMM_MCP Security & Engineering Audit

- Audit date: 2026-12-13
- Repository: `coff33ninja/TRMM_MCP` (recorded as private in the original audit; public as of 2026-12-15)
- Working directory: `E:\SCRIPTS\Utilities\TRMM_MCP`
- Baseline commit: `bb66c68` (`Initial commit: Tactical RMM MCP server`)
- Scope: current working tree, Go configuration/client/server code, MCP tool registration, tests, build, Git hygiene and HTTP transport.
- Initial audit was read-only: no source changes, staging, commits or pushes.

## Executive summary

The project builds and its ordinary Go test suite passes. `go vet ./...`, Go formatting inspection and `git diff --check` also passed. The Windows race-test build failed because the Zig/Windows linker could not resolve ThreadSanitizer symbols (`WaitOnAddress`, `WakeByAddressSingle`, `WakeByAddressAll`); this is an environment/toolchain limitation, not evidence of an application race. `govulncheck` is installed and the final scan under Go 1.27.5 reports zero vulnerabilities.

The initial high-risk HTTP exposure and API redirect concerns have been addressed. MCP HTTP routes now support bearer authentication, non-loopback listeners require a strong token, and the API client refuses redirects. Write tools are read-only by default. The vulnerability scan is now clean after updating the Go toolchain and `golang.org/x/sys`; the Windows race-test linker limitation remains.

## Findings register

### SEC-001: HTTP MCP endpoint has no authentication

- Severity: High
- Area: `cmd/trmm-mcp/main.go`, `runHTTP`
- Initial evidence: `/mcp` and `/mcp/` were mounted directly without authentication middleware. This has been corrected in Phase 2.
- Impact: A caller able to reach the endpoint can invoke every exposed MCP tool. With write tools enabled, this may include remote commands, scripts, reboots, updates and service actions, subject to the Tactical API user's permissions.
- Current mitigation: bearer-token middleware protects `/mcp` and `/mcp/`; non-loopback binds require a token of at least 32 characters. `/healthz` remains public and returns only a liveness response. Loopback binds may omit the token.
- Remediation completed: added `server.http_auth_token` and `TRMM_HTTP_AUTH_TOKEN`, constant-time bearer-token comparison, non-loopback bind validation, and tests for missing/invalid/valid credentials and bind policy.
- Status: FIXED in Phase 2.

### SEC-002: API key may be exposed through HTTP redirects

- Severity: High
- Area: `internal/trmm/client.go`, `New`
- Initial evidence: The client used `http.Client` without a custom `CheckRedirect`. This has been corrected by disabling automatic redirects.
- Impact: A compromised or misconfigured API endpoint could redirect a request to another origin and risk forwarding the API key.
- Remediation: Enforce same-origin redirects (scheme, hostname and effective port) or disable redirects. Add an `httptest` regression test proving a second origin never receives the API key.
- Status: FIXED in Phase 1.

### SEC-003: Secret/config ignore coverage was weakened

- Severity: Medium
- Area: `.gitignore`
- Initial evidence: The earlier working-tree rules omitted `.env`, `.env.local`, `config.toml`, and arbitrary `*.local.toml`. These protections have been restored.
- Impact: Developers may accidentally stage credentials or machine-specific configuration.
- Remediation: Restore `.env` and `.env.*` protection (optionally except `.env.example`), `config.toml`, and `*.local.toml`. Verify with `git check-ignore` and confirm no secret-like files are tracked.
- Status: FIXED in Phase 1.

### SEC-004: Write tools are enabled by default

- Severity: Medium
- Area: `internal/config/config.go`, `config.example.toml`, `README.md`
- Initial evidence: `config.Default()` and the example config originally set `AllowWrite: true`. They now default to false.
- Impact: A fresh setup exposes state-changing operations unless the operator explicitly opts out. This increases the impact of accidental invocation or an exposed MCP endpoint.
- Remediation: Default to read-only (`false`) in code and generated/example config. Require explicit `allow_write = true` or `TRMM_ALLOW_WRITE=true` to enable write operations. Update tests and documentation.
- Status: FIXED in Phase 1.

### REL-001: Site agent counts can silently display zero

- Severity: Medium (correctness/reliability)
- Area: `internal/server/tools_fleet.go`, `toolListSites`
- Initial evidence: `toolListSites()` ignored `decodeAgentList(ctx)` errors and displayed zero. It now displays `unknown` and a diagnostic note when the count source is unavailable.
- Impact: Users may mistake unavailable counts for genuinely empty sites.
- Remediation: Propagate the secondary request error or display counts as unavailable. Add a test where the site request succeeds and the agent request fails.
- Status: FIXED in Phase 3.

### QA-001: Race detector unavailable in current Windows toolchain

- Severity: Informational
- Evidence: `go test -race ./...` failed during linking with unresolved ThreadSanitizer Windows symbols from Zig/LLD.
- Remediation: Run race tests in a supported Linux CI runner or repair/update the Windows C toolchain. Do not treat this as a passing race check.
- Status: BLOCKED in current Windows toolchain; `go test -race ./...` cannot link because the installed Zig/LLD import libraries lack `WaitOnAddress`, `WakeByAddressSingle` and `WakeByAddressAll`. WSL is not installed. A GitHub Actions Ubuntu workflow has been added to run `go test -race`; its first successful run is pending because the workflow has not yet been pushed.

### QA-002: Dependency vulnerability scan

- Severity: Informational
- Initial evidence: `govulncheck` was not installed. It has since been installed and run after updating the toolchain and `golang.org/x/sys`.
- Remediation: Updated Go from 1.27.4 to 1.27.5 and `golang.org/x/sys` from 0.41.0 to 0.44.0. The final `govulncheck ./...` run reported no vulnerabilities.
- Status: FIXED; final `govulncheck ./...` returned zero vulnerabilities after the Go and `golang.org/x/sys` updates.

## Verified baseline

| Check | Result |
|---|---|
| `go test ./...` | PASS |
| `go vet ./...` | PASS |
| `go build -trimpath -o NUL ./cmd/trmm-mcp` | PASS |
| `gofmt -l` across Go files | No files reported |
| `git diff --check` | PASS |
| `go test -race ./...` | BLOCKED by Windows Zig/ThreadSanitizer linker symbols |
| `govulncheck ./...` | PASS; zero vulnerabilities under Go 1.27.5 |

## Phased remediation plan

### Phase 0: Preserve audit record

- [x] Create this audit register in the repository.
- [x] Keep this file updated as fixes are implemented and verified.

### Phase 1: Safe defaults and API client hardening (COMPLETE)

- [x] SEC-002: Disabled automatic redirects; added cross-origin credential-leak regression test.
- [x] SEC-003: Restored `.env*`, `config.toml`, `*.local.toml` and secret-file ignore patterns; verified representative paths.
- [x] SEC-004: Made write tools opt-in by default; updated tests, generated/example config and README.
- [x] Validation: `go test ./...`, `go vet ./...`, `go build -trimpath -o NUL ./cmd/trmm-mcp`, and `git diff --check` all PASS.

### Phase 2: HTTP transport security (COMPLETE)

- [x] SEC-001: Implemented HTTP bearer-token authentication.
- [x] Non-loopback listeners require a bearer token of at least 32 characters.
- [x] Added tests for missing, invalid and valid tokens, short-token rejection and loopback/non-loopback bind policy.
- [x] Updated generated/example config, README and security notes.

### Phase 3: Fleet reporting correctness (COMPLETE)

- [x] REL-001: Site agent counts now show `unknown` with an explanatory error note when the agent list cannot be retrieved.
- [x] Added regression test for a successful site response with a failed agent-list request; full validation passed.

### Phase 4: Release readiness

- [x] Run dependency vulnerability scanning; final scan reports zero vulnerabilities.
- [ ] Run race tests in a supported environment; Windows Zig/LLD linker limitation remains.
- [x] Reviewed live integration tests (opt-in, credential-gated, 5-minute timeout; write-path test requires explicit `TRMM_LIVE_WRITE=1`) and release script. Fixed the `-Race` build branch so it retains version ldflags; added Ubuntu CI for race tests, vet, build and govulncheck.
- [x] Re-audited Git status and secret exclusions: no secret-like paths are tracked; `.env.example` is allowed; all representative secret/config paths are ignored.
- [ ] Only stage, commit or push after explicit operator approval.

## Change-control rules

- Preserve all pre-existing working-tree modifications and untracked user files.
- Do not reset, clean, stash, stage, commit or push without explicit approval.
- Implement one phase at a time; update this document with changes, test results and remaining risks before moving to the next phase.
- Keep credentials, live config and machine-specific files out of version control.

## Remediation log

### 2026-12-13: Phase 1 completed

- SEC-002: HTTP redirects are no longer followed by the Tactical API client. A regression test verifies a redirect destination never receives `X-API-KEY`.
- SEC-003: `.gitignore` now excludes `.env`, `.env.*`, `config.toml`, `config.local.toml`, `*.local.toml`, `trmm-mcp.toml`, `API_KEY.txt` and `*.key`. `.env.example` is explicitly exempted as a safe template. `git check-ignore -q .env.example` returns not-ignored; representative secret/config paths return ignored.
- SEC-004: Built-in defaults, generated config and `config.example.toml` now use `allow_write = false`. The README says write tools appear only after explicit opt-in.
- Regression coverage: `TestRedirectDoesNotForwardAPIKey`; config default assertion updated.
- Validation: `go test ./...` PASS; `go vet ./...` PASS; `go build -trimpath -o NUL ./cmd/trmm-mcp` PASS; `gofmt` applied to modified Go files; `git diff --check` PASS.
- At the time of this initial audit pass, no files had been staged, committed or pushed. Subsequent implementation and verification are recorded in the addendum below.
- At the end of Phase 1, remaining findings were SEC-001, REL-001, QA-001 and QA-002; SEC-001 and REL-001 were subsequently fixed in Phases 2 and 3, and QA-002 was fixed in Phase 4.
### 2026-12-13: Phase 2 completed

- SEC-001: Added `server.http_auth_token` and `TRMM_HTTP_AUTH_TOKEN`. MCP HTTP routes require `Authorization: Bearer <token>` when configured. Non-loopback listeners require a token of at least 32 characters. Loopback remains usable without a token; `/healthz` remains public and returns only `ok`.
- Authentication compares token bytes using `crypto/subtle.ConstantTimeCompare` and accepts the Bearer scheme case-insensitively.
- Added tests for missing, invalid and valid bearer tokens, empty-token loopback behavior, non-loopback token requirement, short-token rejection, IPv4/IPv6/localhost loopback, and environment override.
- Validation: `go test -count=1 ./...` PASS; `go vet ./...` PASS; `go build -trimpath -o NUL ./cmd/trmm-mcp` PASS; `git diff --check` PASS.

### 2026-12-13: Phase 3 completed

- REL-001: `trmm_list_sites` no longer reports zero agents when the agent-list API call fails. It renders `unknown` and includes a concise error note; successful lookups still render numeric counts.
- Added a regression test simulating a successful sites response and a failed agent-list response.
- Validation: `go test -count=1 ./...` PASS; `go vet ./...` PASS; `go build -trimpath -o NUL ./cmd/trmm-mcp` PASS; `git diff --check` PASS.
- At the time of this initial audit pass, no files had been staged, committed or pushed. Subsequent implementation and verification are recorded in the addendum below.
### 2026-12-13: Phase 4 progress

- Installed `govulncheck` v1.11.0 on the audit workstation.
- Initial scan under Go 1.27.4 found four reachable Go standard-library vulnerabilities fixed in Go 1.27.5, plus one Windows-specific module vulnerability in `golang.org/x/sys` v0.41.0 (GO-2026-5024; fixed in v0.44.0).
- Updated the project `go` directive to 1.27.5 and upgraded `golang.org/x/sys` to v0.44.0. The Go command now automatically selects the Go 1.27.5 toolchain from the module requirement.
- Final `govulncheck ./...` under Go 1.27.5 reported: `No vulnerabilities found.`
- Revalidated under Go 1.27.5: `go test -count=1 ./...` PASS; `go vet ./...` PASS; `go build -trimpath -o NUL ./cmd/trmm-mcp` PASS; `git diff --check` PASS; all Go files formatted.
- `go test -race ./...` remains blocked at link time by Zig/LLD unresolved Windows synchronization API symbols. WSL was not installed on the audit workstation, so a supported Linux race run remains outstanding.
- Phase 4 remains open pending the first GitHub Actions run of the Linux race job and explicit operator approval before any commit or push.
- Release workflow review: `scripts/build.ps1` now preserves version/commit/date linker flags in both normal and `-Race` build modes. The normal release script build completed successfully and produced `bin/trmm-mcp.exe` (ignored build output).
- Added `.github/workflows/ci.yml` to run unit tests with the race detector on Ubuntu, `go vet`, a production build and `govulncheck` on pushes and pull requests. The workflow is locally authored but cannot be executed until pushed to GitHub; no push was made.
- Live tests are explicitly opt-in, use the configured local `trmm-mcp.toml`, time out after five minutes, and gate the command/write-path test behind `TRMM_LIVE_WRITE=1`.
## Release engineering roadmap

### Phase 1: Documentation and version baseline (COMPLETE)

- Added root `VERSION` with the current code baseline `0.1.0`. This does not mean a GitHub release exists.
- Added `CHANGELOG.md` using Keep a Changelog categories and an `[Unreleased]` section. No historical release entry was fabricated.
- Added `AGENTS.md` with project, security, testing, versioning, changelog and release safety instructions for AI coding agents.
- Added `docs/RELEASING.md` describing SemVer, RC/stable tags, exact-tag builds, changelog excerpts, artifact matrix, build identity, permissions and operator checklist.
- Added a Releases section to README linking the canonical documents and documenting local build identity and tag-triggered release packaging.
- At the end of Phase 1, version/build metadata was still hardcoded. That gap was closed in Phase 2 by making `VERSION` the build input and embedding provenance.
- No code, build scripts, CI workflows, tags, staging, commits or pushes were changed as part of this documentation phase.

### Release engineering implementation status (2026-12-13)

- [x] Phase 2: `VERSION` is the local build input. `scripts/build.ps1` embeds version, Git commit, UTC timestamp and dirty status; it can require a clean tree and exact matching tag. Version formatting and the MCP server-info build identity have regression tests.
- [x] Phase 3: GoReleaser v2.20.6 configuration validated with `goreleaser check`. The current snapshot built six direct Windows/Linux/macOS AMD64/ARM64 binaries and four Linux DEB/RPM packages, with no ZIP/TAR archives. Checksums were generated for all distributables. The Windows MSI builder generated AMD64 and ARM64 packages; the AMD64 MSI passed per-user install, 0.1.0-to-0.1.1 upgrade and uninstall tests.
- [x] Phase 4: Added tag-triggered GitHub release automation. It validates SemVer/tag/VERSION/changelog/clean-tree consistency and requires the tag commit to be on `main`; runs Linux race tests, vet, govulncheck and native Ubuntu/Windows/macOS smoke tests; extracts only the matching changelog section; and publishes with GoReleaser v2.20.6. Candidate tags become prereleases; stable tags become normal releases. Workflow syntax passes actionlint.
- [x] Phase 5 CI validation: main-branch runs `49103049771`, `49103390564` and `49104040247` passed Linux race tests, vet, production builds, govulncheck and native Ubuntu/Windows/macOS tests/builds.
- [x] First tag attempt: `v0.1.0-rc.1` passed all validation and six-target compilation, but publication did not create a release because the workflow passed an unresolved temporary-path literal to GoReleaser. The tag remains as an unpublished failed attempt; it was not moved or overwritten.
- [x] Corrected release workflow: changed the GoReleaser release-notes argument to the resolved GitHub Actions `runner.temp` context. The absolute-path behavior passed an isolated local snapshot test.
- [x] First published candidate: `v0.1.0-rc.2`, commit `79b643e8f0aad12af7994dd721130b6bd2aba488`, published successfully by workflow run `49104234193`. All four validation jobs and the GoReleaser publish job passed. The GitHub prerelease contains six platform archives and `checksums.txt`; all six SHA-256 entries were verified after downloading, and the Windows AMD64 binary reported the expected version, full commit and UTC build timestamp.

Release safety: main is pushed and clean. `v0.1.0-rc.1` is retained as an unpublished failed attempt; `v0.1.0-rc.2` is the first published candidate. Local secrets and configuration remain ignored and untracked.

### Agent release intelligence and standalone mode (worktree implementation)

- Added schema version 1 at `docs/release-manifest.schema.json`, typed manifest validation and artifact mapping in `internal/releases`, and the `cmd/release-manifest` generator.
- The generator was run locally against the real private `v0.1.0-rc.2` release. It resolved the exact tag commit and generated a manifest containing all six release artifacts and their verified checksum entries. The temporary manifest was not uploaded and was removed after validation.
- Extended the tagged release workflow to generate the manifest after all distributables are uploaded, sign it with Cosign keyless GitHub OIDC, verify the exact workflow/tag identity, and upload the manifest, Sigstore bundle and final checksums. A real tagged-release run is still required to validate this end-to-end.
- Added read-only MCP tools `project_info`, `release_latest`, `release_history`, `release_notes` and `update_check`, including SemVer precedence tests and release API tests.
- Added `-standalone` mode. It does not read Tactical RMM configuration or credentials and registers only project/release tools. The standalone HTTP server started on loopback without a Tactical config; `GET /healthz` returned HTTP 200 with `ok`.
- Private-repository release lookups use `TRMM_RELEASE_GITHUB_TOKEN`, a fine-grained read-only repository token. The value is read from the process environment and is never included in MCP output. The release tools are read-only and cannot install updates.
- Local validation after these changes: `gofmt`, `go test ./...`, `go vet ./...`, `govulncheck ./...`, both Go executable builds, manifest schema parsing, GoReleaser configuration check, and actionlint passed. GitHub CI has not yet validated this worktree.
- Standalone MCP was exercised over HTTP: initialize and tools/list succeeded without Tactical configuration; the private GitHub `release_latest` request returned real RC2 metadata using a read-only token.
- Reworked GoReleaser to publish six direct binaries and four Linux DEB/RPM packages instead of ZIP/TAR archives. A local snapshot build produced all ten artifacts and checksums successfully.
- Added per-user MSI configuration for Windows AMD64/ARM64. Both MSI architectures were generated locally. The x64 MSI was installed, upgraded from 0.1.0 to 0.1.1, and uninstalled; the installed executable ran successfully. No service, firewall rule, or AI-client registration is created.
- Fixed the release workflow to pass the correct GoReleaser Windows binary paths into the MSI builder. Added CI smoke coverage for both MSI architectures; actionlint and equivalent local cross-build/package commands passed. GitHub CI still needs to validate this worktree.
- Generated the RC2 release manifest locally from private GitHub release metadata and its six checksummed assets. The JSON parsed and the manifest identified the correct tag and prerelease channel; RC2 was not modified. The RC2 manifest is not signed. The release workflow is now configured to sign future manifests with Cosign keyless GitHub OIDC, verify the exact release-workflow/tag identity, and upload the Sigstore bundle. A real tagged run is still required.
- The MSI packages are unsigned developer installers. Do not describe them as Authenticode-signed or as carrying a verified Windows publisher identity.
- Added the separate `client-installer` Go module with read-only detection and registration-plan previews for AI clients. Claude Desktop, Cursor, Windsurf and Antigravity JSON adapters and Claude Code, Codex CLI, Gemini CLI and OpenCode staged CLI adapters support explicit backed-up apply/undo transactions with conflict checks and hash-guarded rollback. OpenCode JSONC remains preview-only until comment-preserving edits are implemented.
- At the time of this initial audit pass, no files had been staged, committed or pushed. Subsequent implementation and verification are recorded in the addendum below.

## Latest verification addendum (2026-12-13)

This addendum supersedes earlier worktree-era status statements above where they
conflict with the current implementation. Historical findings and test records
remain as an audit trail.

- **CI lifecycle run:** GitHub Actions run `49139423098` passed Linux race tests,
  `go vet`, dependency/reachable-code vulnerability scanning, native Windows,
  Linux and macOS builds, and all installer lifecycle suites.
- **Windows MSI:** disposable Windows CI installed the per-user AMD64 MSI,
  upgraded from `0.1.0` to `0.1.1`, removed the updater executable to exercise
  Windows Installer repair, verified repair restored it, and uninstalled. MSI
  remains stable-only and unsigned by Authenticode.
- **Linux DEB/RPM:** disposable Ubuntu CI installed, upgraded and removed both
  package formats through `dpkg` and `rpm`.
- **Flatpak:** CI built AMD64 and ARM64 bundles, verified network-only sandbox
  permissions, installed and ran the x86_64 bundle, upgraded/reinstalled it,
  confirmed app-private configuration survived, and uninstalled it. The first
  published development release containing Flatpak is
  `v0.1.0-rc.2.dev.18.1`.
- **macOS PKG:** native macOS CI passed install, upgrade, reinstall/repair and
  uninstall. PKG is stable-only, unsigned and not notarized. Apple Developer ID
  signing/notarization remains pending.
- **Latest signed release in this 2026-12-13 addendum:** `v0.1.0-rc.2.dev.27.1` published 17 assets, including 14 distributable payloads, `checksums.txt`, `release-manifest.json` and its Sigstore bundle. The payloads include six direct binaries, four Linux packages, two Flatpak bundles and two Windows MSI packages. The release manifest binds commit `2f842182aa866e837b52b7ea0950f8d05ba8c211`; the release workflow verified the exact GitHub OIDC signer identity and the published checksums.
- **Windows portable activation:** the embedded update CLI now supports a
  separate, explicitly approved `activate --yes` operation for portable EXE
  installs. It re-verifies the signed manifest and staged artifact, checks
  embedded version/commit/platform, refuses MSI-managed installs by inspecting
  HKCU and HKLM uninstall records, fails closed if that check cannot run, and
  rejects standard Program Files locations. It retains a rollback executable
  and restores it if post-swap version/commit verification fails. It does not
  terminate or restart running services; the operator must stop the server.
- **Package-manager boundary:** MSI, DEB, RPM, PKG and Flatpak installations
  must be updated through their native installer/package manager, not by
  replacing files with the portable activation command.
- **Agent-facing update metadata:** `project_info` and `update_check` expose Windows portable activation capability, the exact helper command template, explicit approval and stopped-server requirements, signature/rollback guarantees, MSI/Program Files exclusions, and native package-manager guidance. The MCP tools themselves remain read-only.
- **AI-client installer:** explicit backed-up apply/undo is implemented for
  Claude Desktop, Cursor, Windsurf, Claude Code and Codex CLI. OpenCode and
  VS Code remain detection/plan only.
- **Deferred:** Windows Authenticode signing, Apple Developer ID signing and
  notarization, a public Homebrew tap, and Flathub publication. GitHub-hosted
  Flatpak bundles are available directly from releases.

### Status correction (2026-12-15)

The earlier audit addendum's statement that Windows MSI "remains stable-only"
was incorrect. MSI packages are published in development prereleases and
tagged RC/stable releases. The repository is public, and the latest published
automatic development release is `v0.1.0-rc.2.dev.34.1` from commit
`3b3d5d13bcca74d92e9e8bf461e56fff4b6231d9`; successful CI run `49524592742`
published 17 assets, including two Windows MSI packages. These corrections
update release status only; they do not change the historical audit findings
or assert that a stable release has been published.
### 2026-12-20: Current remediation status

The staged remediation closes core server findings 1-6 from the December 15 readiness audit and corrects finding 15's release-channel documentation discrepancy. Evidence in the current source includes exact-target resolution for mutating operations, default HTTPS enforcement with explicit insecure-HTTP opt-in, rejection of all non-2xx Tactical API responses, unknown inventory reporting on failed reads, awaited/error-checked HTTP shutdown, and a four-request concurrency limit. Regression tests were added for these paths.

The Tactical/MCP follow-ups for per-call write confirmation, exact mutation targets, and the stale `trmm_list_scripts` description are **COMPLETE**. Write confirmation is cryptographically bound to the MCP session, tool and arguments, expires after five minutes, is single-use, and fails closed when the client cannot provide elicitation.

Findings 7-11 (installer transaction race, Windows path case handling, Unix directory fsync, Windows custom DACL preservation, and real-client/version-gate coverage) remain **INCOMPLETE**. Findings 12-14 (reviewer-gated stable release approval, serialized publication, and immutable third-party Action references) remain **INCOMPLETE**. Authorized live Tactical API compatibility testing and fresh independent multi-client validation also remain **INCOMPLETE**. The handbook is still a curated subset rather than full upstream API parity.

Local validation on KUSANAGI for this staged revision: root `go test -count=1 ./...` **PASS** and root `go vet ./...` **PASS**. These local results do not substitute for GitHub CI, Linux race testing, native Windows/macOS jobs, vulnerability scanning, or a live Tactical API test. No stable-release approval is implied.


### 2026-12-20: Installer findings 7-11 remediation

The installer now serializes cooperating transactions with OS file locks,
re-checks file-adapter snapshots and uses displaced-version verification for
atomic replacement. Windows uses `ReplaceFileW` with a backup of the exact
file displaced at replacement time; Linux uses `renameat2(RENAME_EXCHANGE)`
and inspects the displaced inode. If the displaced bytes differ from the
original snapshot, the installer retains a conflict copy and returns an error.
Creation of a previously absent file uses no-replace semantics. CLI adapters
now invoke native client commands against isolated temporary profiles, validate
staged registrations, merge into the latest live document and commit through
displaced-version verification. All four CLI-managed clients passed real
isolated-profile apply/inspect/undo tests at their pinned versions. OpenCode
JSONC remains preview-only pending comment-preserving edits; non-Linux Unix
retains an optimistic check/rename fallback. Finding 7 remains **PARTIAL**: the native Linux CI run now validates the
Linux replacement path, but OpenCode JSONC remains preview-only and non-Linux
Unix retains an optimistic check/rename fallback.

Finding 8 is **COMPLETE**: Windows transaction paths compare case-insensitively
and a native Windows undo regression test covers alternate casing. Finding 9
is **COMPLETE**: Unix backup creation, replacement and removal sync the
containing directory, and the successful Linux CI run executes the native
test suite. Finding 10 is **COMPLETE**: both Windows replacement paths preserve
the existing target DACL and fail closed; native tests verified a custom ACE
survives replacement. Finding 11 is **COMPLETE FOR THE TESTED VERSIONS**:
Claude Code `2.1.332`, Codex CLI `0.146.1`, Gemini CLI `0.74.1` and
OpenCode `2.6.4` passed real executable apply/inspect/undo tests in disposable
profiles. Other versions remain detection-only until independently tested.

The GitHub CI run `50679683190` completed successfully for commit
`9515adf04add9ce7abc786afdbdb2666b24aeb7b`, including native Linux tests,
race detection, vet, vulnerability scanning, Windows/macOS validation and
development-prerelease publication. The primary Windows AMD64 MSI for
`v0.1.0-rc.2.dev.38.1` was downloaded and its SHA-256 matched both the
published release digest and `checksums.txt`. The separate
`trmm-mcp-setup` helper was built and tested by CI but is not uploaded as a
release asset; it must be built from the source module when needed. Findings
12-14 remain open; no stable-release approval is implied.


### 2026-12-20: Staged CLI adapter implementation update

Claude Code, Codex CLI, Gemini CLI and OpenCode now register against isolated
temporary profiles using `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GEMINI_CLI_HOME`
and `OPENCODE_CONFIG_DIR`. The installer validates that only the requested
MCP registration changed, extracts that entry, merges it into the latest live
document, and commits through displaced-version verification. The transaction
backup captures the latest pre-commit document so undo does not discard
unrelated edits made during staging. Real disposable-profile apply/inspect/undo
tests passed for Claude Code `2.1.332`, Codex CLI `0.146.1`, Gemini CLI
`0.74.1` and OpenCode `2.6.4`.

OpenCode JSONC remains preview-only until comment-preserving edits are
implemented. Google Antigravity uses the guarded JSON file adapter for its
documented global MCP config; workspace-level scope remains outside automatic
apply. Finding 7 remains **PARTIAL** after native Linux CI validation; OpenCode JSONC
remains preview-only and non-Linux Unix retains an optimistic check/rename
fallback.


## 2026-12-21 release controls and installer completion

The latest implementation addendum in audit-report.md supersedes earlier open/partial notes for findings 12–14. Stable-release reviewer gating, publication serialization and immutable Action references are now configured and locally validated. Finding 7 remains partial only for non-Linux Unix fallback replacement semantics and changes made through already-open external writers; VS Code and OpenCode JSONC are no longer preview-only.

The stable-release GitHub Environment requires reviewer approval and disables administrator bypass. The current repository has one collaborator, its owner, who is configured as reviewer; self-review is allowed. The active version-tag ruleset blocks update and deletion of refs/tags/v* with no bypass actors. Release publishers share a non-cancelling concurrency group, and all workflow Actions are pinned to verified full SHAs.

Stable tags are blocked by scripts/check-release.sh until the final readiness document is marked READY. The marker remains NOT READY until full CI completes on the final reviewed commit and the final audit is reconciled against that evidence. Code signing is intentionally deferred until after the first stable release.


## Installer legal and operator onboarding

The Windows MSI uses the repository MIT LICENSE as its Windows Installer license text and includes an acceptance control in the interactive welcome dialog. The package also installs the current changelog, project identity/permission notice, project overview, Windows guide, client-installer guide and security audit. A Start Menu shortcut opens the helper's interactive documentation menu.

Before client-registration apply, the helper separately requires acknowledgement of the MIT License and the project/installer notice. Non-interactive apply must provide both explicit acknowledgement flags in addition to the existing mutation confirmation. Declining either acknowledgement stops before configuration changes. Read-only detection, planning, status and diagnostics do not require acceptance. Silent MSI deployments do not display the EULA dialog; administrators must review the same license and notice before deploying silently.
