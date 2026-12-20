# AI Client Installer Specification

Status: implemented for Claude Code, Codex CLI, Gemini CLI, OpenCode, Claude Desktop, Cursor, Windsurf and Google Antigravity. All four CLI adapters use isolated staged native-CLI execution and merge only the validated registration into the latest live document. OpenCode JSONC remains detection/plan-only pending comment-preserving edit support. Google Antigravity uses the guarded JSON file adapter for its documented global MCP config; workspace-level scope remains opt-in and not automatic. The helper is bundled with Windows MSI releases, but invoking it and applying client registrations remain explicit, opt-in user actions. The core MCP server never modifies client configuration.

## 1. Purpose

Provide a separate, small Go installer module that detects supported AI clients
and registers the independent `trmm-mcp` executable with them. The installer
must make setup repeatable for people and predictable for automation agents.

This is not a promise to support every AI application. Clients are supported
through explicit, versioned adapters based on documented configuration
interfaces. Unknown clients and unknown configuration formats are reported,
not guessed.

## 2. Component boundary

Proposed repository layout:

```text
/
  go.mod                 # core MCP server
  cmd/trmm-mcp/
  internal/
  client-installer/      # separate Go module
    go.mod
    cmd/trmm-mcp-setup/
    internal/clients/
    internal/configedit/
    internal/plan/
    docs/
```

The installer is a separate executable and module. Its architecture-matched
Windows executable is bundled alongside the core binary in both MSI variants,
while remaining independently buildable and testable. Linux DEB/RPM and macOS
packages do not currently bundle it. The core server never edits AI-client
configuration.

Working CLI name: `trmm-mcp-setup`. This is provisional until product naming
is settled.

## 3. Required operating model

1. **Discover first:** inspect known install locations, executable paths,
   documented config locations and client version information. Do not scan
   entire disks or launch applications merely to detect them.
2. **Dry-run by default:** the implemented `detect` and `plan` commands are read-only. A future doctor command must also be read-only.
   The installer prints the exact target file/command, intended entry, current
   state, conflicts and backup path before any write.
3. **Explicit apply:** configuration changes require an explicit `apply`
   command or an equivalent confirmation flag. A coding agent must show the
   plan and ask the human before applying it.
4. **User scope by default:** prefer per-user configuration. Project/workspace
   scope requires an explicit path and confirmation.

5. **Idempotent:** running apply twice must not create duplicate servers or
   rewrite unchanged files.
6. **Reversible:** back up the original file with restrictive permissions,
   write to a temporary sibling, validate the result, then atomically replace.
   Keep a transaction record so `undo` can restore the exact previous bytes.
7. **Preserve user data:** modify only the named MCP server entry. Preserve
   unrelated JSON entries and file permissions. JSON formatting may be
   normalized on apply; comments/JSONC are not supported by these adapters.
   Undo must restore the exact original bytes and encoding.

Installer transactions targeting the same configuration use a persistent
`.trmm-mcp.lock` sidecar with OS-level file locking (`flock` on Unix and
`LockFileEx` on Windows). For file-adapter replacement of an existing target,
Windows uses `ReplaceFileW` with a displaced-file backup and verifies the exact
bytes displaced at the atomic replacement point. Linux uses
`renameat2(RENAME_EXCHANGE)` and verifies the displaced inode. If the displaced
version differs from the original snapshot, it is retained as a conflict file
and the operation returns an error rather than silently discarding that
version. Creation of a previously absent target uses no-replace semantics.
The Linux operation requires filesystem support for `RENAME_EXCHANGE` and
`RENAME_NOREPLACE`; unsupported filesystems fail closed.

