<p align="center">
  <img src="assets/icon-128.png" alt="trmm-mcp application icon" width="112" height="112">
</p>

<h1 align="center">trmm-mcp</h1>

<p align="center">
  <a href="https://github.com/coff33ninja/TRMM_MCP/actions/workflows/ci.yml"><img src="https://github.com/coff33ninja/TRMM_MCP/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI status"></a>
  <a href="https://github.com/coff33ninja/TRMM_MCP/actions/workflows/release.yml"><img src="https://github.com/coff33ninja/TRMM_MCP/actions/workflows/release.yml/badge.svg" alt="Release workflow status"></a>
  <a href="https://github.com/coff33ninja/TRMM_MCP/releases/latest"><img src="https://img.shields.io/github/v/release/coff33ninja/TRMM_MCP?label=stable%20release" alt="Latest stable release"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/github/go-mod/go-version/coff33ninja/TRMM_MCP" alt="Go version"></a>
  <a href="https://github.com/coff33ninja/TRMM_MCP/blob/main/LICENSE"><img src="https://img.shields.io/github/license/coff33ninja/TRMM_MCP" alt="MIT License"></a>
  <a href="https://codecov.io/gh/coff33ninja/TRMM_MCP"><img src="https://codecov.io/gh/coff33ninja/TRMM_MCP/branch/main/graph/badge.svg" alt="Coverage"></a>
  <a href="https://github.com/coff33ninja/TRMM_MCP/releases"><img src="https://img.shields.io/github/downloads/coff33ninja/TRMM_MCP/total" alt="GitHub downloads"></a>
  <a href="https://github.com/coff33ninja/TRMM_MCP/commits/main"><img src="https://img.shields.io/github/last-commit/coff33ninja/TRMM_MCP" alt="Last commit"></a>
</p>

**An independent side project. Not affiliated with, endorsed by, or an official product of Tactical RMM.**

This project exists because the MCP servers and integrations available to the maintainer did not meet the desired combination of a standalone Go binary, useful system/API access, and deliberate permission handling. The goal is to make tools understandable and safe for both humans and AI agents: one small executable, read-only by default, with consequential actions explicitly enabled and controlled.

The current implementation's first integration is the Tactical RMM API. That is an initial adapter and use case, not the project's ownership, identity, or long-term limit. The project is intended to grow through clearly separated integrations while keeping its core independent.

The core MCP server is one standalone Go binary, one config file, and stdio by default (Streamable HTTP on request). No Docker, Python or Node runtime is required to run it. Optional AI-client setup remains a separate helper binary; signed-update staging is embedded in the core executable.

The interface is built for AI-assisted administration: use natural-language requests to handle repetitive fleet checks and routine operations through live, purpose-built tools. The aim is to reduce admin busywork while keeping credentials, permission scope and consequential decisions with the operator.

See [Project vision and architecture](docs/PROJECT_VISION.md) for the motivation, security principles, native packaging direction, optional AI-client installer, controlled updates, machine-readable release history and roadmap. The [Tactical AI handbook and guided operations](docs/TACTICAL_AI_HANDBOOK_SPEC.md) defines embedded AI guidance, discoverable MCP prompts, API compatibility reporting and safe automation workflows. The separate [AI-client installer specification](docs/CLIENT_INSTALLER_SPEC.md) defines supported client adapters, dry-run plans, reversible registration and testing requirements. The [update agent specification](docs/UPDATE_AGENT_SPEC.md) defines signed releases, verified staging, explicit installation approval and rollback.

## Repository layout

| Path | Purpose |
| --- | --- |
| `cmd/trmm-mcp/` | Main MCP server entry point |
| `cmd/release-manifest/` | Release manifest generator |
| `internal/` | Go packages for configuration, Tactical API access, MCP tools, releases, updates and version metadata |
| `client-installer/` | Separate Go module for AI-client detection and backed-up registration changes |
| `docs/handbook/` | Human-edited Tactical guidance embedded in the server binary |
| `docs/` | User guides, architecture and security decisions, specifications, and release procedures |
| `scripts/` | Build, packaging, release verification and disposable lifecycle-test scripts |
| `.github/workflows/` | CI and release automation |
| `assets/` | Shared application icons and Linux AppStream metadata |

## Standalone project and release mode

The core can run without a Tactical RMM account or configuration file:

```powershell
.\bin\trmm-mcp.exe -standalone
```

