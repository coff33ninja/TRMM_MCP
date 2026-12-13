# trmm-mcp

An MCP server for [Tactical RMM](https://tacticalrmm.com). It gives MCP clients
(Claude Desktop, Codex, OpenCode, Cursor, …) a typed, read-friendly view of a
Tactical instance plus the actions an administrator actually needs: run a
command or script, reboot a machine, install approved patches, start or stop a
service.

One binary, one config file, stdio by default (Streamable HTTP on request).
Nothing is hard-coded to a particular instance: each user points it at their own
URL and API key.

## Requirements

- Go 1.27.5 or newer to build (`go version`), no cgo.
- A Tactical RMM instance you can reach over HTTPS.
- An API key: **Settings → Global Settings → API Keys**. The key inherits the
  permissions of the user it belongs to, and everything the server does is
  recorded in the audit log under that user.

## Quick start

```powershell
go build -o bin/trmm-mcp.exe ./cmd/trmm-mcp
./bin/trmm-mcp.exe -init            # writes trmm-mcp.toml
# edit trmm-mcp.toml: tactical.base_url and tactical.api_key
./bin/trmm-mcp.exe -check           # verifies config, auth and agent access
```

`-check` prints the server version, how many agents the key can see, and
whether write tools are enabled. If that works, point your MCP client at the
binary.

### Point at the API host, not the web UI

Use the `api.` subdomain, for example `https://api.example.com`. Pointing at
the web UI (`https://rmm.example.com` or `.../api`) makes Tactical return the
single-page app's HTML; trmm-mcp detects that and tells you instead of dumping
HTML into the conversation. A path prefix such as `https://example.com/api` is
accepted.

## Configuration

`trmm-mcp` looks for its config in this order:

1. `-config <path>` (must exist)
2. `$TRMM_MCP_CONFIG` / `$TRMM_CONFIG` (must exist)
3. `./trmm-mcp.toml`
4. `<user config dir>/trmm-mcp/config.toml`

Environment variables override file values, and command line flags override
both. Every setting has a working default except the URL and key.

| Setting | Env | Default | Meaning |
| --- | --- | --- | --- |
| `server.transport` | `TRMM_TRANSPORT` | `stdio` | `stdio` or `http` |
| `server.http_addr` | `TRMM_HTTP_ADDR` | `127.0.0.1:8099` | Listen address for HTTP |
| `server.http_auth_token` | `TRMM_HTTP_AUTH_TOKEN` | empty | Bearer token for MCP HTTP; required off-loopback |
| `server.stateless` | – | `false` | Sessionless HTTP transport |
| `server.json_response` | – | `false` | Plain JSON instead of SSE |
| `tactical.base_url` | `TRMM_BASE_URL` | – | API root, e.g. `https://api.example.com` |
| `tactical.api_key` | `TRMM_API_KEY` | – | API key |
| `tactical.api_key_file` | – | – | Read the key from a file (first non-empty line) |
| `tactical.timeout` | `TRMM_TIMEOUT` | `120s` | Per-request timeout (`90`, `90s`, `2m`) |
| `tactical.insecure_skip_verify` | `TRMM_INSECURE_SKIP_VERIFY` | `false` | Allow self-signed certs |
| `tactical.allow_write` | `TRMM_ALLOW_WRITE` | `false` | Register state-changing tools (explicit opt-in) |
| `tactical.default_limit` | – | `40` | Default rows for list tools (max 500) |
| `tactical.max_output_bytes` | – | `48000` | Response cap in characters |
| `logging.level` | `TRMM_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `logging.file` | – | – | Append logs to a file instead of stderr |

`api_key_file` is the convenient option for a key you keep in a separate,
git-ignored file. Relative paths resolve against the config file's directory.

## Client setup

All clients use the same command; only the wrapper differs. Replace the paths.

**Claude Desktop / Codex (`~/.codex/config.toml`)**:

```toml
[mcp_servers.trmm]
command = "C:/tools/trmm-mcp/trmm-mcp.exe"
args = ["-config", "C:/tools/trmm-mcp/trmm-mcp.toml"]
```

**OpenCode (`opencode.json`)**:

```json
{
  "mcp": {
    "trmm": {
      "type": "local",
      "command": ["C:/tools/trmm-mcp/trmm-mcp.exe"],
      "enabled": true
    }
  }
}
```

**Streamable HTTP** (for clients that cannot spawn a process):

```powershell
./bin/trmm-mcp.exe -transport http -addr 127.0.0.1:8099
```

The endpoint is `http://127.0.0.1:8099/mcp`, with a plain `GET /healthz` for
liveness checks. `/healthz` is intentionally public. MCP routes accept
`Authorization: Bearer <token>` when `server.http_auth_token` (or
`TRMM_HTTP_AUTH_TOKEN`) is configured. Non-loopback listeners require a token
of at least 32 characters. Prefer the environment variable for deployment
secrets; keep the token private and use HTTPS or a trusted TLS-terminating
reverse proxy when traffic leaves the local machine. A loopback listener is not automatically private if a local tunnel or reverse proxy forwards it: configure a token when using Cloudflare Tunnel, ngrok or a similar forwarder.

Use `-log-level debug` for request-level diagnostics. Logs always go to stderr
so they never corrupt the stdio protocol.

## Tools

### Read-only

| Tool | What it does |
| --- | --- |
| `trmm_server_info` | Version, client/site/agent/script counts, write status |
| `trmm_list_agents` | Agents with status, client, site, OS, last seen, failing checks, pending actions |
| `trmm_get_agent` | Hardware, disks, IPs, uptime, checks, policy summary for one agent |
| `trmm_agent_checks` | Checks and their latest result, failing first |
| `trmm_agent_history` | Recent command/script/task history |
| `trmm_agent_processes` | Live process list, top memory consumers first |
| `trmm_agent_services` | Windows services with state and start type |
| `trmm_agent_software` | Installed software inventory |
| `trmm_agent_updates` | Windows updates and patch state (pending by default) |
| `trmm_agent_eventlog` | System/Application/Security log with level and source counts |
| `trmm_list_clients` | Clients with sites and agent counts |
| `trmm_list_sites` | Sites with derived agent counts |
| `trmm_list_alerts` | Alerts with severity and resolution state |
| `trmm_audit_log` | Audit log with server-side pagination and filters |
| `trmm_pending_actions` | Scheduled reboots and queued work |
| `trmm_list_scripts` | Script library with ids for `trmm_run_script` |
| `trmm_get_script` | One script including its body |
| `trmm_list_tasks` | Automated tasks (scheduled scripts/commands) |
| `trmm_api_get` | Escape hatch: any GET path not covered above |

### Actions (present only when `allow_write = true`)

| Tool | Notes |
| --- | --- |
| `trmm_run_command` | cmd / PowerShell / custom shell, returns stdout, stderr, exit code |
| `trmm_run_script` | Script library, positional args, env vars, waits for output by default |
| `trmm_run_checks` | Run all assigned checks now |
| `trmm_run_task` | Run an automated task, optional agent for policy tasks |
| `trmm_reboot_agent` | Immediate reboot, no user warning |
| `trmm_install_updates` | Install approved updates (patch policy decides on reboot) |
| `trmm_scan_updates` | Start an update scan |
| `trmm_service_action` | Start, stop or restart a service |
| `trmm_add_agent_note` | Attach a note to an agent |
| `trmm_cancel_pending_action` | Cancel a queued action by id |

Tools accept either the 43-character `agent_id` or a hostname. If a hostname
matches more than one agent, the call fails and lists the candidates so the
model can retry with the id.

Write tools are marked destructive where appropriate (`trmm_run_command`, `trmm_reboot_agent`, etc.) and carry a warning in the server instructions: confirm the target with a human before running anything that changes a machine. The server is read-only by default. Explicitly set `tactical.allow_write = true` or `TRMM_ALLOW_WRITE=true` to register state-changing tools.

## Output behaviour

- Rendered as compact tables, not raw JSON, so a 500-title software inventory
  does not eat the context window. `trmm_get_agent verbose=true` and
  `trmm_api_get` give raw JSON when you need the full record.
- Every list tool takes `limit` (default 40, maximum 500) and reports how many
  rows were hidden.
- The whole response is capped by `tactical.max_output_bytes`.
- Live endpoints (`processes`, `services`, `eventlog`) contact the agent. If
  Tactical answers `Unable to contact the agent`, the error adds a hint: the
  machine may be offline, restarting, or its agent service stopped.

## Development

```powershell
go test ./...            # unit tests, no network, no credentials
go vet ./...
./scripts/build.ps1      # stamps version/commit/date into bin/trmm-mcp.exe
```

There is also an opt-in integration test that drives the real binary against
the instance in `trmm-mcp.toml`:

```powershell
$env:TRMM_LIVE = "1"
$env:TRMM_LIVE_BIN = (Resolve-Path .\bin\trmm-mcp.exe).Path
go test ./internal/server -run TestLive -v
```

It only reads: server info, fleet listings, and agent detail/processes/services/
software/updates/event log. Nothing is changed on the instance.

## Troubleshooting

**`the server answered with HTML instead of JSON`** — `base_url` points at the
web UI. Use the `api.` host.

**`401` / `403`** — the key is wrong, revoked, or belongs to a user without the
permission for that endpoint (for example reboot without the reboot role).

**`Unable to contact the agent`** — Tactical accepted the request but could not
reach the machine over NATS. Check that the agent service is running and the
host is online in Tactical.

**`no agent matches "…"`** — the error lists known hostnames; pass the
`agent_id` instead.

## Security notes

- HTTP MCP routes support bearer-token authentication; non-loopback binds require a token of at least 32 characters. `/healthz` remains public for liveness probes. Use HTTPS or a trusted TLS-terminating proxy for remote traffic. Configure a token even on loopback if Cloudflare Tunnel, ngrok or another local forwarder exposes the endpoint.
- The API key is a bearer credential with the full permissions of its user.
  Keep `trmm-mcp.toml` and any key file out of version control (the bundled
  `.gitignore` covers `.env*`, `config.toml`, `*.local.toml`, `API_KEY.txt`, `*.key` and `trmm-mcp.toml`).
- The API client does not follow HTTP redirects, preventing `X-API-KEY` from being forwarded to another origin. Full URLs are
  rejected by `trmm_api_get`.
- Every write goes through Tactical's own permission checks and audit log.
- TLS verification is on by default. `insecure_skip_verify` exists for
  self-signed lab installs and should stay off in production.

## Releases

Release versioning follows Semantic Versioning. See [`CHANGELOG.md`](CHANGELOG.md)
for user-visible changes, [`VERSION`](VERSION) for the current version baseline,
and [`docs/RELEASING.md`](docs/RELEASING.md) for the candidate/stable release
procedure. AI coding-agent instructions are maintained in [`AGENTS.md`](AGENTS.md).

Build a local executable on Windows with:

```powershell
.\scripts\build.ps1
.\bin\trmm-mcp.exe -version
```

Local builds embed the `VERSION` value, Git commit, UTC build time and dirty-tree
status. For a release build, require an exact matching tag and a clean tree with
`.\scripts\build.ps1 -RequireTag -RequireClean`. Official multi-platform release
archives are built from Git tags by GoReleaser and the GitHub Release workflow.
The first published candidate is [`v0.1.0-rc.2`](https://github.com/coff33ninja/TRMM_MCP/releases/tag/v0.1.0-rc.2), with Windows, Linux and macOS AMD64/ARM64 archives and SHA-256 checksums. Release candidates use prerelease tags such as `v0.2.0-rc.1`; stable releases use `v0.2.0`. The release automation extracts the exact matching section from `CHANGELOG.md` for the GitHub release notes.
