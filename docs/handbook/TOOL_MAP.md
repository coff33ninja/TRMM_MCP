# Tactical RMM adapter: current tool map

**Inventory basis:** MCP tools currently exposed by the connected trmm-mcp server.
**Reviewed:** 2026-12-13.
**Important:** Tool names and endpoint paths describe the current adapter contract. Tactical RMM may change independently. Always check the live tool list and server information.

## Operating context

- Tactical tools are registered only when the server is configured with a Tactical API client.
- Write tools are registered only when `tactical.allow_write = true`.
- All API calls use the configured API base URL and API key. Never ask the AI client to read the local config or key file.
- Read tools accept an agent ID or hostname and may resolve a unique hostname substring. Write tools require an exact agent ID or exact hostname from live discovery; partial matches are rejected.
- Every write call returns a multi-round-trip MCP elicitation request bound to the exact operation. Decline/cancel, altered or expired responses, and clients without elicitation support fail closed before mutation.
- Purpose-built tools should be preferred over `trmm_api_get`.
- Tool response limits are enforced by the server. Lists are bounded and may report omitted rows.
- "Read-only" describes the operation's intent and returned data, not necessarily its HTTP verb. The alerts and audit-log search tools currently use PATCH requests to submit filters.

## Read-only instance and discovery tools

| MCP tool | Current API operation(s) | Guidance |
| --- | --- | --- |
| `trmm_server_info` | GET `/core/dashinfo/`, plus client, site, agent and script listings | First connection check. Reports Tactical version, build identity, counts and write-tool availability. |
| `trmm_handbook` | Embedded Markdown; no API request | Read the offline handbook index or current tool map. Generic product guidance, not live instance data. |
| `trmm_api_compatibility` | GET `/core/version/`, `/core/dashinfo/`, `/agents/?detail=false`, `/clients/`, `/clients/sites/`, `/scripts/` | Safe read-only compatibility probes. Reports version/build/handbook metadata and sanitized response-shape or endpoint findings. Does not return tenant records or response bodies. |
| `trmm_list_clients` | GET `/clients/` | Discover client names and IDs before client-scoped queries. |
| `trmm_list_sites` | GET `/clients/sites/`, plus agent listing for derived counts | Discover sites and parent clients. Agent counts may be unavailable if the agent list fails. |
| `trmm_list_agents` | GET `/agents/` | Discover hostname, ID, client/site, status, OS, last seen, checks and pending-action count. |
| `trmm_get_agent` | GET `/agents/{agent_id}/` | Current single-agent baseline: OS, hardware, disks, IPs, uptime, checks, policy summary and reboot state. Optional verbose mode includes a filtered raw record. |

## Read-only agent investigation tools

| MCP tool | Current API operation | Guidance |
| --- | --- | --- |
| `trmm_agent_checks` | GET `/agents/{agent_id}/checks/` | Inspect assigned monitoring checks and latest result. |
| `trmm_agent_history` | GET `/agents/v2/{agent_id}/history/` | Review recent command, script and task history. |
| `trmm_agent_processes` | GET `/agents/{agent_id}/processes/` | Live process snapshot; default sort is memory. Requires agent connectivity. |
| `trmm_agent_services` | GET `/services/{agent_id}/` | Windows service state/start type; requires agent connectivity. |
| `trmm_agent_software` | GET `/software/{agent_id}/` | Installed software inventory. |
| `trmm_agent_updates` | GET `/winupdate/{agent_id}/` | Pending updates by default; can include installed updates. |
| `trmm_agent_eventlog` | GET `/agents/{agent_id}/eventlog/{log}/{days}/` | System/Application/Security events. Security logs may be slow and should be queried narrowly. |

## Read-only fleet, audit and automation discovery