These primitives preserve the version present at the replacement point, but
they cannot stop a process that already holds a writable handle from continuing
to modify the displaced inode, or prevent writes through memory-mapped views.
Claude Code and Codex CLI invoke native client commands against isolated
temporary profiles, validate the staged registration, merge only that entry
into the latest live document and commit through displaced-version verification.
All four CLI-managed adapters have passed disposable-profile integration tests; non-Linux Unix retains an optimistic check/rename fallback.
Installer sidecar locks coordinate this installer, not arbitrary editors or
client processes. Undo remains SHA-256 guarded. Unix writes sync the containing
directory after backup creation, replacement and removal. Windows
`ReplaceFileW` preserves the replaced file's DACL and related attributes.
8. **No secrets:** never copy API keys, tokens or passwords into client
   configuration. Use environment-variable references only where a client
   explicitly supports them. The Tactical API key remains in the protected
   core config file, not in the agent's MCP registration.
9. **No silent elevation:** never request administrator/root privileges for a
   per-user registration. If permissions prevent a write, explain the issue.
10. **Report partial failure:** one client failing must not prevent successful
    work with other clients. Return per-client status and a safe recovery step.

Implemented for Claude Desktop, Cursor, Windsurf and Google Antigravity: read-only conflict inspection plus explicit `apply` and `undo` transactions. Apply refuses malformed/duplicate-key JSON and any existing server-name collision, preserves unrelated JSON values and original file permissions, writes a same-directory temporary file, and records the exact original bytes in a transaction backup (0600 on POSIX; Windows inherits the parent directory ACL, so the backup belongs in a user-private directory). Undo verifies the post-apply SHA-256 before restoring; if the user or client changed the file after apply, undo refuses to overwrite those changes. A missing original config is removed on undo. Claude Code, Codex CLI, Gemini CLI and OpenCode have backed-up apply/undo adapters using their official native CLIs and isolated profile overrides. The installer independently inspects Claude's user-scope JSON and Codex's `mcp_servers` TOML table before invoking the CLI; an existing different entry is a hard conflict. This independent check is required because the installed Codex CLI accepts a repeated name and can replace the prior entry. CLI transactions snapshot the latest live config immediately before commit, store a post-change hash and refuse undo after later edits. `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GEMINI_CLI_HOME` and `OPENCODE_CONFIG_DIR` are used only for temporary staging profiles during apply. OpenCode and Gemini CLI now use staged native-CLI apply/undo. OpenCode strict JSON continues to use its staged native CLI; `opencode.jsonc` uses a comment-preserving JSONC transaction when selected. VS Code stable user-profile `settings.json` is now an explicit JSONC file adapter under `mcp.servers`; custom profiles can be targeted explicitly with --config-path; Insiders profiles are not auto-detected. The JSONC editor preserves comments and unrelated bytes, supports trailing commas, rejects duplicate keys and malformed documents, and uses the shared transaction backup, atomic replacement and hash-guarded undo. Google Antigravity uses the guarded JSON file adapter for its documented global MCP config; workspace scope remains outside automatic apply. Ordinary JSON file-adapter apply normalizes JSON formatting; exact original bytes are restored on undo.

## 4. CLI contract

Implemented commands:

- `trmm-mcp-setup detect [--json]`: list detected clients, executable paths, configuration locations, detected CLI versions and compatibility status. Read-only; Claude Code and Codex CLI are queried only with `--version`, no client UI is opened, and no configuration is changed.
- `trmm-mcp-setup plan [--client ID|all] [--mode standalone|integrated] [--config PATH] [--permission read-only|write-enabled] [--json]`: print a deterministic read-only plan. Integrated plans default to read-only and include the explicit `TRMM_ALLOW_WRITE` value for each supported adapter. No API credentials or other secrets are emitted.
- `trmm-mcp-setup apply --client ID --binary PATH --mode MODE --config PATH --permission read-only|write-enabled --backup PATH --yes [--config-path PATH]`: apply a reviewed file-adapter or supported native-CLI plan. `--yes` is mandatory and the transaction backup path must be explicit. `--config-path` is an optional absolute override for an explicitly selected profile or isolated test target. Interactive integrated apply asks for the permission choice when omitted; non-interactive apply requires it explicitly and defaults to no elevation.
- `trmm-mcp-setup undo --backup PATH`: restore only when the target still matches the post-apply hash recorded in the transaction.
- `trmm-mcp-setup status [--client ID|all] [--name NAME] [--json]`: inspect actual registrations, executable reachability, permission overrides and indexed transaction recovery backups. Environment values are redacted.
- `trmm-mcp-setup doctor [--binary PATH] [--name NAME] [--json]`: diagnose helper/server executables, client CLI compatibility, configuration readability/writability and JSON/JSONC/TOML syntax, unsafe paths, conflicts and missing commands. It is read-only and returns machine-readable diagnostic codes and remediation.
- `trmm-mcp-setup version`: print the setup utility version.