Standalone mode exposes project identity and read-only release intelligence.
It does not register Tactical RMM tools, load the Tactical configuration, or
require an API key. For HTTP transport, set `TRMM_TRANSPORT=http` and
`TRMM_HTTP_ADDR=127.0.0.1:8099` before launching. Non-loopback HTTP listeners
require `TRMM_HTTP_AUTH_TOKEN` with at least 32 characters.

Release lookups use the project's public GitHub Releases API and do not require
a token. You may set `TRMM_RELEASE_GITHUB_TOKEN` with read-only Contents access
to raise GitHub API rate limits. The token is used only for release metadata
requests and is never returned to MCP clients. Without network access,
`project_info` still works, while release lookups return a clear error.

Standalone mode is useful for AI clients that only need project/release
intelligence. It is not yet a general-purpose local systems adapter.

## Signed update checks and staging

The embedded `trmm-mcp update` commands check the GitHub release channel,
verify the signed release manifest against the exact GitHub Actions OIDC
workflow identity, select the matching portable core binary, and can stage it
after explicit approval. The MCP server never replaces its own running
executable, and package-managed installs always use their native installer.
Linux DEB/RPM, macOS PKG and Flatpak packages install the core executable.
Windows MSI packages install both `trmm-mcp.exe` and the companion
`trmm-mcp-setup.exe` AI-client registration utility. Interactive MSI setup
presents the MIT License for acceptance and installs the current release notes,
project notice and user guides. Run `trmm-mcp-setup.exe menu` to browse the
installed documentation; registration apply requires separate acceptance of
the license and acknowledgement of the project notice. MSI-managed installations
must be upgraded through Windows Installer. The core MCP
`update_check` tool remains read-only and reports whether the embedded update CLI
is available beside the server. When found, it returns exact argument arrays
for planning and staging so an agent can present the proposed action for
explicit approval. The MCP tool itself never runs the staging command.

For higher GitHub API rate limits, optionally set `TRMM_RELEASE_GITHUB_TOKEN`
to a fine-grained, read-only Contents token. Then:

```powershell
go build -trimpath -o bin/trmm-mcp.exe ./cmd/trmm-mcp

# Read-only: latest stable signed update plan for this machine
.\bin\trmm-mcp.exe update check

# Explicitly select the development channel
.\bin\trmm-mcp.exe update plan --channel prerelease

# Download, verify and stage. This does not install or replace anything.
.\bin\trmm-mcp.exe update stage --channel prerelease --yes
```

The embedded updater checks the signature, manifest/tag/channel, platform,
and artifact size,
SHA-256 and the staged binary's embedded version/commit. It stores the binary,
manifest, Sigstore bundle and a staging record in the user cache. Stable is the
default channel; prereleases require an explicit channel choice. Activation is a separate, explicitly approved operation. Windows portable EXE
activation re-verifies the signature and retains rollback. MSI, DEB, RPM, PKG and
Flatpak installations must be updated through their native installer or manager.
See the
[update agent specification](docs/UPDATE_AGENT_SPEC.md).

## Native installers and current support

| Platform | Available release artifacts | Installation and updates |
| --- | --- | --- |
| Windows AMD64/ARM64 | Standalone .exe; per-user .msi on development prereleases, RCs and stable releases | MSI installs the MCP server, signed-update CLI and architecture-matched AI-client setup helper. Upgrade with a newer MSI; uninstall through Windows Settings. MSI is not yet Authenticode-signed. See [Windows installer notes](docs/WINDOWS.md). |
| Linux AMD64/ARM64 | Standalone binary, .deb, .rpm | One executable contains the MCP server and update CLI. Install and upgrade through apt or dnf. See [Linux package notes](docs/LINUX.md). |
| macOS AMD64/ARM64 | Standalone binaries; stable-only unsigned .pkg | One executable contains the MCP server and update CLI. See [macOS installer notes](docs/MACOS.md). |
| Flatpak | AMD64/ARM64 bundles | Published in development prereleases; CLI-only sandbox with network access. Update through Flatpak. See [Flatpak notes](docs/FLATPAK.md). |

Native packages include the shared application identity assets: Windows executables
carry an embedded multi-resolution icon, while Linux DEB/RPM and Flatpak
packages install hicolor icons and AppStream metadata. The macOS ICNS export is
reserved for a future application bundle because the current PKG installs a
command-line executable only.

