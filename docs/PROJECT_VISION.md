# Project vision and product architecture

## 1. Product identity

This is an independent side project. It is not an official Tactical RMM product,
plugin, client, fork, or endorsed integration. It is not affiliated with or
maintained by the Tactical RMM project.

The project began because the available MCP servers and integrations did not
meet the maintainer's practical requirements: a straightforward standalone
binary, useful machine-readable capabilities, and deliberate permission
handling that lets an AI agent inspect systems without automatically gaining
the ability to change them.

The current implementation connects to the Tactical RMM API because that was
the first concrete use case. That integration is an adapter, not the identity
or long-term boundary of the project. The architecture should allow additional
systems and APIs to be connected without turning the core into a product tied
to one upstream platform.

Architectural decisions are recorded in [docs/adr/](./adr/).

Working product description:

> A small, security-conscious, agent-oriented systems bridge. It gives AI
> clients a consistent MCP interface to approved local tools and remote APIs,
> while keeping installation, permissions, provenance, updates and releases
> understandable to both people and machines.

The repository and binary currently use the name `trmm-mcp`. Naming can be
revisited separately; do not rename module paths, binaries, config keys, or
published release assets as part of this documentation phase.

## 2. Product principles

1. **Standalone first.** The core server should remain a small Go application
   that can run as one executable, without requiring Docker, Python, Node,
   a runtime download, or a resident management service.
2. **Least privilege by default.** Discovery and read-only operations should
   work without granting write capability. Mutating actions must be explicit,
   scoped, visible, and testable.
3. **Human and agent legibility.** Help output, errors, documentation, version
   information, release notes and update status should be understandable to a
   human and consumable by an AI agent without scraping a web page.
4. **Adapters, not entanglement.** Integrations with APIs and AI clients should
   sit behind defined interfaces or separate modules where that reduces
   coupling.
5. **Reproducible releases.** A published artifact must identify its source
   version, commit and build provenance. Checksums and, when implemented,
   cryptographic signatures must be verifiable.
6. **No silent system changes.** Installation, client registration, updates,
   service creation, permission changes and removal must be previewable and
   require an explicit policy or user approval.
7. **Automate the boring parts.** Version checks, release validation, package
   creation, checksums, client detection and test matrices should be automated
   and repeatable.
8. **Keep the core small.** Do not add an always-running updater, GUI, package
   manager, client auto-discovery or broad local administration to the MCP
   server merely because those features are possible.

## 3. Product boundaries and proposed components

### 3.1 Core MCP server

The core remains a single Go executable. It owns:

- MCP transport and protocol lifecycle.
- Tool/resource/prompt registration.
- Permission policy and safe defaults.
- Version, build identity and health information.
- Integration adapters for supported APIs and local capabilities.
- Machine-readable project and release metadata exposed to connected agents.

The core should not need an installer or Tactical RMM account to run. A user
can start `-standalone` for project/release intelligence without loading any
adapter configuration, or configure and register a supported adapter manually.

### 3.2 Integration adapters

Each upstream system or API should be treated as an optional integration
boundary. The existing Tactical RMM API integration is the first adapter.
Future adapters should be justified by a real use case and should have their
own permission mapping, tests, documentation and compatibility notes.

An adapter must not silently inherit broad permissions from another adapter.
Credentials should be scoped to the target service and never be exposed in MCP
tool results, logs, release metadata or diagnostic bundles.

A future **personal integration** capability may let a user attach their own
API definition (for example, an OpenAPI document or a small declarative
manifest) and label it as a personal adapter. The bridge could expose selected
operations as MCP tools/resources without requiring a bespoke upstream
integration in the core repository. This must not mean blindly exposing every
endpoint: users choose the allowed operations, read operations are the default,
mutations are explicitly gated, and credentials remain local and scoped to
that integration.

### 3.3 Optional client installer and registration utility

The separate Go module `client-installer/` implements opt-in AI-client discovery,
read-only planning and backed-up apply/undo transactions. It is independently
buildable and does not run inside the core MCP server.

Apply/undo is supported for Claude Code, Codex CLI, Gemini CLI and OpenCode
through their official CLIs against isolated staging profiles, and for Claude
Desktop, Cursor, Windsurf and Google Antigravity through guarded JSON
configuration adapters. VS Code remains detection/plan-only. OpenCode strict
JSON is supported; JSONC remains preview-only until comment-preserving edits
are available. CLI apply is gated to the exact tested versions recorded in
`client-installer/README.md`; unknown versions remain detection-only. Client
configuration changes require explicit approval and retain hash-guarded
rollback records. Credentials remain in the protected core config.

