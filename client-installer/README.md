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

Detection never launches AI applications. It checks documented executable/configuration locations and honours `CODEX_HOME` and `CLAUDE_CONFIG_DIR`. It does not yet probe client versions automatically.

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

CLI adapters modify their configuration through the client's own supported CLI; JSON file adapters use a same-directory temporary file and atomic replacement. No API keys, tokens or passwords are copied into MCP registrations. The Tactical API key remains in the protected core config file.

## Current detection targets

- Claude Code CLI
- Codex CLI
- OpenCode (detection/plan only)
- VS Code with GitHub Copilot (detection/plan only)
- Claude Desktop
- Cursor
- Windsurf

Support is adapter- and version-specific. OpenCode and VS Code remain preview-only until their conflict detection, safe apply/undo behaviour and disposable-profile integration tests are complete. Unknown clients and formats remain detection-only.