Native packages do not install a background service, open ports, change firewall
rules, or register AI clients. The canonical server command is `trmm-mcp`: Linux DEB/RPM packages install it in `/usr/bin`, and the macOS PKG installs it in `/usr/local/bin`. The Windows MSI adds its per-user install directory to the current user's PATH, so `trmm-mcp` and `trmm-mcp-setup` work from a new terminal after installation. Flatpak is intentionally invoked through `flatpak run` because its executable is sandboxed and is not placed on the host PATH. Use a new terminal after install/uninstall so it receives the updated environment. Linux package removal uses `sudo apt remove trmm-mcp`
or `sudo dnf remove trmm-mcp`. See [Linux package notes](docs/LINUX.md) for install, upgrade and removal details. MSI-managed Windows installations must be upgraded
with Windows Installer, not the portable updater activation command.

## Current integration: Tactical RMM

The current adapter requires:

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
| `tactical.allow_insecure_http` | `TRMM_ALLOW_INSECURE_HTTP` | `false` | Allow plaintext API traffic (trusted networks only) |
| `tactical.allow_write` | `TRMM_ALLOW_WRITE` | `false` | Register state-changing tools (explicit opt-in) |
| `tactical.default_limit` | – | `40` | Default rows for list tools (max 500) |
| `tactical.max_output_bytes` | – | `48000` | Response cap in characters |
| `logging.level` | `TRMM_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `logging.file` | – | – | Append logs to a file instead of stderr |

`api_key_file` is the convenient option for a key you keep in a separate,
git-ignored file. Relative paths resolve against the config file's directory.

## Client setup
### Use the package's absolute path

Register the installed executable by its absolute path. Do not assume an AI desktop client inherits the terminal `PATH`:

| Package | MCP client command |
| --- | --- |
| Windows MSI | `C:/Users/<user>/AppData/Local/Programs/trmm-mcp/trmm-mcp.exe` (helper: `trmm-mcp-setup.exe` in the same directory) |
| Linux DEB/RPM | `/usr/bin/trmm-mcp` |
| macOS PKG | `/usr/local/bin/trmm-mcp` |
| Flatpak | Absolute host path to `flatpak`; launch with `run --command=trmm-mcp io.github.coff33ninja.trmm-mcp` |
| Portable binary | Exact absolute path where you placed the executable |

The Windows MSI adds the install directory to the current user's `PATH`; a new terminal is required to inherit the change. Flatpak is launched through the host Flatpak application because its MCP executable is inside the sandbox. See the platform installation guides for complete client-registration examples and configuration paths: [Windows](docs/WINDOWS.md), [Linux](docs/LINUX.md), [macOS](docs/MACOS.md), and [Flatpak](docs/FLATPAK.md).

All clients use the same command; only the wrapper differs. Replace the paths.

For project/release intelligence without the Tactical RMM adapter, use
`-standalone` and omit the config file. Client-specific examples follow.

The optional installer lives in `client-installer/` as a separate Go module.
It detects nine clients and supports explicit, backed-up apply/undo for all nine:
Claude Code, Codex CLI, Gemini CLI and strict-JSON OpenCode through isolated
staged native CLI profiles; OpenCode JSONC and VS Code stable user settings
through comment-preserving JSONC transactions; Claude Desktop, Cursor,
Windsurf and Google Antigravity through guarded JSON file adapters. `status`
reports actual registrations and recovery backups; `doctor` checks executable,
configuration and client compatibility problems. Plans are read-only;
registration requires `--yes`, and undo refuses to overwrite later configuration
edits. The helper remains independently buildable and testable, but the Windows
MSI bundles its architecture-matched executable beside the core server. It is
not published as a separate release asset. See the
[installer specification](docs/CLIENT_INSTALLER_SPEC.md).

**Claude Desktop** (`%APPDATA%/Claude/claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "trmm-mcp": {
      "command": "C:/tools/trmm-mcp/trmm-mcp.exe",
      "args": ["-standalone"]
    }
  }
}
```

**Codex CLI** (`~/.codex/config.toml`):

```toml
[mcp_servers.trmm-mcp]
command = "C:/tools/trmm-mcp/trmm-mcp.exe"
args = ["-standalone"]
```

**OpenCode** (`opencode.json`):

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "trmm-mcp": {
        "type": "local",
        "command": ["C:/tools/trmm-mcp/trmm-mcp.exe", "-standalone"]
      }
    }
  }
}
```

For Tactical-integrated mode, replace `-standalone` with
`-config C:/tools/trmm-mcp/trmm-mcp.toml`. Keep the API key in that protected
configuration file, not in the AI client's MCP configuration.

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

