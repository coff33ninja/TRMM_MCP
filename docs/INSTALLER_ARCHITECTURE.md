# TRMM-MCP Installer Architecture

Status: design baseline for the guided installer roadmap. This document describes the existing component boundaries and the target integration contract. It does not claim that the planned wizard or setup commands are implemented.

## 1. Goals

Provide one coherent setup experience across Windows MSI, Linux packages, macOS packages, and direct binaries while keeping the native installer responsible for installing files and the Go application responsible for validating and applying application configuration.

The Windows MSI must contain its own guided wizard. A separate Start Menu documentation menu is not an acceptable replacement for installer pages.

## 2. Component responsibilities

| Component | Owns | Must not own |
|---|---|---|
| nFPM-generated MSI plus Windows Installer database enhancement | Welcome, legal notices, license acceptance, release information, install scope/directory, feature choices, review, progress, finish | Duplicated configuration validation, direct AI-client config editing, secrets in MSI logs or command-line arguments |
| Core `trmm-mcp` Go application | Tactical configuration schema, defaults, validation, secure config persistence, connection verification, transport validation, diagnostics | AI-client registration or silent host mutations |
| `client-installer` Go module | AI-client detection, version gates, plans, explicit apply/undo transactions, client-specific validation and diagnostics | Tactical API credentials or core server configuration |
| Native package manager | Install/upgrade/repair/remove application files and package-owned metadata | Deleting user data or silently changing AI-client configuration |

The core configuration package (`internal/config`) remains the source of truth for Tactical settings and validation. The separate client-installer remains the source of truth for AI-client integration and transaction safety. Do not fork either set of rules into MSI UI authoring.

## 3. Target setup flow

1. The native installer presents its own guided UI.
2. The user reviews and accepts the license and project notice.
3. The user chooses install scope, destination, and optional components.
4. The user chooses whether to configure Tactical RMM now or later.
5. If configuring Tactical RMM, the user supplies the API endpoint and credential through a secret-safe input path, chooses transport settings, and explicitly chooses read-only or write-enabled capabilities. Read-only remains the default.
6. The installer detects supported AI clients and shows their version/support status. Detection is read-only.
7. The user selects clients to configure, or skips client integration.
8. The setup system builds a complete preview of the intended changes. Conflicts and unsupported clients are clearly identified.
9. The user confirms the exact changes.
10. The core configuration engine validates and persists Tactical settings. The client-installer applies only individually approved client transactions, with backups and undo records.
11. Verification reports separate states: installed, configuration saved, connection verified, client registration applied, and client registration verified.
12. The finish page reports results, locations, skipped work, and recovery steps.

A user may skip Tactical setup and AI-client integration independently. Installation must still succeed in a usable, clearly described unconfigured state.

## 4. Shared engine contract

The UI is presentation only. It must call existing Go logic rather than reimplementing validation.

### Core configuration engine

Extend the core CLI with a guided setup/configuration command family backed by `internal/config`:

- discover the effective configuration path without guessing or silently switching an existing user's configuration;
- build a read-only plan from typed input;
- validate all settings using the same `Config.Validate` and `ValidateServer` rules used at runtime;
- redact credentials from all summaries and diagnostics;
- persist atomically with restrictive permissions and conflict protection;
- support a connection test as a distinct, explicit action;
- preserve existing settings not selected for change;
- default Tactical write access to disabled;
- refuse insecure TLS/plaintext choices unless the user explicitly opts in and receives the warning;
- enforce the existing minimum HTTP bearer-token requirement for non-loopback listeners.

The current `config.Init` writes an example file, and `trmm-mcp -check` verifies an already-configured Tactical connection. These remain useful primitives but do not yet constitute a guided configuration engine.

### AI-client engine

Continue using the existing `trmm-mcp-setup detect/plan/apply/undo/status/doctor` capabilities. The installer UI must:
- call detection and planning without changing client files;
- show the exact plan and any conflicts;
- require explicit approval before each apply transaction;
- use the existing unique backup, atomic replacement, conflict-check, and hash-guarded undo behaviour;
- never copy Tactical credentials into an MCP client registration;
- report partial failures per client.

### UI-to-engine boundary

The MSI UI integration must not contain a second implementation of Go validation rules. Define a versioned, typed setup-request contract shared by the UI integration and Go setup engine.

