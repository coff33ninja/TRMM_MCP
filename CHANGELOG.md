# Changelog

All notable changes to trmm-mcp are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Bundle the architecture-matched `trmm-mcp-setup.exe` AI-client registration helper in both Windows MSI variants. MSI packaging builds the separate installer module for the target architecture when no prebuilt helper is supplied and stamps the release SemVer into its version command; lifecycle coverage now inspects, runs and verifies the helper through install, upgrade, repair and uninstall.
- Add `trmm-mcp-setup status` and `doctor` with schema-versioned JSON, registration/command inspection, client compatibility and config diagnostics, environment-value redaction, and indexed transaction recovery paths.
- Add comment-preserving JSONC apply/undo for VS Code stable user settings and OpenCode `opencode.jsonc`, including UTF-8 BOM, comments, trailing commas, duplicate-key rejection, exact backup restoration and guarded undo.
- Add an interactive setup information menu, MSI-visible MIT License acceptance, separate project-notice acknowledgement before client registration, and release documentation payloads in the Windows MSI. MSI lifecycle checks verify the license dialog and installed documentation.
- Add the canonical `trmm-mcp` and `trmm-mcp-setup` commands to the current Windows user's PATH during MSI installation, preserving existing entries and removing the exact install-directory entry during uninstall. Native Linux and macOS packages already install into standard executable PATH directories; Flatpak remains launched through `flatpak run`.
- Add a stable-release readiness gate, protected reviewer environment, immutable version-tag ruleset, shared release-publication concurrency and full-SHA-pinned GitHub Actions.
- Added an OpenAI-compatible function-calling bridge that exports live MCP tool definitions in Chat Completions and Responses API formats and dispatches calls through the same MCP handlers. Write tools are hidden unless the host supplies an explicit user-approval callback.
- Added executable-first OpenAI-compatible function commands: tools can be listed in Chat Completions or Responses API format, and returned calls can be dispatched through the same MCP handlers. The subprocess interface keeps stdout machine-readable, uses stderr for diagnostics, and requires an explicit local terminal approval for every enabled write; no HTTP listener or daemon is introduced.

### Changed
- Clarify the AI-first administration goal, repository layout, Tactical tool boundaries, current public-repository and prerelease status, neutral host placeholders, and the separate read-only versus write-path live tests.
- Implemented explicit Tactical permission selection in the AI-client installer. Integrated registrations now write `TRMM_ALLOW_WRITE=false` for read-only or `true` for write-enabled access across the nine apply-capable clients, with interactive prompting and non-interactive explicit-choice enforcement. Plan output and schemas include the permission choice.
- Added explicit AI onboarding guidance for read-only versus write-enabled Tactical access. The AI must disclose current permissions, ask before enabling writes, keep read-only as the fallback, and verify the refreshed live tool set. Embedded handbook revision increased to 8.
- Clarified updater metadata so Windows portable activation is reported as a platform capability, not as proof that the currently running executable is a portable install. Current installation ownership is explicitly reported as undetected; MSI users are directed to Windows Installer.

### Fixed
- Restrict mutating operations to exact agent hostnames or full agent IDs, rejecting partial hostname matches to prevent writes from targeting an unintended device.
- Treat Tactical API non-success HTTP responses as errors instead of reporting failed requests as successful operations.
- Report unavailable fleet inventory counts as unknown rather than displaying a misleading zero.
- Handle HTTP server shutdown errors instead of silently discarding them.

### Security
- Require HTTPS for Tactical API requests by default; insecure HTTP requires an explicit configuration opt-in.
- Require cryptographically bound, per-call user confirmation for mutating MCP operations. Confirmation is scoped to the session, tool and arguments, expires after five minutes, and cannot be reused.
- Limit concurrent Tactical API requests to four to bound resource use during large or overlapping reads.

### Added

