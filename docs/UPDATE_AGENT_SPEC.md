# Update Agent and Artifact Verification Specification

Status: signed-manifest verification, platform planning and verified staging
are implemented in the embedded `trmm-mcp update` CLI. The core MCP `update_check`
remains read-only. Explicitly approved activation is implemented for Windows
portable EXE installations, with signature re-verification and rollback. MSI
and Linux/macOS package-managed installations must use their native installers;
Linux/macOS portable activation and package-manager update automation remain future work.

## 1. Goals

Allow an AI agent to explain whether a newer release exists, which fixes it
contains, which artifact matches the host, and what an update would change.
When a human explicitly approves installation, the embedded update CLI can verify,
stage and apply the update safely.

The MCP server must never silently update itself merely because an agent called
an update-check tool or because a newer version exists.

## 2. Trust model

The release manifest is the source of truth for release identity and artifact
metadata. A checksum alone detects accidental corruption but does not prove
who published the checksum. The manifest must therefore be signed.

Preferred release-signing model:

- Use Sigstore Cosign keyless blob signing from the GitHub Actions release
  workflow, authenticated through GitHub OIDC.
- Sign the final `release-manifest.json` and publish its Sigstore bundle as
  `release-manifest.sigstore.json`.
- Verify the bundle against the exact expected workflow identity for the
  repository and tagged release, with OIDC issuer
  `https://token.actions.githubusercontent.com`.
- Do not accept a signature merely because it chains to a public CA. The
  repository, workflow path and tag identity must match the pinned policy.
- After signature verification, validate the manifest schema, tag, commit,
  channel, platform, architecture, artifact size and SHA-256 values.
- Downloaded artifacts must match the manifest hash before they can be staged.

A release manifest signature authenticates the release metadata and its
artifact hashes. It does not replace platform-native code signing.

### Windows signing status

MSI and EXE artifacts are currently unsigned. Sigstore release signing can
prove that a release came from the expected GitHub workflow, but it does not
create a Windows Authenticode publisher identity or SmartScreen reputation.
Treat the current MSI packages as unsigned developer distribution until an
Authenticode certificate, signing step and local verification test are added.
Never describe an unsigned MSI as signed or from a verified publisher.

### Signing order

1. Build all direct binaries and native packages from the tagged commit.
2. Generate SHA-256 checksums.
3. Build and validate the release manifest from the exact release assets.
4. Sign the final manifest and upload its Sigstore bundle.
5. Verify the signature in the release workflow before declaring publication
   successful.
6. Publish release metadata and record the signing identity.

The manifest must be finalized before it is signed. Do not mutate it after
signing. If an asset changes, regenerate and re-sign the manifest.

## 3. Update lifecycle

### Read-only discovery

The existing `update_check` operation remains read-only. It may report:

- installed version and build identity;
- latest version on the selected channel;
- whether an update is available;
- release date, notes and changelog summary;
- matching OS, architecture and package format;
- whether manifest fields and artifact metadata are internally consistent.

The core MCP tool does not yet verify the Sigstore bundle. Signature verification
is performed by the embedded `trmm-mcp update` CLI.

It must not download or write files.

### Explicit update plan

The `trmm-mcp update plan` command produces a deterministic JSON plan
containing the signed source release, target version, channel, tag, commit,
publication time, release URL, host OS/architecture, selected artifact name
and format, download URL, expected size/hash, and verified signer identity.
The core MCP `update_check` compares the running build version with the selected
release and reports the companion helper plan/stage commands. Planning remains
read-only: it does not mutate files, activate a binary or restart a process.

The plan is informational. It does not acquire elevated privileges or mutate
the host.

### Download and stage

The embedded `trmm-mcp update stage` command implements verified staging
and requires explicit `--yes` approval. It:
1. fetches the manifest and signature bundle over HTTPS from the pinned upstream
   repository;
2. verifies the Sigstore identity and signature before trusting manifest fields;
3. rejects an unexpected repository, tag, channel, OS, architecture or format;
4. downloads to a unique private staging directory with restrictive permissions;
5. enforces a maximum artifact size and rejects archive extraction;
6. verifies exact byte count and SHA-256;
7. executes the staged binary's `-version` command and verifies embedded
   version and full commit against the signed manifest;
8. stores the manifest, Sigstore bundle and a staging transaction record;
9. reports the staged artifact as `staged-not-installed`.

The helper stages portable core binaries only. Windows portable activation
is now available as a separate, explicitly approved CLI operation:

```powershell
trmm-mcp update activate --stage-dir <verified-stage-directory> --install <absolute-path-to-portable-trmm-mcp.exe> --yes
```

Activation re-verifies the staged manifest signature, binds metadata and
binary hash to the signed manifest, checks the staged executable's embedded
version and commit, rejects downgrades, and checks that the installed target
has not changed since preflight. It prepares the replacement beside the
installed executable, retains a timestamped rollback copy, and verifies the
new executable after replacement. If post-replacement verification fails, it
attempts to restore the previous executable and reports any rollback failure.

This first activation implementation is deliberately limited to Windows
portable EXE installations. It rejects the standard Program Files locations
and checks both per-user and machine uninstall registry hives for the
`trmm-mcp` MSI product. If the registry cannot be inspected, activation
fails closed. MSI updates must use the MSI major-upgrade path.

