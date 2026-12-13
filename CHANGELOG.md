# Changelog

All notable changes to trmm-mcp are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0-rc.1] - 2026-12-13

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