## Project and release tools

These tools are available in both standalone and Tactical-integrated modes:

| Tool | What it does |
| --- | --- |
| `project_info` | Independent project identity, build metadata and supported release channels |
| `release_latest` | Latest stable or prerelease, including a validated manifest when available |
| `release_history` | Bounded release history filtered by channel |
| `release_notes` | Exact notes for a selected version |
| `update_check` | SemVer comparison with upstream; never installs or downloads an update |

Release tools contact the fixed, public project repository. An optional
`TRMM_RELEASE_GITHUB_TOKEN` can raise GitHub API rate limits. The manifest is
generated during development and tagged release publication from GitHub
release metadata and the exact `checksums.txt` asset. The latest published
development release includes a manifest and its Sigstore bundle.

## Tactical RMM tools

### Read-only

| Tool | What it does |
| --- | --- |
| `trmm_server_info` | Version, client/site/agent/script counts, write status |
| `trmm_handbook` | Offline embedded Tactical RMM handbook and current tool/API map |
| `trmm_api_compatibility` | Safe read-only API/version/response-shape probes with sanitized drift reporting |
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
| `trmm_list_scripts` | Script library with ids for `trmm_run_script`; no dedicated script-test tool |
| `trmm_get_script` | One script including its body |
| `trmm_list_tasks` | Automated tasks (scheduled scripts/commands) |
| `trmm_api_get` | Escape hatch: any GET path not covered above |

### Guided AI operations

The Tactical adapter exposes the reusable MCP prompt `tactical_rmm_guide`. It accepts an optional task, target hostname/agent ID and depth (`brief`, `standard` or `thorough`). It includes the embedded handbook and guides the AI through live discovery, focused inspection, safe script planning, approval boundaries and sanitized API-drift reporting.

In any MCP client that supports server prompts, select tactical_rmm_guide and provide its task, target and depth arguments. For example, OpenCode may expose a server prompt as a slash command when the MCP server is named trmm-mcp:

```text
/trmm-mcp:tactical_rmm_guide "Retrieve live Tactical RMM data. Do not search the repository or use test fixtures." EXAMPLE-HOST thorough
```

This is a live-agent inspection recipe, not a saved snapshot. The prompt directs the AI to call trmm_get_agent for the supplied hostname and report only returned identity, hardware, storage, network, session and monitoring fields. Replace `EXAMPLE-HOST` with an authorized hostname or agent ID. Missing fields must be reported as unavailable, not guessed or converted to zero.

Other MCP clients may present the same server prompt through a prompt picker or another client-specific interface. The prompt itself is not tied to OpenCode.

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

For read tools, use an agent ID or hostname; a unique hostname substring may
also resolve. Every write requires the exact agent ID or exact hostname
returned by `trmm_list_agents`. Partial hostnames are rejected for writes.
Ambiguous exact hostnames fail and list candidate IDs.

Write tools are marked destructive where appropriate (`trmm_run_command`,
`trmm_reboot_agent`, etc.). The server is read-only by default. Explicitly set
`tactical.allow_write = true` or `TRMM_ALLOW_WRITE=true` to register
state-changing tools.

Each write call also requires an MCP elicitation round-trip bound to the exact
tool, arguments and operation. The connected client should present this
confirmation to the user; a decline, cancellation, expired or changed request,
or a client without elicitation support stops the call before the Tactical
mutation. Use a least-privilege Tactical API key as an additional boundary.

