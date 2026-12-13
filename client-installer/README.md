# trmm-mcp-setup

A separate Go module for optional AI-client discovery and, in later phases,
safe MCP registration of the independent trmm-mcp executable.

## Preview status

The current preview implements **read-only detection and registration planning**:

~~~powershell
go test ./...
go run ./cmd/trmm-mcp-setup detect
go run ./cmd/trmm-mcp-setup detect --json
go run ./cmd/trmm-mcp-setup plan --binary "C:\tools\trmm-mcp.exe"
go run ./cmd/trmm-mcp-setup plan --binary "C:\tools\trmm-mcp.exe" --json
~~~

It does not launch detected AI applications, register servers, or modify any
files. Detection checks documented executable and configuration locations.
For Claude Desktop, Cursor and Windsurf, planning reads the existing JSON
configuration without changing it, rejects duplicate JSON keys, and reports
whether the proposed server name is absent, already identical, or conflicting.
CLI-managed clients are not yet queried for existing registrations.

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

Registration and removal are not implemented. Do not add config writes until
the design in [the client installer specification](../docs/CLIENT_INSTALLER_SPEC.md)
has been followed, including deterministic dry-run plans, backups, atomic
writes, ownership tracking, idempotence, and undo tests.

The Tactical API key must never be copied into an AI client's configuration.
The installer defaults to the core server's standalone mode; integrated
mode uses a protected core config file selected by the user.
