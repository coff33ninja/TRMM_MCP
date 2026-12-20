# trmm-mcp-setup

A separate Go module for optional AI-client discovery and safe, reversible MCP registration of the independent `trmm-mcp` executable.

## Implemented status

The installer currently supports read-only detection/planning and explicit, backed-up apply/undo for five clients:

- **Claude Code**: official `claude mcp add --scope user` CLI; preflight reads only the user-scope MCP entry from `~/.claude.json` (or `$CLAUDE_CONFIG_DIR/.claude.json`).
- **Codex CLI**: official `codex mcp add` CLI; preflight parses the `mcp_servers` table in `~/.codex/config.toml` (or `$CODEX_HOME/config.toml`).
- **Claude Desktop, Cursor and Windsurf**: JSON file adapters.

OpenCode and VS Code are detected and shown in read-only plans, but apply/undo are not enabled for them yet.

## Build and inspect

~~~powershell
go test ./...
go build -trimpath -o trmm-mcp-setup.exe ./cmd/trmm-mcp-setup

trmm-mcp-setup.exe detect
trmm-mcp-setup.exe detect --json
trmm-mcp-setup.exe plan --binary "C:\tools\trmm-mcp.exe"
trmm-mcp-setup.exe plan --binary "C:\tools\trmm-mcp.exe" --client codex-cli --json
~~~

Detection does not open AI client UIs or change configuration. For Claude Code and Codex CLI it invokes only the executable's `--version` command, reports the detected version and compatibility status, and honours `CODEX_HOME` and `CLAUDE_CONFIG_DIR`. Apply repeats the version check immediately before invoking the client CLI. Versions outside the tested range remain detection/plan-only.

## Permission choice for integrated mode

Standalone mode does not connect to Tactical RMM and has no Tactical write permission. Integrated mode always registers an explicit `TRMM_ALLOW_WRITE` override so the user's choice takes precedence over `tactical.allow_write` in the protected server TOML:

- `read-only` sets `TRMM_ALLOW_WRITE=false` and is the safe default.
- `write-enabled` sets `TRMM_ALLOW_WRITE=true` and exposes state-changing tools. It does not authorize individual actions; consequential operations still require approval.

A plan preview defaults to read-only and accepts `--permission read-only|write-enabled`. During interactive apply, the installer asks the user if `--permission` is omitted. Non-interactive apply must pass `--permission` explicitly. Skipping or declining the prompt never enables writes. The environment value is included in the backed-up client registration and can be verified after the AI client reconnects.

## Apply and undo

Review a read-only plan first. Apply requires explicit `--yes`, an absolute binary path and a unique transaction-backup path:

~~~powershell
trmm-mcp-setup.exe plan --binary "C:\tools\trmm-mcp.exe" --client codex-cli --mode integrated --config "$env:APPDATA\trmm-mcp\config.toml" --permission read-only
trmm-mcp-setup.exe apply --client codex-cli --binary "C:\tools\trmm-mcp.exe" --backup "$env:LOCALAPPDATA\trmm-mcp\codex-transaction.json" --mode integrated --config "$env:APPDATA\trmm-mcp\config.toml" --permission read-only --yes
trmm-mcp-setup.exe undo --backup "$env:LOCALAPPDATA\trmm-mcp\codex-transaction.json"
~~~

For Claude Code, replace `codex-cli` with `claude-code` and use a Claude-specific backup filename. The installer invokes native CLI executables directly; on Windows it refuses `.cmd` and `.bat` shims rather than building shell command strings.

Before invoking a CLI, the installer checks the target registration:
- An identical entry is reported as `already-managed` and is not rewritten.
- A different entry with the same name is a hard conflict; the CLI is not invoked. This includes a different `TRMM_ALLOW_WRITE` choice. The installer does not silently replace an existing registration to change permissions.
- Malformed or unreadable configuration is a hard stop.

This preflight is important: Codex CLI currently accepts a repeated server name and can replace the prior entry, so the installer does not rely on the CLI to protect existing registrations.

The transaction stores the exact pre-change configuration bytes and original file mode in a user-private backup (0600 on POSIX; on Windows it inherits the parent directory ACL, so use a private location such as `%LOCALAPPDATA%`). Undo restores the exact original bytes only if the current configuration still matches the post-apply SHA-256. It refuses to overwrite later user edits. If the CLI reports success without changing the expected config file, the operation is treated as a failure and the recovery backup is retained.

CLI adapters modify their configuration through the client's own supported CLI; JSON file adapters use a same-directory temporary file and atomic replacement. Transactions for the same target are serialized with a persistent `.trmm-mcp.lock` sidecar (OS file locking). For existing file-adapter targets, Windows uses `ReplaceFileW` with a displaced-file backup and Linux uses `renameat2(RENAME_EXCHANGE)`; both verify the exact bytes displaced at replacement time and retain unexpected versions as conflict files. New-file creation uses no-replace semantics. Linux filesystems without the required rename flags fail closed. CLI adapters still write to live profiles and only perform semantic post-checks; non-Linux Unix retains an optimistic check/rename fallback. The locks coordinate installer instances, not arbitrary editors or client processes. Already-open writers and memory-mapped views remain outside the guarantee. Undo always refuses to overwrite a later SHA-256 mismatch. Windows replacement preserves the replaced file's DACL. Unix backup creation, replacement and removal sync the containing directory. No API keys, tokens or passwords are copied into MCP registrations. The Tactical API key remains in the protected core config file.

## Current detection targets

- Claude Code CLI
- Codex CLI
- OpenCode (detection/plan only)
- VS Code with GitHub Copilot (detection/plan only)
- Claude Desktop
- Cursor
- Windsurf

Support is adapter- and version-specific. The currently tested CLI compatibility ranges are exact point ranges: Claude Code `2.1.332` and Codex CLI `0.146.1`. The ranges are intentionally narrow until another version passes the disposable-profile tests. Unknown or unverified versions remain detection-only. OpenCode and VS Code remain preview-only until their conflict detection, safe apply/undo behaviour and disposable-profile integration tests are complete.

To run the real-client tests against isolated temporary profiles on Windows:

~~~powershell
$env:TRMM_TEST_CLAUDE_PATH = (Get-Command claude).Source
$env:TRMM_TEST_CODEX_PATH = (Get-Command codex).Source
go test ./internal/cliadapter -run TestRealCLIApplyUndoInDisposableProfiles -count=1 -v
~~~

The tests set `CLAUDE_CONFIG_DIR` and `CODEX_HOME` to temporary directories, apply a unique registration, inspect it through the adapter, and undo it. They do not touch the user's normal client profiles.