All command JSON reports include a schema version and stable client IDs where applicable. Status and doctor do not modify client configuration. `doctor` exits non-zero when blocking errors are found.

JSON output, where supported, must include a schema version, stable client IDs, explicit status values, warnings and machine-readable remediation steps. Do not put secrets in plans, logs or JSON output.

## 5. Registration contract

For local stdio registration, the installer should write an absolute executable
path and explicit arguments. The default standalone registration is:

- command: absolute path to `trmm-mcp`
- args: `["-standalone"]`
- environment: omitted unless explicitly configured

The Tactical-integrated registration is a separate user choice. It uses
`-config <absolute-path>`; the API key stays in the protected config file.
The installer must not create or populate that file automatically unless a
separate, explicit configuration workflow is designed and approved.

Tactical write permission is a separate, explicit user choice during setup. This permission choice is now implemented in the CLI installer: integrated registrations set `TRMM_ALLOW_WRITE=false` for read-only or `true` for write-enabled access. The environment override takes precedence over the protected server TOML, so a read-only choice remains effective even when `tactical.allow_write = true` in that file. Standalone registrations do not receive this Tactical-specific variable. Existing same-name registrations with a different command, arguments or permission environment remain hard conflicts and are never silently replaced; change them through a separately backed-up removal/undo and a new apply.
After explaining read-only versus state-changing capabilities, ask whether the
user wants read-only access (default) or write-enabled access. Never infer
consent from choosing Tactical-integrated mode, from an existing server config,
or from the AI client's ability to register an MCP server. A read-only choice must explicitly set `TRMM_ALLOW_WRITE=false` in that
client registration so it overrides any `allow_write = true` value in the
server TOML; a write-enabled choice may set `TRMM_ALLOW_WRITE=true`. Never
rely on omission to enforce read-only when the server TOML may already enable
writes. The server's `tactical.allow_write` setting remains the
configuration authority/fallback, and the API key remains only in the
protected server config. Show the exact registration change and obtain the
installer's normal explicit apply confirmation before writing it. After apply,
require a client reconnect and live tool discovery; never report write access
as active until `trmm_server_info` confirms it. Declining or skipping the
question leaves the connection read-only.

The server name defaults to `trmm-mcp`. If that name already belongs to a
different command, do not overwrite it. Offer a conflict report and require
the user to choose a distinct name or explicitly replace the existing entry.

## 6. Client adapter interface

Each adapter must implement the same conceptual operations:

- `Detect()`: installed state, version, executable, known config locations.
- `Read()`: parse current registration and retain original bytes.
- `Plan()`: produce add/update/no-op/conflict without changing the host.
- `Validate()`: check schema, command, arguments and path semantics.
- `Apply()`: write only after approval, with backup and atomic replacement.
- `Undo()`: restore only changes owned by the installer.
- `Doctor()`: test file access and client-specific configuration validity.

Adapters must declare supported client versions and the source of their
configuration contract. The implemented `ClientAdapter` interface separates
client-specific command construction, inspection, staged validation and merge
from the shared transaction engine. Registry entries can be preview-only; only
adapters with a tested compatibility range and passing disposable-profile tests
are returned as executable apply adapters. The current CLI apply gate uses exact, inclusive point ranges established by disposable-profile tests: Claude Code `2.1.332`, Codex CLI `0.146.1`, Gemini CLI `0.74.1` and OpenCode `2.6.4`. All four use isolated native-CLI profiles. Unknown versions remain disabled until their own real-client profile tests establish a supported range. Detection reports the installed version; plans remain
detection-only and apply fails closed when the version is unknown or outside
its tested range. Expand a range only after the corresponding real-client test
passes against that version.

