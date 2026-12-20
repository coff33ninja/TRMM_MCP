# trmm-mcp-setup

A separate Go module for optional AI-client discovery and safe, reversible MCP registration of the independent `trmm-mcp` executable.

## Implemented status

The installer currently supports read-only detection/planning and explicit, backed-up apply/undo for nine clients. All four CLI-managed clients use the shared staged-CLI transaction engine:

- **Claude Code**: official `claude mcp add --scope user` CLI, executed against an isolated `CLAUDE_CONFIG_DIR` staging profile.
- **Codex CLI**: official `codex mcp add` CLI, executed against an isolated `CODEX_HOME` staging profile.
- **Gemini CLI**: official `gemini mcp add --scope user` CLI, executed against an isolated `GEMINI_CLI_HOME` staging profile. On Windows, its npm `.cmd` shim is resolved to Node.js plus the package entrypoint without invoking a shell.
- **OpenCode**: official `opencode mcp add --global` CLI, executed against an isolated `OPENCODE_CONFIG_DIR` staging profile. On Windows, its npm `.cmd` shim is resolved to the package's native executable without invoking a shell.
- **Claude Desktop, Cursor, Windsurf and Google Antigravity**: JSON file adapters. Antigravity uses its documented global `mcpServers` configuration file.

VS Code stable user-profile `settings.json` and OpenCode `opencode.jsonc` now use a comment-preserving JSONC editor. It retains existing comments, formatting, unrelated settings and trailing-comma style, rejects duplicate keys and malformed JSONC, refuses a conflicting server name, and uses the same backed-up atomic transaction and guarded undo as the JSON file adapter. VS Code custom profiles can be targeted with an explicit absolute `--config-path`; Insiders profiles are not auto-detected.

The CLI extension point is the `ClientAdapter` interface in `internal/cliadapter`. Each registered adapter declares its staging environment, isolated config location, tested version range and apply gate. The shared engine owns the transaction lifecycle; a new CLI adapter supplies only its native command, config inspection, staged validation and registration merge. Preview definitions are visible to detection/planning but cannot execute apply.

## Build and inspect

~~~powershell
go test ./...
go build -trimpath -o trmm-mcp-setup.exe ./cmd/trmm-mcp-setup

trmm-mcp-setup.exe detect
trmm-mcp-setup.exe detect --json
trmm-mcp-setup.exe plan --binary "C:\tools\trmm-mcp.exe"
trmm-mcp-setup.exe plan --binary "C:\tools\trmm-mcp.exe" --client codex-cli --json
trmm-mcp-setup.exe status --json
trmm-mcp-setup.exe doctor --binary "C:\tools\trmm-mcp.exe" --json
python -m json.tool docs/status.schema.json > $null
python -m json.tool docs/doctor.schema.json > $null
~~~

Detection does not open AI client UIs or change configuration. For all four CLI-managed clients it invokes only the executable's `--version` command, reports the detected version and compatibility status, and honours `CODEX_HOME`, `CLAUDE_CONFIG_DIR`, `GEMINI_CLI_HOME` and `OPENCODE_CONFIG_DIR`. Apply repeats the version check, copies the current profile into a temporary isolated profile, and invokes the native CLI with the client's documented profile override. It validates the staged result, extracts only the requested MCP registration, merges that entry into the latest live configuration, and commits with displaced-version verification. The live profile is never passed to the CLI. If unrelated changes appear in the staged profile, apply stops before touching the live configuration. Versions outside the tested range remain detection/plan-only.

## Interactive information menu and acknowledgements

Run `trmm-mcp-setup menu` to browse the MIT License, project and installer notice, current release notes, project overview, Windows guide, client-installer guide and security audit. These documents are shipped in the Windows MSI beside the executables under the installation directory. The MSI uses the repository `LICENSE` file as its interactive Windows Installer license text. Before `apply` changes a client profile, an interactive run displays the license and project notice and asks for separate acknowledgements. Non-interactive runs must pass both `--accept-license` and `--acknowledge-notice` in addition to `--yes`. Declining either acknowledgement aborts before client configuration is changed. Read-only `detect`, `plan`, `status` and `doctor` do not require acceptance.

