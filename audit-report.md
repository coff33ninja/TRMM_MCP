# Stable-Release Readiness Audit

**Audit date:** 2026-12-15
**Audited revision:** `3b3d5d13bcca74d92e9e8bf461e56fff4b6231d9` (`main`)
**Scope:** Core MCP/Tactical API, client installer, release and update chain, documentation, local validation, read-only client/MCP exercises.

## Executive summary

**Recommendation: hold stable publication until the high-risk target-resolution issue and the release-approval gap are resolved or explicitly accepted with verified controls.** Keep Tactical write tools disabled unless needed, and require HTTPS for API credentials on untrusted networks.

The source audits identified **1 high (conditional), 12 medium, and 2 low findings; no critical finding was identified**. The highest-risk issue is that mutating Tactical tools can resolve a unique partial hostname and use it as the remote execution target when write access is enabled. The tagged release workflow publishes on a qualifying tag push, while the repository currently has no branch protection, tag protection, ruleset, or reviewer-gated environment visible through GitHub.

The repository is public. The latest published item is the development prerelease `v0.1.0-rc.2.dev.34.1`, not a stable release. The latest `main` CI run succeeded. Local tests, vet, module verification, and vulnerability scans also passed. These checks do not negate the findings below.

## Findings

### Core MCP and Tactical API

