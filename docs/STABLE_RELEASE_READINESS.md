# Stable release readiness

Status: NOT READY

This file is the machine-enforced stable-release gate. `scripts/check-release.sh` requires the exact line `Status: READY` for a stable SemVer tag. Prerelease tags remain available for validation.

## Completed controls

- Windows MSI bundles the architecture-matched `trmm-mcp-setup.exe` helper for AMD64 and ARM64.
- Interactive MSI setup displays the full MIT License and requires acceptance; it installs the current release notes, project/installer notice and user/operator documentation, plus a Start Menu shortcut to the interactive documentation menu.
- Windows MSI adds the canonical per-user install directory to the current user's PATH, preserves existing entries, keeps the entry across upgrades/repair, and removes it on uninstall. AMD64/ARM64 MSI package builds and embedded hook-table inspections pass; the disposable Windows lifecycle test asserts PATH add/preservation/removal and exact restoration.
- Client registration apply requires separate MIT License acceptance and project-notice acknowledgement; non-interactive use must pass both explicit acknowledgement flags.
- Installer `status` and `doctor` commands return schema-versioned JSON and actionable diagnostics.
- VS Code stable user settings and OpenCode JSONC use comment-preserving, conflict-safe, backed-up transactions and guarded undo.
- GitHub stable-release environment `stable-release` has a required reviewer protection rule. Administrator bypass is disabled. The only current repository collaborator is the owner, so self-review is permitted until a second trusted reviewer is added.
- Repository ruleset `Protect version tags from updates and deletion` is active for `refs/tags/v*`; version tags cannot be updated or deleted and the ruleset has no bypass actors.
- Development and tagged-release publication jobs share `trmm-mcp-release-publication` concurrency with cancellation disabled.
- All GitHub Actions references in repository workflows are pinned to verified full commit SHAs.
- Code signing is intentionally deferred until after the first stable release and is not a blocker.
- Linux package testing may be supplemented by community testers as agreed; it is not an additional release blocker beyond automated tests available in CI.

## Still required before changing status to READY

- Run the complete CI workflow on the final reviewed commit, including both Go modules, race tests, vet, vulnerability scanning, MSI packaging, Windows MSI install/upgrade/repair/uninstall lifecycle, Linux package tests and macOS PKG lifecycle.
- Review the resulting workflow run and published prerelease assets/checksums; resolve every failure.
- Reconcile the final audit report against the exact commit and CI evidence.
- Confirm the release reviewer and approve the stable deployment through the protected GitHub environment.
- Verify that the exact stable tag points to the audited commit on `main`.

Do not change this status to READY merely to make a tag pass. Stable publication must follow the final audit and verified CI run.