## Permission choice for integrated mode

Standalone mode does not connect to Tactical RMM and has no Tactical write permission. Integrated mode always registers an explicit `TRMM_ALLOW_WRITE` override so the user's choice takes precedence over `tactical.allow_write` in the protected server TOML:

- `read-only` sets `TRMM_ALLOW_WRITE=false` and is the safe default.
- `write-enabled` sets `TRMM_ALLOW_WRITE=true` and exposes state-changing tools. It does not authorize individual actions; consequential operations still require approval.

A plan preview defaults to read-only and accepts `--permission read-only|write-enabled`. During interactive apply, the installer asks the user if `--permission` is omitted. Non-interactive apply must pass `--permission` explicitly. Skipping or declining the prompt never enables writes. The environment value is included in the backed-up client registration and can be verified after the AI client reconnects.

## Status and diagnostics

`status [--client ID|all] [--name NAME] [--json]` inspects the named registration in each detected client profile. It reports not-registered, managed, broken-command, broken-config, name-conflict, invalid-registration, invalid-config and unsafe-target states; displays the executable and arguments; reports the Tactical read-only/write-enabled override; and lists recovery backup paths indexed by successful installer transactions. Environment values are redacted, with only key names and the `TRMM_ALLOW_WRITE` boolean shown. Legacy transactions without an index remain recoverable using the backup path returned by their original `apply` result.

`doctor [--binary PATH] [--name NAME] [--json]` checks the helper and server executable, client CLI compatibility, known config-file readability/writability and JSON/JSONC/TOML syntax, symlink safety, registration conflicts and command reachability. For integrated registrations it also verifies the referenced server TOML exists and parses, and warns when POSIX permissions expose a potentially credential-bearing config to group/other users. It is read-only. JSON output includes stable diagnostic codes, severity and remediation. It exits non-zero when blocking errors are found; warnings do not change files.

## Apply and undo

Review a read-only plan first. Apply requires explicit `--yes`, an absolute binary path and a unique transaction-backup path:

~~~powershell
trmm-mcp-setup.exe plan --binary "C:\tools\trmm-mcp.exe" --client codex-cli --mode integrated --config "$env:APPDATA\trmm-mcp\config.toml" --permission read-only
trmm-mcp-setup.exe apply --client codex-cli --binary "C:\tools\trmm-mcp.exe" --backup "$env:LOCALAPPDATA\trmm-mcp\codex-transaction.json" --mode integrated --config "$env:APPDATA\trmm-mcp\config.toml" --permission read-only --yes
trmm-mcp-setup.exe apply --client vscode-copilot --binary "C:\tools\trmm-mcp.exe" --backup "$env:LOCALAPPDATA\trmm-mcp\vscode-transaction.json" --yes
trmm-mcp-setup.exe apply --client opencode --config-path "$env:APPDATA\opencode\opencode.jsonc" --binary "C:\tools\trmm-mcp.exe" --backup "$env:LOCALAPPDATA\trmm-mcp\opencode-jsonc-transaction.json" --yes
trmm-mcp-setup.exe undo --backup "$env:LOCALAPPDATA\trmm-mcp\codex-transaction.json"
~~~

Use `--client gemini-cli` or `--client opencode` for those clients, with a client-specific backup filename. The installer never passes arguments through a shell. On Windows it resolves the known Gemini and OpenCode npm `.cmd` shims to their direct runtime/package executables and refuses unrecognized `.cmd` or `.bat` shims.

Before invoking a CLI, the installer checks the target registration:
- An identical entry is reported as `already-managed` and is not rewritten.
- A different entry with the same name is a hard conflict; the CLI is not invoked. This includes a different `TRMM_ALLOW_WRITE` choice. The installer does not silently replace an existing registration to change permissions.
- Malformed or unreadable configuration is a hard stop.