- Added cross-process installer locking and displaced-version verification for file-adapter replacement: Windows uses `ReplaceFileW` backups and Linux uses `renameat2(RENAME_EXCHANGE)`; unexpected concurrent versions are retained as conflict files instead of being discarded. New-file creation is no-replace. Claude Code, Codex CLI, Gemini CLI and OpenCode now run native registration commands against isolated temporary profiles, validate only the intended registration, merge that entry into the latest live config and commit through displaced-version verification. Gemini CLI `0.74.1` and OpenCode `2.6.4` passed real disposable-profile apply/inspect/undo tests. OpenCode JSONC and VS Code user settings now use comment-preserving JSONC apply/undo; Antigravity uses the guarded JSON file adapter for its documented global `mcpServers` config; workspace scope remains opt-in. Non-Linux Unix retains a documented optimistic fallback.
- Added a shared staged CLI transaction engine and adapter registry. Claude Code, Codex CLI, Gemini CLI and OpenCode apply through isolated temporary profiles, validate the staged registration, merge only that entry into the latest live document, and use the shared CAS-backed commit/undo flow. Real disposable-profile apply/inspect/undo tests pass for Claude Code `2.1.332`, Codex CLI `0.146.1`, Gemini CLI `0.74.1` and OpenCode `2.6.4`. OpenCode JSONC and VS Code user settings now use comment-preserving JSONC transactions; Google Antigravity uses the guarded global JSON file adapter; workspace scope remains outside automatic apply.
- Added regression coverage for HTTP server lifecycle and shutdown behavior, HTTPS configuration policy, non-2xx Tactical API responses, unavailable inventory reporting, request concurrency limits, exact mutation targets and per-call write confirmation.
- Hardened opt-in live command tests to require an explicit full agent ID and run only the safe hostname command by default; library-script execution requires a separately supplied script name.
- Documented the per-call MCP write-confirmation design in ADR-001 and clarified the AI-facing permission, target-selection, script execution and release guidance.
- Updated the Tactical handbook specification and tool map to distinguish implemented capabilities from curated coverage and outstanding compatibility validation.
- Integrated the application icon assets into Windows executable resources, Linux DEB/RPM packages and Flatpak bundles, with AppStream metadata and CI asset validation.
- Added a versioned Tactical RMM handbook embedded in the binary, including official API authentication, Swagger/beta API and future capability guidance, exposed through read-only MCP tool/resource access without runtime network dependency.
- Added the `tactical_rmm_guide` MCP prompt with task/target/depth arguments, discovery-first workflows, permission guidance, script capability honesty and maintainer feedback instructions.
- Added `trmm_api_compatibility` with safe read-only version and response-shape probes, sanitized drift classification, and build/handbook metadata.
- Added standalone mode that exposes project and release intelligence without loading a Tactical RMM configuration or credentials.
- Added read-only MCP tools for project identity, latest release, release history, exact release notes, and SemVer update checks.
- Defined release manifest schema v1 and a Go generator that binds tagged GitHub release metadata to artifact SHA-256 checksums.
- Extended tagged-release automation to attach a validated `release-manifest.json` asset.
- Replaced ZIP/TAR release packaging with direct platform binaries, Linux DEB/RPM packages, AMD64/ARM64 Flatpak bundles, and Windows MSI installers for development prereleases and tagged releases, plus stable-only macOS PKG installers.
- Added per-user Windows MSI packaging for AMD64 and ARM64 development prereleases and tagged releases, with MSI checksums included in the release manifest.
- Added Windows MSI lifecycle tests for per-user install, major upgrade, repair and uninstall, plus Linux DEB/RPM package-manager lifecycle tests.
- Added Flatpak AMD64/ARM64 bundle generation with network-only sandbox permissions, private configuration, upgrade/reinstall and uninstall coverage.
- Added stable-only macOS AMD64/ARM64 PKG installers and native macOS install, upgrade, reinstall and uninstall coverage. PKG postinstall cleanup removes the obsolete standalone updater from older two-binary installations.
- Documented the independent project vision, architecture boundaries, native packaging direction, optional AI-client installer, and controlled update model.
- Added the detailed AI-client installer specification and corrected Claude Desktop, Codex CLI and OpenCode registration examples against current client documentation.
- Created a separate Go installer module with read-only detection for AI clients, versioned detection and plan schemas, and registration-plan previews. Claude Desktop, Cursor, Windsurf and Google Antigravity JSON adapters support explicit, backed-up apply/undo transactions. Claude Code, Codex CLI, Gemini CLI and OpenCode use their official CLIs through isolated staged profiles after independent config inspection; duplicate registrations are rejected before a CLI can overwrite them. All supported adapters retain exact pre-change snapshots and hash-guarded undo. OpenCode JSONC and VS Code remain preview-only.
- Embedded the signed-update CLI in the primary `trmm-mcp` executable. The `trmm-mcp update` subcommands verify signed release manifests against pinned GitHub Actions OIDC identities, select the matching platform binary, validate SHA-256 and embedded version/commit, and stage the binary plus provenance after explicit `--yes` approval.
- Added platform-scoped updater capability metadata to `project_info` and `update_check`, including the Windows activation command template, approval/rollback requirements, MSI/Program Files exclusions, and native package-manager guidance. The MCP tools remain read-only.
- Added the explicit activation platform to release-intelligence responses and tests proving that portable activation is exposed only on Windows, not Linux or macOS.
- Added end-to-end published-release checksum verification for every asset, including the signed manifest and Sigstore bundle, plus regression tests for path-prefixed and mismatched checksum entries.
- Added explicitly approved Windows portable EXE activation. It re-verifies the signed release, rejects MSI-managed and standard Program Files installs, retains a rollback copy, and restores the previous executable if post-swap verification fails. MSI and other package-managed installs must use their native installer/package manager.
- Added the update-agent specification covering Sigstore release identity, artifact verification, explicit update approval, staging and rollback.
- Configured keyless Cosign signing and exact GitHub OIDC identity verification for release manifests. Added Sigstore Go verification and updater tests for release planning, signature rejection, artifact tampering, embedded build identity and staging.
- Consolidated release packaging around one executable per OS/architecture: the MCP server and updater now ship together, separate updater assets and package payloads are removed, and every native installer contains only the primary executable.
- Added automatic, uniquely versioned development prereleases after successful main-branch CI, including Flatpak bundles and signed release manifests; stable releases remain manually approved and alone can be marked latest.
- Corrected release checksum generation to use exact asset basenames so the manifest generator can bind MSI, PKG and Flatpak artifacts to their SHA-256 entries.

## [0.1.0-rc.2] - 2026-12-13

### Added

- Bearer-token authentication for the Streamable HTTP MCP transport.
- A public, minimal `/healthz` liveness endpoint.
- CI checks for Linux race testing, `go vet`, builds and vulnerability scanning.
- The `-version` command and `trmm_server_info` expose version, commit, UTC build time and dirty-tree provenance.
- Automated Git-tag release packaging for Windows, Linux and macOS on AMD64 and ARM64.

### Changed

- Write-capable MCP tools are disabled by default and require explicit opt-in.
- Non-loopback HTTP listeners require a strong bearer token.
- Fleet site reporting distinguishes unavailable agent counts from a genuine zero.
- Local builds read their version from the root `VERSION` file.
- Release candidates and stable releases use the matching Keep a Changelog section as their GitHub release notes.

### Fixed

- Prevented Tactical API credentials from being forwarded through HTTP redirects.

### Security

- Updated the Go toolchain requirement to 1.27.5 and `golang.org/x/sys` to v0.44.0 after vulnerability scanning identified affected versions.