Use client CLIs where they provide a documented, stable, idempotent management
interface. Use file adapters only where no suitable CLI exists. Do not mix both
methods for one client without a documented reason.

## 7. Initial client support matrix

The initial client matrix is implemented. Support remains adapter- and version-specific, not a blanket claim that every version of a client works.

| Client | Initial strategy | Scope | Notes |
|---|---|---|---|
| Claude Code | Official CLI adapter | User | Prefer `claude mcp add/list/remove`; validate installed CLI syntax and version. |
| Codex CLI | Official CLI adapter, TOML fallback | User | `~/.codex/config.toml`; preserve unrelated TOML settings. |
| OpenCode | Staged official CLI for strict JSON; comment-preserving JSONC file adapter for `opencode.jsonc` | Global/user | Current config uses `mcp.servers`; `OPENCODE_CONFIG_DIR` isolates global config during CLI staging. JSONC edits preserve comments and unrelated content and use guarded transactions. |
| Gemini CLI | Staged official CLI adapter | User | `GEMINI_CLI_HOME` isolates `~/.gemini/settings.json`; native `gemini mcp add --scope user`. |
| VS Code + Copilot | Comment-preserving JSONC file adapter | Stable user profile | Edits `Code/User/settings.json` under `mcp.servers`; custom profiles, Insiders and portable Copilot CLI config are separate targets and are not changed automatically. |
| Claude Desktop | JSON file adapter | User | Windows `%APPDATA%/Claude/claude_desktop_config.json`; platform paths from official docs. |
| Cursor | JSON file adapter | Global/user | Global `~/.cursor/mcp.json`; workspace config is opt-in only. |
| Windsurf | JSON file adapter | User | `~/.codeium/windsurf/mcp_config.json`. |
| Google Antigravity | JSON file adapter | Global/user | `~/.gemini/config/mcp_config.json`; workspace `.agents/mcp_config.json` is not changed automatically. |

The implemented plan preview emits client-native argument forms for the
staged CLI adapters: Claude Code uses `claude mcp add --transport stdio --scope
user`, Codex CLI uses `codex mcp add`, OpenCode strict JSON uses
`opencode mcp add --global`, and Gemini CLI uses `gemini mcp add --scope user
--transport stdio`. VS Code and OpenCode JSONC show a JSONC file-adapter preview
for the stable user config target. The preview is not an apply operation and
does not modify configuration.

On Windows, some clients expose `.cmd` launch shims. The current CLI apply
runner requires a native executable and refuses `.cmd`/`.bat` shims rather than
assembling shell command strings. A dedicated, tested Windows command-line
encoder is required before adding shim-based adapters.

### Later adapters, detection-only until tested

The Gemini CLI adapter is implemented and enabled for its exact tested version
(`0.74.1`) through the staged native-CLI flow described above. It is no longer
a later/preview adapter. Future Gemini versions remain detection-only until
they pass the disposable-profile test suite.

- GitHub Copilot CLI: `~/.copilot/mcp-config.json` or
  `COPILOT_HOME/mcp-config.json`.
- Cline and Roo Code: extension-managed settings and version-specific paths.
- Continue: YAML files under `.continue/mcpServers/`.
- Goose: YAML extension configuration.
- Zed: `context_servers` in Zed settings.
- Visual Studio and other IDEs: add only after their supported configuration
  contract and test environment are documented.

ChatGPT's custom MCP integration is configured through its application/plugin
UI and expects a reachable remote MCP endpoint. It is not a local stdio
configuration target. The installer should provide a manual remote-connection
guide if a user has a suitable HTTPS endpoint; it must not claim it can
register a local executable in ChatGPT automatically.

