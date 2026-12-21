# TRMM-MCP Installer and Configuration Roadmap

This is the execution checklist for replacing the current minimal MSI experience with a complete, guided installation and configuration lifecycle. Work through items in order, implement one item at a time, add/execute its tests, and mark it complete only after the evidence is recorded here.

## Working rules

- [x] Inspect repository guidance, current MSI packaging, setup-helper entry points, core configuration model, and existing MSI lifecycle tests.
- [ ] Preserve the standalone Go core and the separate `client-installer` module.
- [ ] Keep all host mutations explicit, previewable, backed up, reversible where practical, and tested.
- [ ] Never expose API keys, tokens, passwords, or other secrets in UI, logs, plans, backups with weak permissions, or test output.
- [ ] Do not create services, alter firewall rules, silently elevate, or silently register AI clients.
- [ ] Preserve existing user configuration and AI-client settings during install, upgrade, repair, and uninstall.
- [ ] Do not commit, push, tag, or publish without explicit authorization.
- [ ] Keep stable release publication blocked until the full installer experience has passed manual acceptance.

## Phase 0: Architecture and baseline

- [x] Audit current repository guidance and installer/configuration boundaries.
- [x] Confirm current MSI is nFPM-generated with `minimal_ui: true`, and that its Start Menu helper shortcut is separate from the MSI wizard.
- [x] Confirm current MSI lifecycle tests inspect MSI tables and quiet install behaviour, not the actual interactive wizard experience.
- [x] Evaluate native MSI UI authoring options and reject WiX v7 as a build dependency because its binary EULA and revenue-linked maintenance terms do not meet the project's no-fee requirement. No EULA was accepted.
- [x] Prove on a temporary copy of the existing nFPM MSI that Windows Installer database editing can convert the license control to `ScrollableText` and supply RTF content. The published/downloaded MSI was not modified.
- [x] Implement `scripts/enhance-msi.ps1` as the Windows COM enhancement and verification path, and `scripts/enhance-msi.sh` as the Ubuntu `msitools` release path. Both copy the source MSI, validate the expected dialog/control, embed the scrollable RTF license, and fail closed on unexpected package layout. Windows COM validation passed locally; Linux execution awaits CI.
- [x] Add Windows COM preservation snapshots for MSI properties, custom actions, and install sequencing; verify the enhanced MSI retains those tables.
- [x] Add a Linux `msitools` enhancement path that also compares MSI summary identity, properties, custom actions, and install sequencing before/after modification.
- [x] Add both-architecture msitools enhancement smoke tests to CI and wire the enhanced MSI outputs into the development-release artifact/checksum path. These workflow steps are implemented but remain unexecuted until CI runs.
- [x] Define a shared configuration/setup engine so MSI UI, CLI setup, and non-Windows setup paths use the same validation and safety rules.
- [x] Document platform differences and the boundary between native package installation and post-install configuration.

## Phase 1: Guided installer experience

- [ ] Replace the minimal MSI experience with a real guided Windows installer wizard.
- [ ] Add a welcome page explaining TRMM-MCP, MCP, prerequisites, and what the installer will change.
- [ ] Complete and visually verify a genuinely scrollable MIT License page with explicit acceptance; declining must cancel installation.
- [x] Add native `ScrollableText`/RTF enhancement and extend Windows MSI lifecycle checks to require that control. Windows COM enhancement and database readback passed locally; Linux msitools path is now covered by CI but awaits its first run. The actual interactive wizard remains untested.
- [ ] Add the project/installer notice page.
- [ ] Add current release information and links to installed documentation.
- [ ] Add installation scope and destination selection where supported; explain per-user versus elevated/all-user implications.
- [ ] Add component/feature selection with clear descriptions and safe defaults.
- [ ] Add a review page showing every selected action before applying it.
- [ ] Add progress, actionable failure reporting, and a finish page with paths and next steps.
- [ ] Remove the misleading requirement to use a separate Start Menu documentation menu as a substitute for installer pages. Retain any standalone documentation utility only if it has a clear, optional purpose.

## Phase 2: Core application configuration

- [ ] Audit and specify all existing core settings and their defaults, validation, precedence, and platform storage locations.
- [ ] Design an interactive first-run configuration flow for Tactical RMM connection settings.
- [ ] Support skipping Tactical configuration and completing it later.
- [ ] Collect the Tactical API URL and API key securely; never echo or log the key.
- [ ] Explain TLS verification and plaintext HTTP risks; secure defaults must remain enabled.
- [ ] Explain read-only versus write-enabled permissions and require a separate, explicit opt-in for write-enabled tools.
- [ ] Support API-key file storage or an OS-protected credential mechanism where practical; document the security model and fallback.
- [ ] Configure transport and HTTP listener settings only when the user chooses that deployment mode; enforce authentication requirements for non-loopback listeners.
- [ ] Validate configuration before saving and use atomic writes, restrictive permissions, backups, and conflict detection.
- [ ] Provide a safe configuration summary that redacts secrets.
- [ ] Add configuration validation and connection-test results without treating an unverified connection as success.

## Phase 3: AI-client integration

- [ ] Audit the existing client detection, planning, apply, undo, status, and doctor capabilities against the supported-client matrix.
- [ ] Add an installer page listing detected supported AI clients, versions, support status, and configuration locations.
- [ ] Allow users to select which detected clients to configure, skip all clients, or provide a manual target where supported.
- [ ] Explain standalone versus Tactical-integrated registration and the read-only/write-enabled permission distinction.
- [ ] Preview exact per-client changes before applying them.
- [ ] Back up existing client configuration and preserve unrelated settings.
- [ ] Require explicit confirmation for each client configuration transaction; never silently overwrite conflicts.
- [ ] Validate each resulting registration and report per-client success, skip, conflict, or failure.
- [ ] Provide manual setup guidance for unsupported clients and remote-only integrations such as ChatGPT.
- [ ] Keep client registration an explicit opt-in action; the MSI must not silently modify AI-client configuration.

