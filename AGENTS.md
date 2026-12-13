# Repository guidance for AI coding agents

## Project identity

- Module: `github.com/coff33ninja/trmm-mcp` (current technical identifier; do not rename casually).
- Product: independent, agent-oriented systems bridge and MCP server.
- The project is not affiliated with, endorsed by, or an official product of Tactical RMM.
- The current Tactical RMM API integration is the first adapter/use case, not the product identity.
- Read `README.md` for user-facing behaviour and setup, and `docs/PROJECT_VISION.md` for product principles, architecture boundaries and roadmap.
- Read `docs/CLIENT_INSTALLER_SPEC.md` before changing or implementing AI-client detection, registration, or removal.
- Read `docs/SECURITY_AUDIT.md` before security-sensitive work or changes to the HTTP/API boundary.
- Read `docs/RELEASING.md` before changing versions, changelog entries, build metadata, packaging, tags, or release workflows.
- Read `docs/UPDATE_AGENT_SPEC.md` before changing release signing, artifact verification, update staging, installation, or rollback.

## Engineering rules

- Preserve the standalone Go core. Keep client installers/updaters as separate components or modules unless a documented architecture decision says otherwise.
- Keep `client-installer/` independently buildable. `detect` and `plan` must remain read-only. `apply` must require explicit confirmation, a unique transaction backup, conflict checks, and tests. JSON file adapters use same-directory atomic replacement; CLI adapters must use documented native CLIs, preflight conflicts independently, snapshot the exact target config and reject Windows shell shims. `undo` must verify the post-apply hash and refuse to overwrite subsequent user edits. Keep unsupported CLI-managed clients preview-only.
- `-standalone` must start project/release MCP tools without loading Tactical RMM configuration, credentials or adapter tools. Keep the Tactical adapter conditional on a configured API client.
- Release intelligence is read-only. Never make `update_check` download or install binaries; installation requires a separate verified updater and explicit approval.
- Keep `docs/release-manifest.schema.json`, `internal/releases`, `cmd/release-manifest`, and both development/tagged release workflows in sync. A release manifest must bind the exact tag, full commit, channel and every distributable's SHA-256 checksum. Each publishing workflow must sign the final manifest with Cosign and verify its exact repository/workflow identity before uploading it.
- Keep release artifacts as direct platform binaries and native packages; do not reintroduce ZIP/TAR archives without a documented compatibility reason. Linux DEB/RPM packages are built by GoReleaser/nFPM. Windows MSI packages are per-user, stable-only, and must not install a service, alter firewall rules, or register AI clients.
- Native binaries and Linux DEB/RPM packages are automatically published as signed development prereleases after successful main-branch CI; Windows MSI remains stable-only. AI-client apply/undo currently supports Claude Code and Codex CLI through preflighted official CLI adapters, plus Claude Desktop, Cursor and Windsurf JSON configurations. OpenCode and VS Code remain detection/plan only. The separate `trmm-mcp-update` helper verifies signed manifests and stages portable binaries after explicit approval; apply/rollback remain planned. Never document planned features as currently available.
- Installation, client configuration changes, updates, service creation and other host mutations must be previewable, reversible where practical, and explicitly approved or governed by a clearly documented local policy.
- Preserve unrelated user changes and untracked files. Never run destructive Git commands such as `reset --hard`, `clean`, or broad checkout/restore operations.
- Do not stage, commit, push, create manual tags, publish manual releases, or upload artifacts unless the user explicitly authorizes that exact action. The approved main-branch workflow may create and publish uniquely versioned development prereleases after all validation jobs pass.
- Do not read, print, copy, or commit local secrets. Keep `API_KEY.txt`, `trmm-mcp.toml`, `.env*`, `config.toml`, and local key files out of Git.
- Keep write operations opt-in. Do not weaken HTTP bearer authentication, TLS verification, API redirect protections, or input validation without documenting the security impact and adding tests.
- Prefer small, phased changes. Document findings and decisions before implementation when the work spans multiple phases.
- Add or update tests for behavioural changes. Run `gofmt`, `go test ./...`, `go vet ./...`, and the relevant build/checks before declaring work complete.
- Do not claim a test, CI run, release, or security scan passed unless its actual result is available.

## Versioning and changelog rules

- Follow Semantic Versioning: patch for compatible fixes, minor for backward-compatible features, major for breaking changes.
- `VERSION` is the source version for local builds and the baseline for automatic development tags. Successful main pushes append a unique `.dev.RUN.ATTEMPT` suffix to a prerelease baseline, or increment the patch and add `-dev.RUN.ATTEMPT` to a stable baseline. Manual RC/stable tags must still match VERSION exactly after removing the leading `v`.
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
6. Publish automatic development prereleases only after the full main-branch validation matrix succeeds. Manual RC/stable tags still require explicit user approval.
7. Verify the release page, attached assets, checksums, and installed binary's reported metadata.
8. Record the tag, commit, workflow result, and artifact names in the release record/documentation.

## Current state

Release packaging and publishing are implemented in `.goreleaser.yaml`, `.github/workflows/ci.yml` and `.github/workflows/release.yml`; local release validation helpers live under `scripts/`. Historical candidate `v0.1.0-rc.2` remains unchanged. The first automatic main-branch development publication succeeded for commit `61463200d00b1f94dc564e0e8fbc8d3bcbbf9343`: tag `v0.1.0-rc.2.dev.6.1`, CI run `49114122324`. It published six direct platform binaries, four Linux DEB/RPM packages, checksums, a machine-readable manifest and a Cosign Sigstore bundle. All 12 checksummed artifacts were downloaded and verified; the CI workflow also verified the manifest's GitHub OIDC identity. Future successful pushes to main automatically publish unique development prereleases. Manual RC/stable tags still require explicit maintainer approval. A separate `client-installer` Go module detects seven clients; Claude Code, Codex CLI, Claude Desktop, Cursor and Windsurf support explicit backed-up apply/undo transactions. OpenCode and VS Code remain preview-only. The separate `trmm-mcp-update` helper verifies Sigstore manifests against pinned GitHub Actions identities, selects the matching portable binary, checks SHA-256 and embedded build metadata, and stages the binary plus provenance after `--yes`; it does not install or replace the running server. The core MCP `update_check` remains read-only and reports the companion helper path plus plan/stage argument arrays when the helper is installed beside the core executable.