## 8. Configuration editing and safety

- JSON: use a parser and preserve unrelated values.
- JSONC/JSON5: use a comment-preserving parser. Never silently strip comments.
- TOML: use a parser that preserves unknown keys and supports safe round-trip.
- YAML: preserve comments and unknown keys, or use a client CLI instead.
- If the parser cannot preserve the original document safely, refuse to write
  and emit the exact manual snippet instead.
- Reject duplicate JSON keys, malformed documents, symlink surprises and
  paths outside the selected scope.
- Resolve environment variables only for detection. Do not expand secrets into
  config files.
- Use restrictive permissions for backup/state files (user-only where the OS
  supports it). Do not follow symlinks when replacing configuration files.
- Never delete a config file. Uninstall removes only the exact managed server
  entry, leaving the user's file and all other entries intact.

## 9. Transaction and ownership record

Store installer state under the user's application-data directory, separate
from AI-client config. Each transaction records:

- schema version and transaction ID;
- client ID, detected version, scope and config path;
- server name and exact command/argument values written;
- pre-change and post-change file hashes;
- backup location and timestamp;
- installer version and outcome.

Do not store credential values. If the live config no longer matches the
post-change hash, do not blindly restore an old backup over newer user edits.
Instead perform a three-way comparison and require human resolution.

## 10. Testing requirements

- Unit tests for each adapter's detection, version gates, config parsing,
  duplicate detection, plan generation, idempotence and undo.
- Golden-file tests proving comments, formatting and unrelated keys survive.
- Property/fuzz tests for malformed JSON/JSONC/TOML/YAML and path inputs.
- Integration tests in disposable OS user profiles or VMs for install, update,
  conflict, partial failure and undo.
- Tests with spaces, Unicode, redirected profile folders and non-default
  config paths.
- Tests where the client is installed but not running, running, portable, or
  installed for another user.
- A compatibility test must use the actual client CLI/config schema for each
  supported version. A successful JSON parse alone is not proof the client
  accepts the registration.
- `go test ./internal/cliadapter -run TestRealCLIApplyUndoInDisposableProfiles`
  runs opt-in integration tests when `TRMM_TEST_CLAUDE_PATH` and
  `TRMM_TEST_CODEX_PATH` identify native CLI executables. The tests redirect
  `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GEMINI_CLI_HOME` and
  `OPENCODE_CONFIG_DIR` to disposable temporary profiles.
- No tests may edit the maintainer's real AI-client configuration.

## 11. Delivery phases

1. Specification and support matrix (this document).
2. Separate Go module, JSON output schema and fake-client fixtures.
3. Read-only detection for the initial client matrix, expanded as documented adapters are verified.
4. Deterministic dry-run plans and conflict reporting.
5. One adapter at a time: CLI-managed clients first, then file-managed clients.
6. Apply/undo transactions and disposable-profile integration tests.
7. Bundle the architecture-matched Windows helper executable in both MSI
   variants while retaining the separate Go module for development and tests.
   MSI installation itself does not silently modify AI-client configuration;
   registration remains an explicit helper operation.
8. Add new clients only through documented adapters and compatibility tests.

## 12. Official references

- [VS Code MCP configuration reference](https://code.visualstudio.com/docs/agents/reference/mcp-configuration)
- [VS Code: Add and use MCP servers](https://code.visualstudio.com/docs/agent-customization/mcp-servers)
- [OpenCode MCP servers](https://opencode.ai/docs/mcp-servers)
- [Gemini CLI MCP server setup](https://geminicli.com/docs/tools/mcp-server/)
- [Google Antigravity MCP configuration](https://antigravity.google/docs/mcp/)
- [OpenCode configuration locations](https://opencode.ai/docs/config)
- [OpenAI Codex / Docs MCP setup](https://developers.openai.com/learn/docs-mcp)
- [OpenAI: Add a custom MCP server to ChatGPT](https://developers.openai.com/api/docs/guides/custom-mcp-server)