### 3.4 Agent-aware update CLI

The signed-update CLI is embedded in the primary `trmm-mcp` executable. It
checks release channels, verifies Cosign/Sigstore manifests against the pinned
GitHub Actions identity, selects the matching platform artifact, validates
SHA-256 and embedded build identity, and stages the verified binary after
explicit approval.

Windows portable EXE activation is a separate explicitly approved operation.
It re-verifies the staged manifest, rejects MSI-managed and standard Program
Files installations, retains a rollback copy and restores the previous binary
if post-replacement verification fails. MSI, DEB, RPM, PKG and Flatpak
installations use their native installers or package managers. The MCP
`update_check` remains read-only; it never downloads, installs or replaces a
running executable. No background updater or silent self-update is used.

## 4. Native distribution strategy

The current release pipeline publishes direct platform binaries and native packages rather than ZIP/TAR archives. Portable executables remain available for manual installations, alongside Linux DEB/RPM, Flatpak, Windows MSI and macOS PKG distribution.

Current distribution:

| Platform | Preferred deliverables | Notes |
| --- | --- | --- |
| Windows | Standalone `.exe`, per-user `.msi` installer | one executable includes the MCP server and update CLI; it does not create a service or register clients. Authenticode signing remains pending. |
| Linux | `.deb`, `.rpm`, Flatpak CLI bundle, portable binary | DEB/RPM are native host packages. Flatpak is optional and network-only sandboxed; it does not receive broad host access. |
| macOS | Standalone binary and stable-only `.pkg` | PKG is currently unsigned/not notarized. No public Homebrew tap is published; that channel remains deferred. |
| Cross-platform | Checksums, release manifest and Sigstore provenance | Every artifact maps to the same immutable source tag; SBOM generation remains planned. |

### Flatpak decision

Flatpak is an optional CLI distribution for the headless MCP server, not a
desktop application. It can be launched by a host MCP client through
`flatpak run` while keeping the server inside its own sandbox. The bundle is
limited to network access for remote APIs. Configuration, cache and staging
files remain in Flatpak's private per-app XDG directories. It receives no
`home`, `host`, device, D-Bus, service or broad filesystem permissions.

The GitHub release bundle is architecture-specific and uses the Freedesktop
Platform runtime. Updates must be performed by reinstalling the newer bundle
through Flatpak, never by replacing files inside `/app`. The embedded update CLI
may inspect and stage signed releases, but it must not activate a Flatpak-managed
installation. A Flathub submission is a separate future task because it must
build from source and meet Flathub's additional requirements.

### Packaging rules

- Do not treat a ZIP archive as the preferred Windows user experience.
- Keep a standalone `.exe` available for portable/manual setup.
- Publish per-user MSI packages on development prereleases and tagged RC/stable releases. Disposable install, upgrade, repair and uninstall tests pass in CI. Authenticode signing remains pending.
- Keep Flatpak optional and sandboxed; use DEB/RPM where host-level package integration is required.
- Do not create packages that install a service, open a network port, alter
  firewall rules, or register clients without explicit opt-in.
- Never bundle API credentials or machine-specific configuration.
- Package names, executable names and config paths must be stable and
  documented before the first stable native installer release.

## 5. Machine-readable release intelligence

Release history should be useful to an AI agent, not just a list of GitHub
pages for a person to read.

Release intelligence is implemented. Schema v1 in
`docs/release-manifest.schema.json` binds each release to its version, channel,
tag, commit and distributable artifacts with SHA-256 checksums. The development
and tagged-release workflows generate and sign the final manifest and publish
its Sigstore bundle. The core MCP server exposes read-only `project_info`,
`release_latest`, `release_history`, `release_notes` and `update_check` tools.
`update_check` compares versions and reports a recommendation; it never
downloads or installs an update. The embedded updater handles signed staging
only after explicit approval.

## 6. Permission model and agent trust

The permission model is a core product feature, not a final polish task.

The design should distinguish:

- **Discovery:** list available capabilities and explain their risk.
- **Read:** retrieve status and information without changing state.
- **Action:** perform a defined state change.
- **Administration:** install software, change configuration, manage services,
  register clients, or alter security-sensitive settings.
- **Update:** download and replace project binaries or packages.

Permissions should be explicit, default-deny for consequential operations,
and as narrow as the upstream API permits. Tool descriptions should state
side effects and required approval. The server must validate authorization
itself; an AI agent's statement that a user approved something is not a
security boundary.

