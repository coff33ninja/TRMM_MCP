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
- Keep `client-installer/` independently buildable. `detect` and `plan` must remain read-only. `apply` must require explicit confirmation, a unique transaction backup, conflict checks, same-directory atomic replacement, and tests. `undo` must verify the post-apply hash and refuse to overwrite subsequent user edits. Keep unsupported CLI-managed clients preview-only.
- `-standalone` must start project/release MCP tools without loading Tactical RMM configuration, credentials or adapter tools. Keep the Tactical adapter conditional on a configured API client.
- Release intelligence is read-only. Never make `update_check` download or install binaries; installation requires a separate verified updater and explicit approval.
- Keep `docs/release-manifest.schema.json`, `internal/releases`, `cmd/release-manifest`, and both development/tagged release workflows in sync. A release manifest must bind the exact tag, full commit, channel and every distributable's SHA-256 checksum. Each publishing workflow must sign the final manifest with Cosign and verify its exact repository/workflow identity before uploading it.
- Keep release artifacts as direct platform binaries and native packages; do not reintroduce ZIP/TAR archives without a documented compatibility reason. Linux DEB/RPM packages are built by GoReleaser/nFPM. Windows MSI packages are per-user, stable-only, and must not install a service, alter firewall rules, or register AI clients.
- Native binary/package generation is implemented in the worktree but is not published until a release completes successfully. AI-client apply/undo currently supports Claude Desktop, Cursor and Windsurf JSON configurations; CLI-managed client registration and self-updating remain planned. Never document planned features as currently available.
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

Release packaging and tag-triggered publishing are implemented in `.goreleaser.yaml` and `.github/workflows/release.yml`; local release validation helpers live under `scripts/`. The first published candidate is `v0.1.0-rc.2` (workflow run `49104234193`), with six verified platform archives and SHA-256 checksums. The current worktree replaces future ZIP/TAR releases with six direct binaries, four Linux packages and stable-only per-user Windows MSI packages. A separate `client-installer` Go module detects seven clients; Claude Desktop, Cursor and Windsurf now support explicit backed-up apply/undo transactions, while CLI-managed clients remain preview-only. The latest pushed commit is `5082f811`; the current installer transaction and automatic development-release workflow changes are local and have not yet been pushed or validated by GitHub CI. Successful pushes to main will publish unique signed development prereleases after all validation jobs pass. Manual RC/stable tags still require explicit maintainer approval.