The Tactical API client requires HTTPS by default. Plain HTTP is rejected
unless `tactical.allow_insecure_http = true` or `TRMM_ALLOW_INSECURE_HTTP=true`
is explicitly set; use that exception only on a trusted network because the
API key is sent without TLS.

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
go test ./internal/server -run '^TestLiveInstance$' -v
```

This exact test reads server/API compatibility, the handbook prompt and
resource, fleet/script/task summaries and, when an agent responds, agent
details, checks, history, processes, services, software, updates and event
logs. It does not invoke mutation tools. Keep `TRMM_LIVE_WRITE` unset. The
separate `TestLiveCommand` requires `TRMM_LIVE_WRITE=1` and
`TRMM_LIVE_AGENT_ID` containing the full 43-character agent ID. It runs only
the `hostname` command against that explicitly selected agent; it never
selects the first reachable agent. Library-script execution is disabled unless
`TRMM_LIVE_SCRIPT` is set. Review the selected script's current body and obtain
approval before enabling it, as a script can change the host.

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
[`docs/RELEASING.md`](docs/RELEASING.md) for the release procedure, and
[`docs/PROJECT_VISION.md`](docs/PROJECT_VISION.md) for the product and packaging
roadmap. AI coding-agent instructions are maintained in [`AGENTS.md`](AGENTS.md).

The first automatic development prerelease containing Flatpak bundles is
[`v0.1.0-rc.2.dev.18.1`](https://github.com/coff33ninja/TRMM_MCP/releases/tag/v0.1.0-rc.2.dev.18.1).
It includes direct Windows/Linux/macOS binaries, Linux DEB/RPM packages,
AMD64/ARM64 Flatpak bundles, checksums and signed release metadata.

As of 2026-12-20, the latest published automatic prerelease is
[`v0.1.0-rc.2.dev.38.1`](https://github.com/coff33ninja/TRMM_MCP/releases/tag/v0.1.0-rc.2.dev.38.1),
from commit `9515adf04add9ce7abc786afdbdb2666b24aeb7b`. Main-branch CI run
`50679683190` completed successfully, including native platform validation,
release publication, manifest signing and published-checksum verification.
The Windows AMD64 MSI was downloaded and independently checksum-verified.
No stable release has been published.
The earlier
[`v0.1.0-rc.2`](https://github.com/coff33ninja/TRMM_MCP/releases/tag/v0.1.0-rc.2)
remains a historical candidate with its original ZIP/TAR archives. Every
successful push to `main` publishes a uniquely versioned development
prerelease after validation; pull requests do not publish releases.

Stable releases require approval through the protected `stable-release` GitHub
environment. Version tags are protected against updates/deletion, and all
release publication jobs share a non-cancelling concurrency group. Stable tags
are additionally blocked until the final audit marks
`docs/STABLE_RELEASE_READINESS.md` READY. Per-user Windows MSI packages are
published in development prereleases, RCs and stable releases. Authenticode
signing is deferred until after the first stable release; unsigned macOS PKG
installers remain stable-only and available for AMD64/ARM64.
Flatpak bundles are published in development prereleases and included in
the stable/RC release workflow. CI passed bundle creation, sandbox permission,
install, upgrade, configuration persistence and uninstall tests. They are not
on Flathub. No public Homebrew tap is published; that distribution channel
remains deferred. See the
project vision and release guide for the full packaging status.

Build a local executable on Windows with:

```powershell
.\scripts\build.ps1
.\bin\trmm-mcp.exe -version
```

Local builds embed the `VERSION` value, Git commit, UTC build time and dirty-tree
status. For a release build, require an exact matching tag and a clean tree with
`.\scripts\build.ps1 -RequireTag -RequireClean`. Official multi-platform releases are built from Git tags by GoReleaser and the GitHub Release workflow. The immutable historical `v0.1.0-rc.2` candidate retains its original Windows ZIP and Linux/macOS TAR.GZ assets; do not treat those as the current package layout. New development prereleases publish direct binaries, Windows MSI packages, Linux DEB/RPM packages, AMD64/ARM64 Flatpak bundles, checksums and signed manifests. Tagged RC releases include Flatpak and Windows MSI; stable releases include Windows MSI and macOS PKG installers. MSI and PKG are currently unsigned by their platform vendors. Release candidates use prerelease tags such as `v0.2.0-rc.1`; stable releases use `v0.2.0`. The release automation extracts the exact matching section from `CHANGELOG.md` for the GitHub release notes. See [`docs/RELEASING.md`](docs/RELEASING.md) for the complete package matrix and validation status.

## License

TRMM_MCP is licensed under the [MIT License](LICENSE). See the `LICENSE` file for the full license text.

## OpenAI-compatible function calling

The core executable exposes the same MCP tools as OpenAI-compatible functions
for Chat Completions and Responses API hosts.

Commands:
- trmm-mcp functions tools --format chat-completions
- trmm-mcp functions tools --format responses
- Pipe one JSON argument line to: trmm-mcp functions call --name trmm_get_agent

This is a local subprocess interface, not another network service. Read-only
tools are available by default. Write tools require tactical.allow_write in the
protected config and a separate interactive confirmation for every operation.
Python, JavaScript and other hosts can invoke the executable without embedding
Go. Go applications can use the embeddable bridge directly. See
[the function-calling guide](docs/OPENAI_FUNCTION_CALLING.md).