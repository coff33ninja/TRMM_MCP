# trmm-mcp-setup

A separate Go module for optional AI-client discovery and safe, reversible MCP registration of the independent trmm-mcp executable.

## Implemented status

The current implementation provides read-only detection/planning plus explicitly confirmed, reversible registration for three JSON-based clients:

~~~powershell
go test ./...
go run ./cmd/trmm-mcp-setup detect
go run ./cmd/trmm-mcp-setup detect --json
go run ./cmd/trmm-mcp-setup plan --binary "C:\tools\trmm-mcp.exe"
go run ./cmd/trmm-mcp-setup plan --binary "C:\tools\trmm-mcp.exe" --json
~~~

It does not launch detected AI applications. Detection checks documented executable and configuration locations. For Claude Desktop, Cursor and Windsurf, planning reads the existing JSON configuration without changing it, rejects duplicate JSON keys, and reports whether the proposed server name is absent, already identical, or conflicting. Their `apply` command requires `--yes` and an explicit transaction-backup path. It preserves unrelated JSON entries and file permissions, writes through a temporary sibling, and records the original bytes. `undo` restores the exact original bytes only if the current file still matches the hash produced by apply; it refuses to overwrite later user edits. CLI-managed clients are still detection/plan only.

## Current detection targets

- Claude Code CLI
- Codex CLI
- OpenCode
- VS Code with GitHub Copilot
- Claude Desktop
- Cursor
- Windsurf

Detection does not guarantee compatibility with every version. The installer
does not probe client versions by executing them in this phase. Unsupported
clients and configuration formats remain detection-only until a versioned
adapter and disposable-profile integration tests exist.

## Safety boundary

Apply/undo are currently limited to Claude Desktop, Cursor and Windsurf JSON configurations. Review the plan first, then explicitly confirm the write. Example commands:

~~~powershell
trmm-mcp-setup.exe plan --binary "C:\tools\trmm-mcp.exe" --client cursor
trmm-mcp-setup.exe apply --client cursor --binary "C:\tools\trmm-mcp.exe" --backup "$env:LOCALAPPDATA\trmm-mcp\cursor-transaction.json" --yes
trmm-mcp-setup.exe undo --backup "$env:LOCALAPPDATA\trmm-mcp\cursor-transaction.json"
~~~

The transaction backup contains the original configuration bytes. POSIX permissions are restricted to the current user; on Windows, the backup inherits the ACL of its parent directory, so use a user-private location such as `%LOCALAPPDATA%`. Keep it until the registration has been verified. Do not manually edit the backup.

The Tactical API key must never be copied into an AI client's configuration.
The installer defaults to the core server's standalone mode; integrated
mode uses a protected core config file selected by the user.