Activation does not restart services or terminate running processes. Stop the
MCP process/service before activation. If Windows refuses to move the
executable because it is still in use, activation fails without forcing
termination. Linux/macOS and package-managed updates remain outside this
activation path.

The current direct-binary format is preferred because it avoids archive
extraction and reduces the update attack surface.

On Linux and macOS, use same-filesystem staging and atomic rename where
supported. Preserve owner, mode and relevant extended attributes. Native
package managers remain the preferred update mechanism for DEB/RPM/PKG/Flatpak
installations; do not bypass their package databases.

## 4. Channel and version policy

- Stable is the default channel.
- Prerelease updates require an explicit preview-channel choice.
- Use SemVer precedence, not lexical string comparison.
- Reject a release whose tag, manifest version, embedded version or commit
  identity disagree.
- Reject a lower version during normal update flow.
- Rollback is a separate action that selects a previously verified release.
- Do not automatically jump channels (stable to prerelease or the reverse).
- A release that has been withdrawn or marked unsafe must not be offered as a
  normal update.

## 5. Agent-facing MCP boundary

Keep read-only MCP intelligence and explicitly approved update CLI operations separated by capability. The update CLI is embedded in the same `trmm-mcp` executable; there is no separate updater binary.

| Interface | Reads | Writes | Approval |
|---|---|---|---|
| MCP `update_check` | release metadata | none | none |
| embedded CLI `update check` / `update plan` | signed manifest and platform metadata | none | none |
| embedded CLI `update stage` | verified artifact | staging files only | explicit `--yes` |
| embedded CLI `update activate` | verified stage and portable Windows EXE | target executable plus rollback copy | explicit `--yes` |
| future MCP `update_apply` | staged artifact and current binary | executable/package state | explicit |
| future MCP `update_rollback` | transaction record and backup | executable/package state | explicit |

The default MCP server tool set remains read-only. Its `project_info` and
`update_check` results report embedded update CLI availability, exact `plan`/`stage` argument
arrays, platform-scoped activation support, the Windows portable activation
command template, explicit-approval and stopped-server requirements, rollback
guarantees, and native package-manager guidance. Platform support must not be
presented as proof of the current executable's installation type. The current
MCP release check does not identify MSI ownership, so it reports current-install
activation support as unknown and directs MSI users to Windows Installer. Staging and activation remain
separate CLI operations; they are not exposed as mutating MCP tools.
Agents should present the stage command for explicit user approval and must
not infer approval from the read-only check. The update CLI receives its
read-only GitHub token through the configured environment variable; tokens
are never returned in MCP output.

A human-readable confirmation must identify the exact version, channel,
artifact, hash, expected restart and rollback behavior. Non-interactive
automation must require an explicit policy flag and a narrowly scoped policy
that the user configured locally.

## 6. Failure handling

Treat each of these as a hard stop:

- invalid or missing signature bundle;
- signer identity or OIDC issuer mismatch;
- manifest schema, tag, commit or channel mismatch;
- artifact checksum or size mismatch;
- unsupported platform/architecture;
- unexpected downgrade;
- insufficient disk space;
- destination outside the managed installation directory;
- changed executable or config since the plan was generated;
- inability to create or verify a rollback copy.

A failed update must leave the current installation usable. If rollback itself
fails, preserve all transaction evidence and report the exact recovery action.
Never retry a partially applied replacement without first reconciling state.

## 7. Test requirements

- Tampered manifest, signature bundle and artifact are rejected.
- Wrong repository, workflow identity, tag and OIDC issuer are rejected.
- Manifest/tag/commit/version/channel mismatches are rejected.
- Unsupported architecture and package format are rejected.
- Downgrades are refused unless rollback was explicitly selected.
- Interrupted downloads and disk-full conditions leave no install changes.
- Windows activation must fail safely when the executable is in use; it must not kill or restart the server process. Verify that the original binary remains usable.
- Linux/macOS atomic replacement and permission preservation are tested.
- Failed post-replacement version/commit verification restores the prior binary.
- Configuration files and secrets remain byte-for-byte unchanged.
- MSI major upgrades and uninstalls are tested separately from portable binary
  replacement.
- Every mutation test runs in a disposable directory, VM or test account.

## 8. Implementation phases

1. [x] Sign release manifests with Sigstore from GitHub Actions.
2. [x] Verify signature bundles in CI and in a Go verification package.
3. [ ] Add signed-manifest status to the core MCP read-only release tools.
4. [x] Add update planning and artifact selection in the embedded trmm-mcp update CLI.
5. [x] Implement verified portable-binary staging, with no installation.
6. [x] Implement explicitly approved Windows portable EXE activation, with signature re-verification, MSI/Program Files guards and rollback.
7. [ ] Implement Linux/macOS portable activation with platform-specific safe replacement and rollback.
8. [ ] Add Windows Authenticode signing when a certificate is available.
9. [ ] Add package-manager-specific update automation without bypassing native package managers.

## 9. Official references

- [Sigstore Cosign quickstart](https://docs.sigstore.dev/quickstart/quickstart-cosign/)
- [Sigstore keyless blob signing](https://docs.sigstore.dev/cosign/signing/signing_with_blobs/)
- [Sigstore signature verification](https://docs.sigstore.dev/cosign/verifying/verify/)
- [Cosign verify-blob reference](https://github.com/sigstore/cosign/blob/main/doc/cosign_verify-blob.md)