## Phase 4: Review, apply, and verification

- [ ] Build a consolidated review screen for install location, components, core configuration, credential handling, and client integrations.
- [ ] Make the final confirmation identify every host mutation.
- [ ] Apply operations in a defined order with transaction records and rollback/undo paths.
- [ ] Verify installed binaries, versions, PATH changes, configuration syntax/permissions, and selected integrations.
- [ ] Verify Tactical connectivity only when configured and explicitly requested.
- [ ] Distinguish installed, configured, reachable, and fully verified states in the result.
- [ ] Provide actionable recovery instructions for partial failures without falsely reporting overall success.

## Phase 5: Post-install configuration and diagnostics

- [ ] Reconcile and implement a consistent CLI command surface for interactive setup, configuration inspection/editing/validation, client management, and diagnostics.
- [ ] Add or improve an interactive `setup` workflow using the shared setup engine.
- [ ] Add safe `config show`, `config validate`, and `config edit` capabilities as appropriate to the existing CLI architecture.
- [ ] Add supported-client list/configure/remove operations without bypassing existing transaction safeguards.
- [ ] Improve `doctor` to diagnose installation, configuration, credentials presence (without revealing values), client compatibility, and connectivity.
- [ ] Ensure commands work from PATH and provide clear help/version output across supported operating systems.

## Phase 6: Upgrade, repair, and uninstall lifecycle

- [ ] Preserve user configuration, credentials, and client integrations during upgrades.
- [ ] Detect and report configuration schema changes or incompatible settings before migration.
- [ ] Back up configuration before any migration and provide recovery instructions.
- [ ] Ensure repair restores application files without resetting user choices or overwriting configuration.
- [ ] Make uninstall distinguish application files from user data and integrations.
- [ ] Ask before removing configuration, credentials, backups, or AI-client registrations.
- [ ] Remove only installer-owned PATH entries, shortcuts, and files; preserve unrelated user changes.
- [ ] Extend lifecycle tests for fresh install, upgrade, repair, rollback, and uninstall with preserved user data.

## Phase 7: Quality, documentation, and release readiness

- [ ] Add automated tests for every wizard page/control, license scrolling/acceptance, configuration validation, secret redaction, review, and failure paths.
- [ ] Add interactive Windows MSI tests or an equivalent UI automation test that proves the actual wizard works; MSI table inspection alone is insufficient.
- [ ] Add cross-platform tests for shared configuration/setup logic.
- [ ] Run formatting, all Go tests, vet, security checks, native builds, and the full packaging lifecycle matrix.
- [ ] Update README, Windows guide, client installer specification, security documentation, and release notes to match implemented behaviour.
- [ ] Perform a manual KUSANAGI install, configuration, upgrade, repair, and uninstall acceptance test.
- [ ] Review the complete diff and all test evidence with the user before any commit or push.
- [ ] Obtain explicit user approval before pushing changes or publishing any release.

## Architecture decision record: Windows installer technology

**Decision: retain nFPM as the MSI packager and add a deterministic Windows Installer database enhancement stage. Do not introduce WiX, WiX-based wrappers, or any tool with revenue-linked licensing or maintenance fees.** The deliverable remains a native MSI. The release path uses free `msitools` on Ubuntu; Windows lifecycle tests also exercise the built-in Windows Installer automation API. The first Windows proof of concept passed locally. The Linux path is implemented and gated by CI, but its first CI run is still pending.

Evidence and rationale:
- nFPM already creates the real MSI package used by the project, including AMD64/ARM64 payloads, per-user installation, upgrade identity, shortcuts, and deferred PATH custom actions. Replacing it is unnecessary for the first wizard improvements.
- The current MSI has only `WelcomeDlg`, `ProgressDlg`, and standard exit/error dialogs. Its license is a `Text` control, which explains why the text is not scrollable.
- Microsoft documents `ScrollableText` as the native Windows Installer control intended for long text such as license agreements. It accepts RTF in the Control table's Text column.
- A temporary copy of the existing MSI was successfully modified through the built-in `WindowsInstaller.Installer` COM database API: the `WelcomeDlg.License` control became `ScrollableText` and received RTF. The original MSI was not changed. This proves the first required enhancement without WiX.
- Windows Installer stores dialog definitions, controls, navigation events, and UI sequence in MSI database tables. Custom dialog pages can be added by authoring the relevant rows while preserving the existing package and execution tables.
- `msitools` provides low-level MSI database editing and inspection on Linux, including `msibuild` SQL updates and `msiinfo` table exports. Its project documentation says it does not work under Windows, so Windows lifecycle verification continues to use the native COM API. The release workflow is Ubuntu-based, making `msitools` the no-fee fit for the release enhancement stage.

Implementation constraints:
- Keep MSI per-user by default and preserve the existing product/upgrade identity strategy deliberately.
- No service installation, firewall changes, silent elevation, or automatic AI-client registration.
- Configuration and AI-client registration must use the existing guarded Go setup logic, with explicit review/consent and rollback. The MSI UI must not bypass those safeguards.
- The MSI must display its own wizard pages. A Start Menu helper shortcut is not a substitute for wizard UI.

Source references reviewed: nFPM MSI configuration; Microsoft Windows Installer `ScrollableText` control, Control table, UI/dialog authoring, and database APIs; GNOME msitools project documentation. Revisit this decision only if the native MSI database approach fails the required validation or lifecycle tests.