This preflight is important: Codex CLI currently accepts a repeated server name and can replace the prior entry, so the installer does not rely on the CLI to protect existing registrations.

The transaction stores the exact pre-change configuration bytes and original file mode in a user-private backup (0600 on POSIX; on Windows it inherits the parent directory ACL, so use a private location such as `%LOCALAPPDATA%`). Undo restores the exact original bytes only if the current configuration still matches the post-apply SHA-256. It refuses to overwrite later user edits. If the CLI reports success without changing the expected config file, the operation is treated as a failure and the recovery backup is retained.

CLI adapters run the client's own supported CLI against an isolated temporary profile, validate the staged registration, and merge only that registration into the latest live document through the shared transaction engine. The currently tested exact CLI versions are Claude Code `2.1.332`, Codex CLI `0.146.1`, Gemini CLI `0.74.1` and OpenCode `2.6.4`. JSON file adapters use a same-directory temporary file and atomic replacement. Transactions for the same target are serialized with a persistent `.trmm-mcp.lock` sidecar (OS file locking). For existing file-adapter targets, Windows uses `ReplaceFileW` with a displaced-file backup and Linux uses `renameat2(RENAME_EXCHANGE)`; both verify the exact bytes displaced at replacement time and retain unexpected versions as conflict files. New-file creation uses no-replace semantics. Linux filesystems without the required rename flags fail closed. Claude Code, Codex CLI, Gemini CLI and OpenCode adapters use isolated temporary profiles, staged validation, latest-document merge and displaced-version commit. Non-Linux Unix retains an optimistic check/rename fallback. The locks coordinate installer instances, not arbitrary editors or client processes. Already-open writers and memory-mapped views remain outside the guarantee. Undo always refuses to overwrite a later SHA-256 mismatch. Windows replacement preserves the replaced file's DACL. Unix backup creation, replacement and removal sync the containing directory. No API keys, tokens or passwords are copied into MCP registrations. The Tactical API key remains in the protected core config file.

## Current detection targets

- Claude Code CLI
- Codex CLI
- OpenCode (staged native-CLI apply/undo for strict JSON; comment-preserving JSONC file apply/undo when `opencode.jsonc` is the selected config)
- Gemini CLI (staged native-CLI apply/undo)
- Google Antigravity (documented global JSON config; backed-up file apply/undo)
- VS Code with GitHub Copilot (stable user-profile `settings.json`, comment-preserving JSONC apply/undo)
- Claude Desktop
- Cursor
- Windsurf

Support is adapter- and version-specific. The currently tested CLI compatibility ranges are exact point ranges: Claude Code `2.1.332`, Codex CLI `0.146.1`, Gemini CLI `0.74.1` and OpenCode `2.6.4`. The ranges are intentionally narrow until another version passes the disposable-profile tests. Unknown or unverified versions remain detection-only. Antigravity's global `mcpServers` file adapter is enabled with the generic guarded JSON transaction; workspace-level `.agents/mcp_config.json` remains outside automatic scope.

To run the real-client tests against isolated temporary profiles on Windows:

~~~powershell
$env:TRMM_TEST_CLAUDE_PATH = (Get-Command claude).Source
$env:TRMM_TEST_CODEX_PATH = (Get-Command codex).Source
$env:TRMM_TEST_GEMINI_PATH = (Get-Command gemini.cmd).Source
$env:TRMM_TEST_OPENCODE_PATH = (Get-Command opencode.cmd).Source
go test ./internal/cliadapter -run TestRealCLIApplyUndoInDisposableProfiles -count=1 -v
~~~

The tests set `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GEMINI_CLI_HOME` and `OPENCODE_CONFIG_DIR` to temporary directories, apply a unique registration, inspect it through the adapter, and undo it. The CLI process never receives the live profile path. Tests do not touch the user's normal client profiles.
