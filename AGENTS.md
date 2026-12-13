# Repository guidance for AI coding agents

## Project identity

- Module: `github.com/coff33ninja/trmm-mcp`
- Product: Tactical RMM Model Context Protocol server.
- Read `README.md` for user-facing behaviour and setup.
- Read `docs/SECURITY_AUDIT.md` before security-sensitive work or changes to the HTTP/API boundary.
- Read `docs/RELEASING.md` before changing versions, changelog entries, build metadata, packaging, tags, or release workflows.

## Engineering rules

- Preserve unrelated user changes and untracked files. Never run destructive Git commands such as `reset --hard`, `clean`, or broad checkout/restore operations.
- Do not stage, commit, push, create tags, publish releases, or upload artifacts unless the user explicitly authorizes that exact action.
- Do not read, print, copy, or commit local secrets. Keep `API_KEY.txt`, `trmm-mcp.toml`, `.env*`, `config.toml`, and local key files out of Git.
- Keep write operations opt-in. Do not weaken HTTP bearer authentication, TLS verification, API redirect protections, or input validation without documenting the security impact and adding tests.
- Prefer small, phased changes. Document findings and decisions before implementation when the work spans multiple phases.
- Add or update tests for behavioural changes. Run `gofmt`, `go test ./...`, `go vet ./...`, and the relevant build/checks before declaring work complete.
- Do not claim a test, CI run, release, or security scan passed unless its actual result is available.

## Versioning and changelog rules

- Follow Semantic Versioning: patch for compatible fixes, minor for backward-compatible features, major for breaking changes.
- `VERSION` is the source version for local/development builds and must match the version portion of a release tag after removing the leading `v`.
- Release tags are the immutable identity of published source: `vMAJOR.MINOR.PATCH`, with prereleases such as `vMAJOR.MINOR.PATCH-rc.1`.
- A release candidate and its final release must be built from explicit Git tags, never from an arbitrary working tree.
- Maintain `CHANGELOG.md` using Keep a Changelog categories: Added, Changed, Deprecated, Removed, Fixed, Security.
- Add only changes supported by the actual diff, tests, or documented findings. Never invent features, fixes, CVEs, dates, or compatibility claims.
- Keep unreleased work under `[Unreleased]`. For a candidate, prepare a versioned section matching the candidate tag and include that section in the prerelease notes. For the stable release, ensure the stable section matches the final tag and date.
- Do not silently rewrite historical changelog entries. Correct them transparently when necessary.
- Never bump a version or mark a release as published merely because a build succeeded.

## Release workflow expectations

1. Inspect `git status`, the full diff, tests, and security-sensitive changes.
2. Confirm the intended SemVer increment with the user if it is not explicit.
3. Update `VERSION`, `CHANGELOG.md`, and relevant documentation together.
4. Run local validation; CI must independently validate the tagged source.
5. Build release artifacts from the exact tag, stamp version/commit/build time, and generate SHA-256 checksums.
6. Publish candidate tags as GitHub prereleases and stable tags as normal releases only after explicit user approval.
7. Verify the release page, attached assets, checksums, and installed binary's reported metadata.
8. Record the tag, commit, workflow result, and artifact names in the release record/documentation.

## Current state

Release packaging and tag-triggered publishing are implemented in `.goreleaser.yaml` and `.github/workflows/release.yml`; local release validation helpers live under `scripts/`. Local packaging validation and the first GitHub Actions CI run are complete (Linux race, vet, govulncheck, and native Ubuntu/Windows/macOS tests/builds passed). The first tagged candidate must still pass the dedicated release workflow before it is considered published. No release should be created until CI has passed and the maintainer explicitly approves the tag/publish action.