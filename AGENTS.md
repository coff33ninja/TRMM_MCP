# Repository guidance for AI coding agents

## Project identity

- Module: `github.com/coff33ninja/trmm-mcp` (current technical identifier; do not rename casually).
- Product: independent, agent-oriented systems bridge and MCP server.
- The project is not affiliated with, endorsed by, or an official product of Tactical RMM.
- The current Tactical RMM API integration is the first adapter/use case, not the product identity.
- Read `README.md` for user-facing behaviour and setup, and `docs/PROJECT_VISION.md` for product principles, architecture boundaries and roadmap.
- Read `docs/TACTICAL_AI_HANDBOOK_SPEC.md` before changing Tactical RMM guidance, MCP prompts/resources, API compatibility checks, diagnostics or script/automation workflows.
- Read `docs/CLIENT_INSTALLER_SPEC.md` before changing or implementing AI-client detection, registration, or removal.
- Read `docs/SECURITY_AUDIT.md` before security-sensitive work or changes to the HTTP/API boundary.
- Read `docs/RELEASING.md` before changing versions, changelog entries, build metadata, packaging, tags, or release workflows.
- Read `docs/UPDATE_AGENT_SPEC.md` before changing release signing, artifact verification, update staging, installation, or rollback.

## Engineering rules

- Preserve the standalone Go core. Keep client installers/updaters as separate components or modules unless a documented architecture decision says otherwise.
- Keep `client-installer/` independently buildable. `detect` and `plan` must remain read-only. `apply` must require explicit confirmation, a unique transaction backup, conflict checks, and tests. JSON file adapters use same-directory atomic replacement; CLI adapters must use documented native CLIs, preflight conflicts independently, snapshot the exact target config and reject Windows shell shims. `undo` must verify the post-apply hash and refuse to overwrite subsequent user edits. Keep unsupported CLI-managed clients preview-only.
- `-standalone` must start project/release MCP tools without loading Tactical RMM configuration, credentials or adapter tools. Keep the Tactical adapter conditional on a configured API client.
- Release intelligence is read-only. Never make `update_check` download or install binaries. The embedded update CLI supports explicitly approved Windows portable EXE activation only; MSI, DEB, RPM, PKG and Flatpak installations must use native installers/package managers.
- Keep `docs/release-manifest.schema.json`, `internal/releases`, `cmd/release-manifest`, and both development/tagged release workflows in sync. A release manifest must bind the exact tag, full commit, channel and every distributable's SHA-256 checksum. Each publishing workflow must sign the final manifest with Cosign and verify its exact repository/workflow identity before uploading it.
- Keep release artifacts as direct platform binaries and native packages; do not reintroduce ZIP/TAR archives without a documented compatibility reason. Linux DEB/RPM packages are built by GoReleaser/nFPM. Flatpak bundles are AMD64/ARM64 CLI-only, network-only sandboxed and use private app configuration. Windows MSI packages are per-user and published in development prereleases and tagged RC/stable releases; macOS PKG packages are stable-only. Neither installer may create a service, alter firewall rules, or register AI clients.
- Direct binaries, Linux DEB/RPM packages and Flatpak bundles are published in signed development prereleases after successful main-branch CI. Flatpak is also included in tagged RC/stable release automation. Windows MSI is published in development prereleases and tagged RC/stable releases; macOS PKG is stable-only. Authenticode signing and Apple Developer ID signing/notarization remain pending. No public Homebrew tap is published; that distribution channel remains deferred. AI-client apply/undo supports Claude Code, Codex CLI, Gemini CLI and OpenCode through isolated staged official-CLI adapters, plus Claude Desktop, Cursor, Windsurf and Google Antigravity JSON configurations. OpenCode JSONC and VS Code remain preview-only. The updater verifies signed manifests and stages portable binaries after explicit approval. Windows portable EXE activation is separately available with explicit `--yes`, signature re-verification, MSI/Program Files rejection and rollback. MSI/DEB/RPM/PKG/Flatpak installations must be updated through their native installer/package manager. Never document planned features as currently available.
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

- First verified automatic development release containing Flatpak: `v0.1.0-rc.2.dev.18.1`. It contains 21 assets: six core binaries, six updater binaries, four Linux DEB/RPM packages, two Flatpak bundles, `checksums.txt`, `release-manifest.json` and its Sigstore bundle. The manifest lists 18 payload artifacts; checksums use exact release asset basenames, and the GitHub OIDC signer identity was verified.
- The latest verified automatic development release as of 2026-12-20 is `v0.1.0-rc.2.dev.38.1`, published by successful CI run `50679683190` from commit `9515adf04add9ce7abc786afdbdb2666b24aeb7b`. It includes the direct platform binaries, Linux DEB/RPM and Flatpak packages, Windows MSI packages, checksums, a signed release manifest and Sigstore bundle. The Windows AMD64 MSI digest was independently checked against the release metadata and `checksums.txt`. No stable release has been published.
- CI lifecycle coverage passed on disposable runners: Windows MSI install, 0.1.0-to-0.1.1 major upgrade, missing-updater repair and uninstall; Linux DEB/RPM install, upgrade and removal; Flatpak AMD64/ARM64 bundle creation plus x86_64 install, sandbox permission, upgrade, config persistence and uninstall; macOS PKG install, upgrade, reinstall and uninstall.
- Windows MSI is per-user, published in development prereleases and tagged RC/stable releases, includes the single server/updater executable, and is not Authenticode-signed. macOS PKG is stable-only, currently unsigned/not notarized, and will be attached on a stable tag. Flatpak bundles are published in development prereleases and included in tagged RC/stable automation; they are not on Flathub. No public Homebrew tap is published.
- A separate `client-installer` Go module detects nine clients. Explicit backed-up apply/undo is enabled for Claude Code, Codex CLI, Gemini CLI and OpenCode through isolated staged native-CLI adapters, plus Claude Desktop, Cursor, Windsurf and Google Antigravity through guarded JSON file adapters. VS Code remains detection/plan-only; OpenCode JSONC remains preview-only. The setup helper is a separately built executable, not part of the primary server MSI or current release assets.
- The embedded `trmm-mcp update` CLI verifies Sigstore manifests against pinned GitHub Actions identities, selects the matching portable binary, checks SHA-256 and embedded build metadata, and stages the binary plus provenance after explicit approval. Windows portable EXE activation is available as the `update activate --yes` operation; it re-verifies the signed manifest, refuses MSI-managed and standard Program Files installs, retains rollback and restores the prior executable if post-swap verification fails. It does not restart services or terminate running processes. Package-managed installations use their native installer/package manager. The core MCP `project_info` and `update_check` remain read-only and now expose platform-scoped activation support, the Windows portable activation command template, explicit-approval/server-stopped requirements, rollback guarantees, and native package-manager guidance.