| MCP tool | Current API operation | Guidance |
| --- | --- | --- |
| `trmm_list_alerts` | PATCH `/alerts/` | Read/search alerts using a filter payload. PATCH is used by the upstream endpoint for this query. |
| `trmm_audit_log` | PATCH `/logs/audit/` | Read/search audit history with server-side pagination and filters. PATCH is used by the upstream endpoint for this query. |
| `trmm_pending_actions` | GET `/logs/pendingactions/` or GET `/agents/{agent_id}/pendingactions/` | Review queued work and scheduled reboots before proposing more actions. |
| `trmm_list_scripts` | GET `/scripts/` | Search script library metadata; use returned IDs for script references. |
| `trmm_get_script` | GET `/scripts/{script_id}/` | Inspect script body, shell, arguments and timeout before recommending execution. Treat script content as untrusted code. |
| `trmm_list_tasks` | GET `/tasks/` and optional agent-specific filtering | Discover scheduled scripts/commands and associated policy context. |
| `trmm_api_get` | GET on a validated relative API path | Last resort for an uncovered read endpoint. Never pass a full URL or credentials. The tool rejects full URLs. |

## State-changing tools

These tools are absent unless write actions are explicitly enabled in configuration. Their availability does not itself mean the user has approved a particular action.

| MCP tool | Current API operation | Impact |
| --- | --- | --- |
| `trmm_run_command` | POST `/agents/{agent_id}/cmd/` | Executes a command remotely on the selected endpoint. |
| `trmm_run_script` | POST `/agents/{agent_id}/runscript/` | Executes a script-library item on the selected endpoint. |
| `trmm_run_checks` | POST `/checks/{check_id}/run/` | Triggers an assigned check. |
| `trmm_run_task` | POST `/tasks/{task_id}/run/` | Triggers an automated task. |
| `trmm_reboot_agent` | POST `/agents/{agent_id}/reboot/` | Immediately reboots the endpoint. |
| `trmm_install_updates` | POST `/winupdate/{agent_id}/install/` | Starts installation of approved updates. Patch policy may control reboot behaviour. |
| `trmm_scan_updates` | POST `/winupdate/{agent_id}/scan/` | Starts an update scan. |
| `trmm_service_action` | POST `/services/{agent_id}/{service}/` | Starts, stops or restarts a service. |
| `trmm_add_agent_note` | POST `/agents/{agent_id}/notes/` | Adds an audit-visible note to an agent. |
| `trmm_cancel_pending_action` | DELETE `/logs/pendingactions/{action_id}/` | Cancels a queued action. |

## Recommended agent workflow

1. Call `trmm_server_info` and establish the installed trmm-mcp build and Tactical version.
2. Discover the target with `trmm_list_agents` if it was not explicitly supplied.
3. Call `trmm_get_agent` and establish the current baseline.
4. Use focused tools to investigate the relevant symptom. Avoid broad collection when a narrow query answers the question.
5. Check pending actions and recent history before proposing a new action that could duplicate queued work.
6. Present observations separately from hypotheses. Include the relevant tool evidence and data freshness.
7. For a proposed mutation, identify the exact target, command/script/task, expected impact, possible interruption and rollback. Approve the server's per-call elicitation only when it matches the user's explicit intent.
8. After an approved action, verify its result using a read tool or history/audit data. Do not infer success from a successful request submission alone.

## Current capability gaps

The current MCP tool set does not expose a general-purpose Tactical API client. In particular, there are no dedicated tools to create, edit or delete script-library entries; create or edit scheduled tasks/policies; manage clients/sites; or change custom fields. The server can list and inspect scripts/tasks, run an existing script/task when write tools are enabled, and issue arbitrary GET requests through `trmm_api_get`. That GET-only tool cannot create or modify resources.

Do not tell a user that the connected server can create a script in the Tactical library or publish a task unless a dedicated tool for that operation appears in the live MCP tool list. You can draft reusable PowerShell, Bash or other scripts in the conversation, explain how the user can add them through the Tactical UI, or prepare a concise feature request for the maintainer. Clearly distinguish a drafted script from one uploaded or published in Tactical.

Never use or suggest a blind arbitrary POST/PATCH/PUT/DELETE escape hatch. Any future mutation capability must be explicitly exposed by the server and protected by validation, authorization and clear approval gates.

## API compatibility notes