Secrets must not appear in process arguments, ordinary MSI properties/logs, telemetry, or diagnostic output. The implementation spike must prove a safe secret handoff before the UI is allowed to collect an API key. Prefer an in-memory/private IPC handoff or a user-restricted, short-lived, protected request channel. If the chosen mechanism cannot guarantee secret redaction and appropriate access controls, defer API-key entry to a secure first-run prompt rather than weakening credential safety.

Do not use a plaintext temporary response file for credentials. Do not put credentials in AI-client configuration. Do not claim credentials are stored in an OS credential vault unless that storage is actually implemented and tested.

## 5. Configuration model and defaults

Existing configuration source of truth:

- `internal/config.Config`, `Default`, `Load`, `Find`, `ValidateServer`, and `Validate`.
- Default transport: stdio.
- Default HTTP listener: `127.0.0.1:8099`.
- Tactical write access defaults to false.
- Non-loopback HTTP listeners require a bearer token of at least 32 characters.
- TLS certificate verification remains enabled by default.
- Plain HTTP and disabled certificate verification require explicit opt-in.
- API keys may currently be supplied through the TOML config, `api_key_file`, or `TRMM_API_KEY`; the setup workflow must choose and document the safest supported persistence option.
- The existing example configuration contains no credential.

The guided setup must use an explicit per-user config path and must not accidentally create a configuration in the installer's current working directory. Existing config discovery and precedence must be preserved unless a separately documented migration is approved.

## 6. Installer and lifecycle constraints

- Windows MSI remains per-user by default.
- MSI installs no background service and changes no firewall rules.
- MSI does not silently register AI clients. Client integration is a separately reviewed and explicitly approved operation.
- Installation and upgrade preserve user configuration, credentials, client registrations, and transaction backups.
- Repair restores application-owned files without resetting user choices.
- Uninstall removes application-owned files and only those PATH/shortcut entries owned by the package. User configuration, credentials, and client registrations require explicit separate consent before removal.
- No silent elevation. If an operation requires privileges outside the selected scope, stop and explain.
- The UI must distinguish an installation success from a configuration or connection failure.

## 7. Packaging strategy

- Retain nFPM as the source MSI packager and keep the existing AMD64/ARM64 package definitions.
- Add a deterministic MSI enhancement stage after nFPM packaging. Windows CI uses `scripts/enhance-msi.ps1` and the built-in Windows Installer COM database API. Ubuntu CI and the development-release workflow use `scripts/enhance-msi.sh` with GNOME `msitools`. Both paths copy the source MSI, validate the expected nFPM `WelcomeDlg.License` control, convert it to `ScrollableText`, embed the MIT license as RTF, and verify the result. The Windows implementation has passed local KUSANAGI syntax and temporary-MSI database validation. The Linux implementation has bash syntax validation and is now exercised for both architectures in CI before the development-release workflow can run; its first CI execution is still pending.
- Convert long legal/documentation content to RTF and use the native `ScrollableText` control. It is specifically intended for long text such as license agreements.
- Keep the Windows deliverable a native MSI. Do not introduce WiX, WiX-derived authoring tools, a Burn bundle, or a bootstrapper unless a later, evidence-backed decision is approved.
- Retain nFPM for Linux DEB/RPM packaging.
- Keep direct binaries and the existing updater/package-manager boundaries unchanged.
- Build AMD64 and ARM64 MSI variants and retain the current upgrade-code/ProductCode/version lifecycle guarantees.
- Run the Linux enhancement stage on Ubuntu for release packaging and verify the resulting MSI lifecycle on Windows. Keep the Windows COM implementation in the Windows lifecycle test because `msitools` does not run on Windows.
- Keep configuration and AI-client operations in the shared Go engines. The MSI may present choices and a review page, but must not bypass validation, explicit consent, backup, or rollback rules. A safe API-key handoff must be proven before collecting secrets in the MSI UI.

## 8. Acceptance criteria

The installer is not complete until:
- the actual MSI wizard visibly presents the intended pages;
- the license control is scrollable and acceptance is required;
- users can configure or skip core settings and AI-client integrations;
- every proposed mutation is previewed and explicitly approved;
- credentials never appear in logs, process arguments, or client registrations;
- existing settings and unrelated client configuration survive;
- automated UI/installer tests cover navigation, validation, cancellation, failure, upgrade, repair, and uninstall;
- a manual KUSANAGI installation confirms the complete experience.