Current implementation: `tactical.allow_write` gates write-tool registration,
while Tactical applies the API key user's permissions to each request. Before
a mutation, the MCP server requires a signed, expiring, single-use
multi-round-trip elicitation response bound to the exact tool call. Clients
without elicitation support fail closed. The connected client is responsible
for presenting the request to the user; this gate does not replace Tactical
authorization or make the client itself a trusted identity provider.

Where practical, use separate credentials or capability scopes for separate
integrations. Log security-relevant actions without logging secrets. Provide
clear errors when an action is denied, and explain the permission needed
without revealing credential material.

## 7. Testing and automation strategy

The project is also a proving ground for reliable human/AI software automation.
The release process should be tested as a product feature.

Required test layers:

1. **Unit tests:** permissions, version parsing, manifest validation, platform
   selection, config edits and rollback logic.
2. **Contract tests:** MCP schemas, API adapters, release manifest schema and
   installer/client registration formats.
3. **Integration tests:** install, upgrade, repair, rollback and uninstall in
   disposable Windows/Linux/macOS environments.
4. **Release workflow tests:** candidate tags, stable tags, invalid tags,
   missing changelog sections, dirty/mismatched source, failed builds,
   checksum mismatch and interrupted publication.
5. **Security tests:** tampered downloads, invalid signatures, path traversal,
   config injection, credential leakage, privilege escalation and
   unauthorized update attempts.
6. **Agent usability tests:** provide an agent with only the published manifest,
   project resources and release notes; verify it can identify the installed
   version, explain available fixes and recommend a safe update without
   inventing compatibility claims.
7. **Human usability tests:** a clean machine can install, configure, register,
   upgrade and remove the product using documented steps.

Use disposable VMs or test users for installer and client-registration tests.
Never use a real user's AI configuration as an unbacked test fixture.

## 8. Phased roadmap

### Phase A: Product definition and documentation

- [x] State that the project is independent and not an official Tactical RMM
  product or affiliated project.
- [x] Document the product motivation and core principles.
- [x] Define core, adapters, installer and updater boundaries.
- [x] Record native packaging direction and Flatpak caveat.
- [x] Define machine-readable release metadata and agent-facing release
  intelligence.
- [x] Define security, testing and automation expectations.
- [x] Initial product direction approved; proceed in small, testable phases.

### Phase B: Core identity and release metadata

- [ ] Revisit product name and repository/binary naming without breaking
  existing users or published release URLs.
- [x] Define and version a public release-manifest JSON schema
  (`docs/release-manifest.schema.json`, schema version 1).
- [x] Implement a Go manifest generator that binds GitHub release metadata,
  the exact tag commit and every artifact's SHA-256 checksum.
- [x] Add tagged-release automation to attach `release-manifest.json`.
- [x] Add bounded read-only MCP tools for project identity, latest release,
  release history, exact release notes and SemVer update checks.
- [x] Add standalone mode so project/release intelligence runs without
  Tactical RMM configuration or credentials.
- [x] Add tests for SemVer precedence, manifest validation, artifact mapping,
  release API behaviour and tool responses.
- [x] Verify the manifest is attached to a newly published development release (`v0.1.0-rc.2.dev.34.1`) with its Sigstore bundle and checksums.
  The historical 0.1.0-rc.2 release remains unchanged.

### Phase C: Native packaging

- [x] Configure first-class standalone Windows AMD64/ARM64 executables.
- [x] Configure Linux AMD64/ARM64 DEB/RPM packages and portable binaries.
- [x] Pass disposable DEB/RPM install, upgrade and removal tests in CI.
- [x] Design per-user Windows MSI packages for AMD64/ARM64; development prereleases and tagged RC/stable releases. Packages include the single core executable with embedded update commands.
- [x] Pass disposable Windows Installer install, major-upgrade, repair and uninstall tests in CI.
- [ ] Add Authenticode signing and validate rollback/recovery behavior.
- [x] Remove ZIP/TAR archives from the next-release GoReleaser configuration.
- [x] Implement the optional AMD64/ARM64 Flatpak bundle builder, network-only permission model and operator documentation.
- [x] Pass Flatpak runtime/install/upgrade smoke tests in CI and publish the first bundles.
- [x] Verify direct binaries, Linux packages, checksums and signed metadata in an automatic development release.
- [ ] Validate macOS PKG upload plus checksum/signature coverage in a stable tagged release; MSI upload is covered by automatic development prereleases and tagged RC/stable releases.
- [x] Add macOS AMD64/ARM64 PKG builder and lifecycle test coverage.
- [x] Pass macOS PKG install, upgrade, reinstall and uninstall tests in CI.
- [ ] Configure Apple Developer ID signing/notarization and evaluate a public Homebrew tap.