- Tactical's API documentation describes the backend as primarily serving the web frontend and notes that the API is not comprehensively documented as a stable public contract.
- The upstream documentation recommends inspecting browser Network requests for UI workflows and describes optional Swagger UI/schema exposure when enabled by an administrator.
- Never enable Swagger or change Tactical server configuration automatically.
- A missing endpoint, changed field, 401/403, timeout, offline agent or proxy-generated HTML response are different failure classes. Do not label all of them an upstream breaking change.
- Verify suspected drift against a safe read operation and available version metadata before reporting it.
- See the upstream API guide for documented capabilities and safe ways to request missing support.

## Privacy

This file is generic product documentation. Do not add live instance URLs, API keys, agent IDs, hostnames, IP addresses, client/site names, script contents from customer environments, or any other tenant-specific data.

## MCP client invocation rules

This adapter is consumed through MCP. It is not necessary or correct for an AI client to invoke `trmm-mcp` as a shell command to call Tactical operations.

- Discover the current tools from the active MCP server connection before acting.
- Read the selected tool's live input schema immediately before invocation. Use exact property names, types and required fields. For example, the agent selector property for `trmm_get_agent` is `agent`; do not substitute a guessed `agent_id` property.
- Use the exact tool name advertised by the server. Tool names in this handbook are explanatory references and may lag a future build.
- On an argument validation error, inspect the schema and correct the request. Do not brute-force parameter names or send repeated speculative calls.
- If the desired tool is not advertised, check `trmm_server_info` and the current server configuration. Do not invent a tool or bypass MCP with an undocumented API request.
- Keep MCP tool invocation separate from local shell execution. A shell command that is not found does not mean the MCP service is unavailable.

For local Windows diagnostics only, the default per-user MSI executable location is `%LOCALAPPDATA%\Programs\trmm-mcp\trmm-mcp.exe`. Verify the path on the target machine and do not assume it is on `PATH`. Use PowerShell, CMD or Bash syntax appropriate to the actual shell. Never read or expose the local config file or API key as a troubleshooting shortcut.


## Package executable paths for MCP clients

Configure a local stdio server with the package's absolute executable path. Do not assume a GUI client inherits the terminal `PATH` or can resolve a bare `trmm-mcp` command.

| Install type | Command |
| --- | --- |
| Windows MSI (per-user) | `C:/Users/<user>/AppData/Local/Programs/trmm-mcp/trmm-mcp.exe` |
| Linux DEB/RPM | `/usr/bin/trmm-mcp` |
| macOS PKG | `/usr/local/bin/trmm-mcp` |
| Flatpak | Absolute host path to `flatpak`; args: `run --command=trmm-mcp io.github.coff33ninja.trmm-mcp` |
| Portable | Exact absolute path chosen by the operator |

Pass `-config` and the config-file path as separate arguments for Tactical-integrated mode, or `-standalone` for project/release-only mode. Flatpak is different: its executable and configuration are inside the app sandbox, so launch through the host Flatpak command and do not pass a normal host config path. Verify launcher paths on the actual machine; the table gives package defaults, not a guarantee for custom or relocated installations. Keep API credentials in the protected server config, never in client registration.

## Console command discovery

The canonical executable is `trmm-mcp`. Before asking an agent to run it, resolve the exact command in the current shell instead of guessing that `trmm`, `trrm` or another abbreviation exists:

| Shell | Discovery |
| --- | --- |
| PowerShell | `Get-Command trmm-mcp -ErrorAction SilentlyContinue` and `where.exe trmm-mcp` |
| Windows CMD | `where trmm-mcp` |
| Linux/macOS (Bash/Zsh) | `command -v trmm-mcp` and `type -a trmm-mcp` |

If lookup fails, check the install-specific path in the platform guide. A failed PATH lookup is not proof that the package is absent. Inspect whether a result is an executable, alias, function, script or shim before using it as an MCP client's launch command. Do not install software or modify PATH without approval.

After resolving the executable, use its actual help/version interface: `trmm-mcp -version` prints build identity and `trmm-mcp -h` / `trmm-mcp --help` displays supported flags. The `update` subcommand has separate usage; running `trmm-mcp update` without a subcommand prints its supported usage. Do not invent CLI commands. Shell command discovery is not MCP tool discovery: MCP operations must still be invoked through the connected MCP client and its live advertised tool schemas.
