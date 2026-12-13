# Changelog

All notable changes to trmm-mcp are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Added standalone mode that exposes project and release intelligence without loading a Tactical RMM configuration or credentials.
- Added read-only MCP tools for project identity, latest release, release history, exact release notes, and SemVer update checks.
- Defined release manifest schema v1 and a Go generator that binds tagged GitHub release metadata to artifact SHA-256 checksums.
- Extended tagged-release automation to attach a validated `release-manifest.json` asset.
- Replaced future ZIP/TAR release packaging with direct platform binaries and Linux DEB/RPM packages.
- Added per-user Windows MSI packaging for AMD64 and ARM64 stable releases, with MSI checksums included in the release manifest.
- Added CI smoke tests that build both Windows architectures and generate both MSI packages.
- Documented the independent project vision, architecture boundaries, native packaging direction, optional AI-client installer, and controlled update model.
- Added the detailed AI-client installer specification and corrected Claude Desktop, Codex CLI and OpenCode registration examples against current client documentation.
- Created a separate Go installer module with read-only detection for seven AI clients, versioned detection and plan schemas, and registration-plan previews. Claude Desktop, Cursor and Windsurf JSON adapters support explicit, backed-up apply/undo transactions. Claude Code and Codex CLI now use their official CLIs after independent JSON/TOML conflict inspection; duplicate registrations are rejected before the CLI can overwrite them. All supported adapters retain exact pre-change snapshots and hash-guarded undo. OpenCode and VS Code remain preview-only.
- Added a separate `trmm-mcp-update` CLI that verifies signed release manifests against pinned GitHub Actions OIDC identities, selects the matching portable core binary, validates SHA-256 and embedded version/commit, and stages the binary plus provenance after explicit `--yes` approval. It never installs or replaces the running server; apply/rollback remain future work.
- Added the update-agent specification covering Sigstore release identity, artifact verification, explicit update approval, staging and rollback.
- Configured keyless Cosign signing and exact GitHub OIDC identity verification for release manifests. Added Sigstore Go verification and updater tests for release planning, signature rejection, artifact tampering, embedded build identity and staging.
- Added the separate updater executable to future direct release assets and Linux DEB/RPM packages alongside the core MCP binary.
- Added automatic, uniquely versioned development prereleases after successful main-branch CI, including signed release manifests; stable releases remain manually approved and alone can be marked latest.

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