### Phase D: Separate AI-client installer

- [x] Write `docs/CLIENT_INSTALLER_SPEC.md` with component boundaries, CLI contract, initial support matrix, dry-run/apply/undo model, transaction ownership and test requirements.
- [x] Create a separate Go module with an explicit compatibility contract at `client-installer/`.
- [x] Inventory the initial client set and their documented MCP registration formats.
- [x] Implement read-only detection/planning and JSON conflict inspection for Claude Desktop, Cursor and Windsurf.
- [x] Implement explicit, backed-up apply/undo transactions for those three JSON adapters, including hash-guarded rollback.
- [x] Add CLI-managed conflict inspection and backed-up registration for Claude Code, Codex CLI, Gemini CLI and OpenCode through their official CLIs; validate all four in isolated disposable profiles and merge only the requested registration.
- [x] Add OpenCode staged native-CLI registration with isolated-profile apply/inspect/undo tests; strict JSON only, with JSONC remaining preview-only.
- [ ] Add VS Code conflict inspection and safe registration after its profile and CLI semantics are proven.
- [x] Add exact tested-version gates and disposable-profile integration tests for Claude Code, Codex CLI, Gemini CLI and OpenCode.
- [ ] Expand tested client-version ranges and continue validating partial-failure recovery.
- [ ] Keep manual registration available for unsupported clients.

### Phase E: Update intelligence and controlled updating

- [x] Add release-manifest fetching/validation and stable/prerelease channel
  selection. Metadata caching remains a later optimization.
- [x] Add update-check recommendations that never mutate the host.
- [x] Define artifact verification and release-signing policy in `docs/UPDATE_AGENT_SPEC.md`.
- [x] Configure Cosign keyless signing and exact GitHub OIDC identity verification in both release workflows; the automatic development release passed end-to-end.
- [x] Embed signed-manifest verification, platform artifact selection and explicitly approved staging in the primary trmm-mcp executable.
- [ ] Add signed-manifest status to the core MCP read-only release tools.
- [ ] Implement OS-specific update apply/rollback and package-manager integration.
- [ ] Add explicit approval/policy gates and security tests before enabling
  installation through an agent.

### Phase F: Agent and human workflow validation

- [ ] Test the complete journey on clean disposable machines.
- [ ] Test CI and release failure paths, not just successful publication.
- [ ] Validate that agents can explain release history and recommend updates
  from machine-readable data.
- [ ] Publish a support matrix and operational troubleshooting guide.

### Phase G: Personal API integrations

- [ ] Define a safe declarative integration format and evaluate OpenAPI import.
- [ ] Let users label and manage their own integrations as personal adapters.
- [ ] Require an explicit operation allowlist and read-only defaults.
- [ ] Map each operation to a permission level and require approval for writes.
- [ ] Keep credentials in local secret storage and never return them to agents.
- [ ] Add schema validation, endpoint restrictions, rate limits and contract tests.

### Phase H: Tactical AI handbook and guided operations

- [x] Define the embedded handbook, guided MCP prompt, compatibility feedback loop and safe automation requirements in `docs/TACTICAL_AI_HANDBOOK_SPEC.md`.
- [x] Inventory current Tactical API tools and map them to task-oriented AI workflows.
- [x] Embed curated, versioned Tactical documentation and expose read-only handbook tool/resources.
- [x] Expose a discoverable MCP prompt that guides discovery-first, evidence-led operations.
- [x] Add safe API compatibility probes, drift classification and sanitized maintainer-report guidance.
- [x] Connect compatibility findings to release notes and update intelligence through existing read-only release tools.
- [x] Validate the compatibility probes, handbook resource and prompt against one real read-only Tactical instance over MCP stdio.
- [ ] Validate slash-command discovery in OpenCode and verify prompt/handbook behaviour in at least one additional MCP client.

## 9. Scope control and decisions still open

The following decisions require evidence or maintainer approval before
implementation:

- Final product name and whether the repository/module is renamed.
- Exact list of supported AI clients for the first installer release.
- Windows MSI technology, signing identity and install scope (per-user vs
  per-machine).
- Linux package formats and repository hosting.
- macOS signing/notarization and distribution channel.
- Release manifest schema and compatibility policy.
- Whether update verification uses Sigstore/cosign, GitHub artifact
  attestations, or another documented signing/provenance mechanism.
- Which operations may be automatically approved by local policy, if any.
- Whether the optional installer has a CLI only or later gains a desktop UI.

Do not implement all roadmap items at once. Deliver small, independently
testable increments. Preserve the single-binary core as the default experience.