1. **High, conditional — Mutating actions accept a unique partial hostname as a target.**
   `resolveAgent` returns a target when the supplied text is a substring of exactly one hostname, and command/script tools use that result for Tactical POST requests. With write access enabled, an inexact reference can run code on a machine other than the caller intended. The live write test now supplies a full agent ID, but production resolution is unchanged.
   **Evidence:** [internal/server/resolve.go](internal/server/resolve.go#L50-L83), [internal/server/tools_actions.go](internal/server/tools_actions.go#L97-L195), [internal/server/server_test.go](internal/server/server_test.go#L792-L802).
   **Recommendation:** Require an exact hostname or agent ID for mutations; reject ambiguous or partial targets. Add tests proving near-matches cannot execute.

2. **Medium — Tactical API accepts plaintext HTTP while sending the API key in a header.**
   Configuration accepts both HTTP and HTTPS. If an operator uses HTTP over an untrusted network, the API key and traffic can be intercepted.
   **Evidence:** [internal/config/config.go](internal/config/config.go#L339-L343), [internal/trmm/client.go](internal/trmm/client.go#L151-L153).
   **Recommendation:** Require HTTPS by default; make plaintext an explicit, conspicuous opt-in for trusted test networks.

3. **Medium — Non-HTML 3xx responses can be reported as successful API results.**
   The client rejects HTML and statuses at or above 400, but can return a JSON 3xx or bodyless 304 as success. This can mislead callers about whether an operation completed.
   **Evidence:** [internal/trmm/client.go](internal/trmm/client.go#L176-L202), [internal/trmm/client_test.go](internal/trmm/client_test.go#L53-L80).
   **Recommendation:** Treat all non-2xx statuses as errors and test JSON 3xx and bodyless 304 responses.

4. **Medium — `trmm_server_info` can display failed inventory reads as zero.**
   Fetch failures generate warnings, but a successful later fetch can overwrite the error state and allow zero-value counts to be printed for unavailable datasets.
   **Evidence:** [internal/server/tools_info.go](internal/server/tools_info.go#L57-L89), [internal/server/server_test.go](internal/server/server_test.go#L702-L710).
   **Recommendation:** Track availability per dataset, render unavailable counts as `unknown`, and cover each failure path.

5. **Medium — HTTP shutdown errors are ignored.**
   Shutdown has a five-second deadline, but its error is discarded and the listener goroutine is not awaited. An in-flight request may be lost while shutdown appears successful.
   **Evidence:** [cmd/trmm-mcp/main.go](cmd/trmm-mcp/main.go#L276-L281).
   **Recommendation:** Surface shutdown failures and wait for server termination, or report and explicitly force-close remaining connections.

6. **Low — Concurrent large API reads can multiply memory use.**
   Responses can be buffered up to 64 MiB each; output truncation happens after the response is fetched, and no application-level in-flight request limit was identified. Multiple concurrent requests can therefore use substantially more memory than the per-response cap.
   **Evidence:** [internal/trmm/client.go](internal/trmm/client.go#L21-L22), [internal/trmm/client.go](internal/trmm/client.go#L167-L172), [internal/server/tools_info.go](internal/server/tools_info.go#L101-L131), [cmd/trmm-mcp/main.go](cmd/trmm-mcp/main.go#L245-L285).
   **Recommendation:** Consider an in-flight request limit and endpoint-specific response or pagination bounds.

### Client installer

These findings concern explicit apply/undo operations; the read-only detection and plan commands were not observed changing configuration.

7. **Medium — Apply has a check-to-replace race with concurrent client edits.**
   The file adapter verifies the target and then replaces it without a lock or a second check. A concurrent client or installer can update the file in that interval, losing the newer change. The CLI adapter has a similar snapshot-check-to-CLI interval. Existing tests cover edits detected before replacement, not this race.
   **Evidence:** [client-installer/internal/configedit/transaction.go](client-installer/internal/configedit/transaction.go#L153-L157), [client-installer/internal/cliadapter/adapter.go](client-installer/internal/cliadapter/adapter.go#L129-L158), [client-installer/internal/configedit/transaction_test.go](client-installer/internal/configedit/transaction_test.go#L159-L185).
   **Recommendation:** Serialize transactions where possible and test/document concurrent client writes.

8. **Medium — Windows file-adapter undo compares backup paths case-sensitively.**
   Equivalent paths with different casing can be rejected on a case-insensitive filesystem, preventing a valid rollback.
   **Evidence:** [client-installer/internal/configedit/transaction.go](client-installer/internal/configedit/transaction.go#L173), [client-installer/internal/cliadapter/adapter.go](client-installer/internal/cliadapter/adapter.go#L447-L453).
   **Recommendation:** Compare Windows paths case-insensitively or by file identity; test alternate casing.

9. **Medium — Unix file replacement does not sync containing directories.**
   File contents are synced, but directory entries for the backup and replacement are not. A power loss can therefore lose an acknowledged change or its recovery backup.
   **Evidence:** [client-installer/internal/configedit/transaction.go](client-installer/internal/configedit/transaction.go#L204-L245), [client-installer/internal/configedit/replace_unix.go](client-installer/internal/configedit/replace_unix.go#L7-L9).
   **Recommendation:** Sync affected directories after backup creation and rename; add crash-recovery coverage where feasible.

10. **Medium — Windows replacement does not preserve a target’s custom DACL.**
    Replacement files inherit security from the containing directory and only Go permission bits are reapplied. A target with a more restrictive custom ACL may become accessible to a broader set of users.
   **Evidence:** [client-installer/internal/configedit/transaction.go](client-installer/internal/configedit/transaction.go#L84-L89), [client-installer/internal/configedit/transaction.go](client-installer/internal/configedit/transaction.go#L134-L136), [client-installer/internal/configedit/replace_windows.go](client-installer/internal/configedit/replace_windows.go#L15-L32), [client-installer/internal/cliadapter/adapter.go](client-installer/internal/cliadapter/adapter.go#L422-L445).
   **Recommendation:** Preserve and restore security descriptors, or detect and refuse unsupported ACL cases; add Windows ACL tests.

11. **Medium — Supported CLI adapters lack version gates and real-client compatibility coverage.**
    Detection does not probe Claude Code or Codex versions, and CLI adapter tests use fake runners and synthetic configuration. An incompatible client version may reject or change the expected CLI behavior.
   **Evidence:** [client-installer/internal/clients/detect.go](client-installer/internal/clients/detect.go#L85-L96), [client-installer/internal/cliadapter/adapter_test.go](client-installer/internal/cliadapter/adapter_test.go#L14-L27), [docs/CLIENT_INSTALLER_SPEC.md](docs/CLIENT_INSTALLER_SPEC.md#L163-L166).
   **Recommendation:** Define supported version ranges and test apply/undo against actual clients in disposable profiles on supported platforms.

### Release and update chain

12. **Medium — Stable-release approval is documented but not enforced in the workflow or current repository controls.**
    The tagged workflow publishes on matching tag pushes and grants contents-write and OIDC permissions. GitHub API checks found no repository rulesets, main-branch protection, environments, or tag-protection rules. A qualifying tag push can therefore publish and sign without a reviewer gate visible in the repository configuration.
   **Evidence:** [.github/workflows/release.yml](.github/workflows/release.yml#L3-L8), [.github/workflows/release.yml](.github/workflows/release.yml#L140-L146), [docs/RELEASING.md](docs/RELEASING.md#L277-L297). GitHub API checks: rulesets `[]`; main branch protection and tag-protection endpoints returned 404; environments `[]`.
   **Recommendation:** Add a reviewer-gated release environment and protected stable/RC tag rules; consider requiring signed tags. Verify the controls in GitHub before the first stable tag.

13. **Medium — Release publication is not serialized.**
    The workflows have no concurrency guard while tagged publication replaces release assets and uploads with clobbering enabled. Overlapping runs or reruns can race while assets, checksums, manifests, and the “latest” marker are being updated. No incident was established.
   **Evidence:** [.github/workflows/release.yml](.github/workflows/release.yml#L193-L254), [.github/workflows/ci.yml](.github/workflows/ci.yml#L247-L301), [.goreleaser.yaml](.goreleaser.yaml#L98-L102).
   **Recommendation:** Serialize publishing with cancellation disabled and ensure only the highest SemVer stable release is marked latest.

14. **Medium — Privileged release Actions use mutable version tags.**
    Release and development publishing use action references such as `actions/checkout@v7`, `actions/setup-go@v7`, `goreleaser/goreleaser-action@v7`, and `sigstore/cosign-installer@v4.1.4`, rather than immutable commit SHAs. A moved or compromised tag could run with upload/signing permissions. No compromise was observed.
   **Evidence:** [.github/workflows/release.yml](.github/workflows/release.yml#L21-L26), [.github/workflows/release.yml](.github/workflows/release.yml#L171-L235), [.github/workflows/ci.yml](.github/workflows/ci.yml#L210-L282).
   **Recommendation:** Pin third-party Actions to verified full commit SHAs and manage updates through review.

15. **Low — Release-channel documentation contradicted the current MSI pipeline.** Status: corrected in the 2026-12-15 documentation follow-up; the historical audit text is retained with a dated clarification.
    The dated security audit says MSI remains stable-only, while the current development workflow builds/uploads MSI packages and the README and Windows guide describe development-prerelease availability.
   **Evidence:** [docs/SECURITY_AUDIT.md](docs/SECURITY_AUDIT.md#L221), [.github/workflows/ci.yml](.github/workflows/ci.yml#L247-L259), [README.md](README.md#L97), [docs/WINDOWS.md](docs/WINDOWS.md#L3-L14).
   **Recommendation:** Correct the dated audit addendum and keep release-channel statements consistent.

## Validation and live/read-only exercises

- Latest `main` CI run **49524592742** completed successfully for commit `3b3d5d13bcca74d92e9e8bf461e56fff4b6231d9`.
- Local root and `client-installer` modules: `go test ./...`, `go vet ./...`, and `go mod verify` passed.
- `govulncheck ./...` reported no vulnerabilities in either module.
- Git integrity check passed; no stashes were present. The worktree was clean before creating this report. Repository size was about 185 MB; the E: drive had about 19.1 GB free.
- Read-only client detection found seven installed clients. A standalone plan for all clients was generated against an isolated temporary profile; it produced seven entries and did not modify real client configurations.
- Two independent MCP stdio sessions completed initialization and `tools/list`; both called `project_info` successfully in `--standalone` mode. The server logged that Tactical configuration was not loaded. The prerelease `release_latest` tool returned `v0.1.0-rc.2.dev.34.1` and its manifest metadata. The default stable lookup correctly reported that no stable release exists. A locally built `dev` binary cannot provide a SemVer update comparison; this is not a validation of update behavior from a tagged release binary.
- In the audit-run sessions, no Tactical live operations, client apply/undo, local secret/config reads, workflow triggers, or release mutations were performed. Those MCP sessions used simulated client identities; no external AI model was invoked.
- The project records Windows MSI as unsigned and the stable-only macOS PKG as unsigned/not notarized; these are disclosed distribution caveats, not independently revalidated here.

## Limitations

The source review was conducted by three independent auditors over bounded core, installer, and release scopes. No exploit reproduction or live Tactical API test was performed. Client apply/undo was deliberately not run because it would change user configuration. GitHub protection checks reflect the repository controls visible during this audit; verify them again immediately before publishing a stable tag.

## Tactical API and documentation follow-up (2026-12-15)

### Evidence and limits

- Synthetic MCP discovery exposed 26 read-only tools (five project/release tools and 21 Tactical tools), 10 optional write tools, the `tactical_rmm_guide` prompt and three handbook resources. The probe used a synthetic `.invalid` endpoint and did not call a Tactical instance.
- The checked-in `docs/handbook/TOOL_MAP.md` and `docs/handbook/UPSTREAM_API.md` were compared with current registration code and the synthetic tool list. The handbook itself describes a curated subset, not complete upstream API parity.
- BrowserOS was unavailable, so current external Tactical documentation was not rechecked. This follow-up does not establish compatibility with any particular Tactical release or tenant.
- The latest published development release is `v0.1.0-rc.2.dev.34.1` from commit `3b3d5d13bcca74d92e9e8bf461e56fff4b6231d9`. GitHub reports that CI run `49524592742` succeeded, including prerelease publication; the release has 17 assets. No stable release has been published.

### Findings

1. **The script-list tool description names an unavailable tool.** `trmm_list_scripts` says its IDs are accepted by `trmm_run_script_test`, but the live registered tool list contains no such tool; `trmm_run_script` is the available script execution tool. There is no dedicated test/dry-run tool. An agent following the description can issue an invalid call or mistake execution for testing. The code description was not changed under the confirmed documentation-only scope.
2. **Per-call approval is not enforced by the MCP server.** `tactical.allow_write` controls whether the 10 write tools are registered. Once they are available, the server does not verify a separate human confirmation for each invocation. The prompt's approval instruction is guidance; client confirmation controls and Tactical API-key permissions are separate safeguards.
3. **Agent resolution accepts unique hostname substrings.** The resolver tries exact hostname matches, then accepts a unique substring match. For state-changing calls, use the full agent ID from live discovery or the exact hostname; do not rely on partial names.
4. **The adapter is narrower than the upstream API.** The checked-in guide records no dedicated script-test, task-creation, custom-field update or agent task-result tools. The read-only `trmm_api_get` fallback may cover some undocumented GET needs, but it does not provide generic write access. Compatibility probes cover only a small set of safe endpoints and do not prove full API compatibility.

### Documentation work and remaining validation

The README now describes the AI-assisted administration goal, tracked source layout, optional public-repository release token, current release status, exact-target guidance, the per-call approval boundary and neutral host placeholders. Release and agent guidance now reflect the public repository and current prerelease; the historical security audit was left intact and a dated correction was appended. The Tactical handbook specification now marks the implementation status accurately while leaving multi-client validation open.

Before stable release, fix the stale script-list tool description and consider requiring exact hostnames for mutations with regression coverage. Validate prompt discovery and ordinary workflows in at least two independent MCP clients, and test script-generation guidance without executing unapproved scripts. Recheck upstream compatibility against an authorized test instance. These code and live-client checks were not performed here.

## User-provided OpenCode live walkthrough (2026-12-15)

The operator reports that OpenCode invoked `tactical_rmm_guide`, discovered a
live target with `trmm_list_agents`, used the returned ID with verbose
`trmm_get_agent`, then queried software, services, updates and history. The
reported calls were read-only and made no changes. This is useful evidence that
the prompt-to-tool flow can work in one real MCP client; it was not independently
replayed or verified in this audit.

The walkthrough reported successful live data retrieval and correctly left
unitless timing fields uninterpreted. The target had no monitoring checks
configured, so this validates retrieval, not monitoring coverage. Supplemental
list results were capped in rendered output; full counts should not be confused
with the number of displayed rows.

The pasted output contained host, user, agent, network and mesh identifiers.
Those values are intentionally omitted from this report and should not be
copied into repository documentation or public issues. OpenCode is one client;
the independent second-client validation and untested workflows listed above
remain open.

## Live-test safety and source-identifier follow-up

Static inspection found that the README's former `-run TestLive` pattern could
select both `TestLiveInstance` and `TestLiveCommand`. The latter was gated by
`TRMM_LIVE_WRITE=1`, ran a command, then ran a configured library script on the
first reachable agent. The script body was not verified by the test and could
be changed in Tactical.

**Mitigations applied:** The README invokes only `^TestLiveInstance$`.
`TestLiveCommand` now also requires `TRMM_LIVE_AGENT_ID` to be a full
43-character alphanumeric ID, targets that ID directly, and runs only
`hostname` by default. A library script runs only when `TRMM_LIVE_SCRIPT` is
explicitly supplied. The live prompt and static fixtures now use neutral
synthetic host and agent identifiers.

**Validation:** `go test ./...`, `go vet ./...`, and the focused options test
passed with live-test environment variables unset. No live test was run.
Existing public Git history was not rewritten; any history rewrite requires
separate explicit approval.

**Residual risk:** These changes harden the test harness, not production
resolution. `resolveAgent` still accepts unique hostname substrings for
mutating calls, and per-call human approval is not enforced by the MCP server;
the stable-readiness findings above remain open.

## Remediation status update (2026-12-20)

This section evaluates the staged remediation against the findings above. The original findings are retained as historical evidence; their current status is recorded here rather than silently rewriting the original audit.

### Findings closed by the current implementation

| Finding | Status | Evidence / scope |
|---|---|---|
| 1. Partial hostname targeting for mutations | **COMPLETE** | Mutating operations use a separate exact-target resolver accepting an exact hostname or full agent ID. Regression coverage rejects partial hostname matches. Read-only lookup retains its more flexible resolver. |
| 2. Plaintext Tactical API transport | **COMPLETE** | HTTPS is required by default. Plain HTTP requires an explicit insecure-transport configuration opt-in. Configuration validation and tests cover the policy. |
| 3. Non-success HTTP status handling | **COMPLETE** | Tactical API client rejects all non-2xx responses, including redirect and bodyless not-modified cases; regression tests cover these responses. |
| 4. Failed inventory reads shown as zero | **COMPLETE** | Unavailable inventory counts are represented as unknown, with tests for the failure paths. |
| 5. HTTP shutdown errors ignored | **COMPLETE** | Shutdown errors are surfaced and server termination is awaited; HTTP lifecycle tests were added. |
| 6. Concurrent API reads unbounded | **COMPLETE** | Tactical API requests are limited to four concurrent in-flight requests, with concurrency tests. |
| 15. Release-channel documentation discrepancy | **COMPLETE** | The dated correction above records that Windows MSI packages are available in development prereleases as well as tagged releases. |

### Tactical API / MCP follow-up status

- **Per-call write approval: COMPLETE.** Mutating calls require MCP elicitation confirmation bound to the session, tool and canonical arguments. The confirmation expires after five minutes and is single-use. Unsupported clients fail closed. The implementation and design decision are recorded in `internal/server/write_confirmation.go` and `docs/adr/ADR-001-mcp-write-confirmation.md`.
- **Mutation target precision: COMPLETE.** Write operations reject partial hostname references; callers must supply the exact hostname or full agent ID.
- **Stale script-list description: COMPLETE.** `trmm_list_scripts` now correctly names `trmm_run_script` and explicitly states that no script-test or dry-run tool exists.
- **Live API compatibility: INCOMPLETE.** The staged changes do not include an authorized live Tactical instance compatibility run.
- **Independent MCP client validation: INCOMPLETE.** Existing historical evidence covers two synthetic stdio sessions and one operator-reported OpenCode walkthrough. This remediation batch does not add a fresh independent second-client validation.
- **Handbook parity: PARTIAL / intentionally curated.** The embedded handbook remains a curated guide, not a complete mirror of the upstream Tactical API.

### Findings still open

| Finding | Status | Remaining work |
|---|---|---|
| 7. Installer transaction race | **INCOMPLETE** | Serialize apply/undo transactions and cover the check-to-replace race. |
| 8. Windows path case handling | **INCOMPLETE** | Use case-insensitive or file-identity comparisons and add Windows regression coverage. |
| 9. Unix directory fsync | **INCOMPLETE** | Sync affected parent directories after backup creation and replacement. |
| 10. Windows custom DACL preservation | **INCOMPLETE** | Preserve security descriptors or fail safely when custom ACLs cannot be retained; add Windows tests. |
| 11. AI-client version gates and real-client coverage | **INCOMPLETE** | Define supported version ranges and validate adapters against real clients in disposable profiles. |
| 12. Stable-release reviewer approval | **INCOMPLETE** | Configure and verify reviewer-gated GitHub Environment and protected stable/RC tags. |
| 13. Release publication serialization | **INCOMPLETE** | Add workflow concurrency controls and verify stable latest-release ordering. |
| 14. Immutable GitHub Actions references | **INCOMPLETE** | Pin every third-party Action used by privileged CI/release jobs to verified full commit SHAs. |

### Validation performed for this remediation batch

- Root module `go test -count=1 ./...`: **PASS** on KUSANAGI.
- Root module `go vet ./...`: **PASS** on KUSANAGI.
- `go mod verify`: PASS (all modules verified).
- GitHub Actions, Linux race tests, Windows/macOS native lifecycle jobs, vulnerability scanning and publication have **not** run against this unpushed staged revision.
- No live Tactical API mutation or live write operation was performed.

**Overall audit status: PARTIALLY COMPLETE.** Findings 1-6 and 15, plus the three listed Tactical/MCP follow-ups, are closed by source changes and local tests. Findings 7-14 and the outstanding live/client validations remain open. This is not a stable-release approval.


## Remediation status update (2026-12-20, installer findings 7-11)

This addendum supersedes the earlier 2026-12-20 status that listed findings
7-11 as incomplete. It records the current code and validation evidence; it
does not imply that findings 12-14 or the overall stable-release audit are
complete.

| Finding | Status | Evidence and remaining boundary |
|---|---|---|
| 7. Installer transaction race | **PARTIAL; FILE-ADAPTER CAS HARDENED ON WINDOWS/Linux** | Installer instances serialize through OS locks. For existing file-adapter targets, Windows now uses `ReplaceFileW` with a displaced-file backup and verifies the exact displaced bytes; Linux uses `renameat2(RENAME_EXCHANGE)` and verifies the displaced inode. A mismatch is retained as a conflict file and returned as an error instead of silently discarded. New-file creation uses no-replace semantics. This closes the destructive check-to-rename gap for supported local filesystems, subject to documented open-handle/memory-mapped and filesystem limitations. Claude Code, Codex CLI, Gemini CLI and OpenCode now invoke native commands against isolated temporary profiles, validate the staged result, merge only the intended registration into the latest live document, and commit through displaced-version verification. All four passed real disposable-profile apply/inspect/undo tests at Claude Code `2.1.332`, Codex CLI `0.146.1`, Gemini CLI `0.74.1` and OpenCode `2.6.4`. OpenCode JSONC remains detection-only to avoid dropping comments; Antigravity uses the guarded global JSON file adapter; workspace scope remains outside automatic apply. Non-Linux Unix retains an optimistic check/rename fallback. Finding 7 remains partial pending native Linux CI coverage, JSONC-safe OpenCode support and stronger non-Linux Unix replacement guarantees. |
| 8. Windows path case handling | **COMPLETE** | File-adapter transaction backup paths now use case-insensitive Windows path comparison. A Windows regression test applies and undoes using differently cased backup paths. |
| 9. Unix directory fsync | **IMPLEMENTED; CI VALIDATION PENDING** | Unix adapters sync the containing directory after transaction-backup creation, atomic replacement and removal. File contents are synced before rename. The local KUSANAGI host is Windows, so native Unix runtime validation is delegated to the next Linux CI run. |
| 10. Windows custom DACL preservation | **COMPLETE** | Both file-adapter replacement and CLI-adapter undo copy the existing target DACL to the temporary file before replacement and fail closed on preservation errors. Native Windows tests applied a custom account ACE with `icacls` and verified it remained after replacement. |
| 11. CLI version gates and real-client coverage | **COMPLETE FOR THE TESTED VERSIONS** | Detection reports Claude Code, Codex CLI, Gemini CLI and OpenCode versions using only `--version`; apply repeats the check and refuses unknown/unverified versions. Exact tested ranges are Claude Code `2.1.332`, Codex CLI `0.146.1`, Gemini CLI `0.74.1` and OpenCode `2.6.4`. Opt-in tests used each real executable with isolated `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GEMINI_CLI_HOME` and `OPENCODE_CONFIG_DIR` temporary profiles, then applied, inspected and undid the registration successfully. Future versions remain detection-only until separately tested. |

Installer-module validation on KUSANAGI (Windows amd64): `go test -count=1 ./...`
**PASS**, including the opt-in real Claude Code and Codex CLI disposable-profile
tests and native Windows path/DACL tests. Linux amd64 test binaries for the configedit, cliadapter and filelock packages
cross-compiled successfully. Native Unix directory-fsync execution and the
root-module CI pipeline have not yet validated this uncommitted batch.

Finding 7 remains partial: file-adapter replacement and all four tested CLI adapters use displaced-version verification on Windows/Linux. OpenCode JSONC remains preview-only, and non-Linux Unix uses a check/rename fallback.
Findings 8, 10 and the currently tested scope of 11 are complete; finding 9 is
implemented pending Linux CI execution. Findings 12-14 remain incomplete.
Overall stable-release readiness remains **NOT APPROVED**.


## Staged CLI adapter implementation update (2026-12-20)

The CLI portion of Finding 7 has advanced. Claude Code and Codex CLI no longer
receive the live profile path when the installer invokes their native MCP
registration commands. The shared staged transaction engine now:

1. Creates a temporary profile and seeds it with the exact current config.
2. Runs the native CLI with `CLAUDE_CONFIG_DIR` or `CODEX_HOME` redirected to
   that isolated profile.
3. Validates that the staged CLI changed only the named MCP registration.
4. Extracts that registration and merges it into the latest live document,
   preserving unrelated edits made while staging.
5. Records the latest pre-commit document in the undo transaction and commits
   with the platform-specific displaced-version verification primitive.
6. Refuses automatic undo after subsequent edits, using the recorded SHA-256.

The adapter registry describes staged profile boundaries for Claude Code,
Codex CLI, OpenCode and Gemini CLI. All four are enabled at the exact versions
that passed isolated profile apply/inspect/undo tests on KUSANAGI: Claude Code
`2.1.332`, Codex CLI `0.146.1`, OpenCode `2.6.4` and Gemini CLI `0.74.1`.
OpenCode JSONC remains preview-only until comment-preserving edits are
implemented. Google Antigravity uses its documented global `mcpServers` config
with the guarded JSON file adapter; workspace scope remains outside automatic
apply.

Additional regression tests verify that an invalid staged profile never
changes the live profile and that unrelated live edits made during staging are
preserved by merge and by subsequent undo. This advances Finding 7 but does
not close it: other client adapters, native Linux CI, and non-Linux Unix
replacement guarantees remain outstanding.


### 2026-12-20: Executable OpenAI-compatible function interface

The embeddable Go bridge is now also exposed through the primary executable.
The functions subcommand exports the registered MCP tool schemas as either
Chat Completions or Responses API function definitions and dispatches returned
calls through the same in-process MCP server handlers. Other languages can
invoke the executable as a subprocess without embedding Go. No HTTP listener,
daemon, additional port or duplicated Tactical operation layer is introduced.

The executable keeps stdout machine-readable and sends logs, errors and
approval prompts to stderr. Read-only tools are available by default. Write
tools are available only when the protected configuration enables
tactical.allow_write; every write still requires the MCP server's exact
per-call confirmation, shown to the local operator. The operator must type
approve; all other responses and unavailable/non-interactive approval fail
closed. Model-generated function calls are not treated as user approval.

Validation on KUSANAGI: root go test -count=1 ./... and go vet ./...
PASS; independent client-installer module tests and vet PASS; Windows
AMD64 executable build and smoke tests for both tool-definition formats and a
real standalone project_info dispatch PASS; Linux AMD64, Linux ARM64 and
Windows ARM64 executable cross-builds PASS; git diff --check PASS.
These are local worktree validations, not GitHub CI results. No files were
staged, committed or pushed.
