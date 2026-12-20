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

## 2026-12-20 implementation and CI reconciliation

This addendum supersedes the earlier pending-CI wording above where it
conflicts with the completed workflow evidence. It records the state after
commit `9515adf04add9ce7abc786afdbdb2666b24aeb7b` and successful GitHub Actions
run `50679683190`.

| Finding | Current disposition | Evidence / remaining boundary |
|---|---|---|
| 7. Installer transaction race | **PARTIAL** | Cooperating installer transactions are serialized. Windows uses displaced-version verification with `ReplaceFileW`; Linux uses `renameat2(RENAME_EXCHANGE)`; new-file creation uses no-replace semantics. The four supported CLI adapters stage against isolated profiles, validate only the requested registration, merge into the latest live document and use the shared commit/undo path. Native Linux CI passed. OpenCode JSONC remains preview-only, non-Linux Unix retains an optimistic check/rename fallback, and already-open writable handles or memory-mapped views remain outside the guarantee. |
| 8. Windows path case handling | **COMPLETE** | Case-insensitive backup-path handling and alternate-case Windows regression coverage passed. |
| 9. Unix directory fsync | **COMPLETE** | Directory sync is performed after backup creation, replacement and removal. The successful CI run completed the native Linux test suite. |
| 10. Windows custom DACL preservation | **COMPLETE** | Replacement and CLI undo preserve the existing target DACL and fail closed on errors; native Windows ACL tests passed. |
| 11. AI-client version gates and real-client coverage | **COMPLETE FOR TESTED VERSIONS** | Claude Code `2.1.332`, Codex CLI `0.146.1`, Gemini CLI `0.74.1` and OpenCode `2.6.4` passed isolated-profile apply/inspect/undo tests. Unknown versions remain detection-only. |
| 12. Stable-release reviewer approval | **OPEN** | Repository/environment/tag protection and reviewer-gated approval still require separate configuration and verification. |
| 13. Release publication serialization | **OPEN** | A successful run does not itself establish concurrency controls or stable latest-release ordering. |
| 14. Immutable GitHub Actions references | **OPEN** | Audit and pin all privileged third-party Action references to verified full commit SHAs. |

### Latest CI and release evidence

GitHub Actions run `50679683190` completed with conclusion **success** for
commit `9515adf04add9ce7abc786afdbdb2666b24aeb7b`. The workflow completed
native Linux, Windows and macOS validation, Linux race/vet/vulnerability
checks, packaging, development-release publication, manifest signing and
published-checksum verification. This is CI evidence for the committed
revision, not a stable-release approval.

The published development release is
`v0.1.0-rc.2.dev.38.1`. The Windows AMD64 MSI was downloaded to KUSANAGI
and its SHA-256
`508bafae747759ab40b24b60c2b5eeecd4523b3af53c92eaf91d6fb4d586ecec` matched
the GitHub asset digest and `checksums.txt`. The release manifest identifies
the expected tag and commit. No installation or AI-client configuration
change was performed as part of this validation.

The primary `trmm-mcp` release assets do not include the separate
`trmm-mcp-setup` client-registration executable. CI builds/tests that helper,
but it remains source-buildable from `client-installer/`; the main MSI does
not install it. The executable-first OpenAI-compatible function interface is
part of the primary `trmm-mcp` binary and does not introduce a separate HTTP
service or listener.

### Documentation reconciliation

The README, repository agent guidance, project vision, installer specification,
security audit and release process have been reconciled with the implemented
four staged CLI adapters, four JSON adapters, exact tested-version gates,
OpenCode JSONC limitation, executable-first function interface and current
release distribution boundary. The installer `status` and `doctor` commands,
VS Code automatic apply, OpenCode JSONC-safe editing, stable-release approval
controls, publication serialization and immutable Action pinning remain
outstanding or deferred as described above.

**Current audit disposition:** Findings 8, 9 and 10 are closed; Finding 11 is
closed for the four exact tested versions; Finding 7 remains partial; Findings
12-14 remain open. Stable release remains **NOT APPROVED**.

## 2026-12-20 installed MSI smoke-test validation

The Windows AMD64 development MSI for `v0.1.0-rc.2.dev.38.1` was installed
on KUSANAGI. Windows Installer registered the product as `trmm-mcp` with
MSI ProductVersion `0.1.0`; the installed executable reports its full
embedded build identity as
`0.1.0-rc.2.dev.38.1`, commit
`9515adf04add9ce7abc786afdbdb2666b24aeb7b`. The executable is located at
`%LOCALAPPDATA%\Programs\trmm-mcp\trmm-mcp.exe` and its installed-file
SHA-256 is
`3D5ECB3CFCE43B66F28279DAB630A4EA0B312EDEF3E631A017B47997D2F3D925`.
The MSI registry version is the Windows Installer three-part numeric product
version; the executable's embedded version is the authoritative full
prerelease identity.

Post-install, read-only smoke tests passed:

- Executable version output matches the release tag and source commit.
- Chat Completions and Responses API function-definition exports both parse
  as valid JSON and expose five standalone project/release functions.
- The executable-first `functions call` successfully invoked `project_info`,
  `release_latest` for the prerelease channel and `update_check`.
- The release lookup returned the published
  `v0.1.0-rc.2.dev.38.1` release and its manifest.
- The update check reported that the installed build is already current and
  correctly reported MSI-managed activation as unsupported. It directs
  package-managed installs to Windows Installer.
- An MCP stdio session completed `initialize`, `notifications/initialized`,
  `tools/list` and `tools/call(project_info)` using protocol
  `2025-03-26`. The server advertised the expected identity and five
  standalone read-only project/release tools.

These checks used standalone mode, which deliberately does not load Tactical
RMM credentials or expose Tactical integration tools. They therefore validate
the installed executable, MCP transport, project/release functions and updater
metadata, but are not a live Tactical API integration test. No AI-client
registration or configuration was changed during this validation.

## 2026-12-20 live Tactical RMM integration validation

Validation was performed on KUSANAGI using the installed MSI executable
(`0.1.0-rc.2.dev.38.1`, commit
`9515adf04add9ce7abc786afdbdb2666b24aeb7b`) and the existing repository
configuration at `E:\\SCRIPTS\\Utilities\\TRMM_MCP\\trmm-mcp.toml`.
The configuration and API key values were not displayed or copied into
validation output.

### Authentication and instance discovery

- The installed executable's `-check` completed successfully using the
  explicit repository config path.
- Tactical API authentication succeeded. The API reported version
  `0.0.204`; the live instance reported Tactical RMM `1.6.1`.
- `trmm_server_info` succeeded and identified 2 clients, 2 sites,
  3 agents (1 online) and 130 scripts.
- MCP `initialize`, `notifications/initialized`, `tools/list` and
  subsequent Tactical `tools/call` requests succeeded over stdio.
- The connected server advertised the expected Tactical tools and schemas.
  The server's live status reported write actions **enabled**.

### Live inventory and agent operations

- `trmm_list_agents` returned all 3 agents with status and identifying
  metadata. KUSANAGI was reported **ONLINE**.
- `trmm_get_agent` succeeded for KUSANAGI and returned its live OS,
  agent version, CPU, RAM, storage, network, uptime, logged-in user,
  monitoring and maintenance fields.
- `trmm_agent_checks` succeeded and correctly reported no checks configured.
- `trmm_agent_processes` succeeded and returned a live process snapshot
  (475 processes reported; 5 requested).
- `trmm_agent_services` succeeded and returned Windows service state
  (310 services reported; 133 running; 5 requested).
- `trmm_list_scripts` succeeded and returned a bounded page from the
  130-entry script library.

### API compatibility probes

The read-only `trmm_api_compatibility` probe reported status
**compatible** for the connected Tactical instance and current adapter.
All six safe GET probes passed:

- `/core/version/`
- `/core/dashinfo/`
- `/agents/`
- `/clients/`
- `/clients/sites/`
- `/scripts/`

The probe confirmed expected response shapes and required sampled fields.
It intentionally omitted response bodies and tenant records. This is a
bounded compatibility check, not proof that every Tactical endpoint or
every possible API operation is compatible.

### Safety boundary and result

No remote command, script, reboot, service mutation, update scan/install,
agent note, task trigger or other state-changing Tactical operation was
invoked. The live server currently has write tools enabled, but that is not
blanket approval for a particular action. Any future mutation still requires
explicit approval for its exact target and operation through MCP elicitation.
No server config, API key, AI-client registration, firewall or Tactical
configuration was changed during this test.

**Result:** Tactical authentication, live fleet discovery, KUSANAGI agent
inspection, live process/service inventory, script-library listing and the
six compatibility probes all passed. State-changing API operations remain
untested pending an explicitly selected operation and its per-call approval.

## 2026-12-20 reversible Tactical operation validation

Follow-up testing used the installed MCP server on KUSANAGI. The operator
explicitly requested low-impact, reversible service testing, update checks
and a remote ping. Every Tactical write operation was separately approved
through the MCP elicitation request bound to its exact arguments.

### Service search, state transition and restoration

- Searched KUSANAGI's Windows services for `ALG` using
  `trmm_agent_services`.
- The initial live result showed Application Layer Gateway Service
  (`ALG`) **stopped**, startup type **Manual**.
- `trmm_service_action(action=start)` succeeded.
- A second service inventory query confirmed the service was **running**.
- `trmm_service_action(action=stop)` succeeded.
- A final service inventory query confirmed the original state was restored:
  **stopped**, startup type **Manual**.

No startup-type change was made. The test restored the service's original
runtime state and left its startup configuration unchanged.

### Remote command execution / network ping

The `trmm_run_command` tool executed
`ping.exe -n 4 1.1.1.1` on KUSANAGI using PowerShell. All four packets
received replies; packet loss was 0%, with 5 ms minimum, maximum and average
round-trip time. This validates remote command dispatch, result collection
and outbound IPv4 connectivity from the agent.

### Windows update inspection

- `trmm_agent_updates` reported 1 pending update and 18 installed updates.
- The pending item was Microsoft Defender Antivirus Security Intelligence
  Update KB2267602. No update installation was requested or performed.
- `trmm_scan_updates` accepted a request to start a Windows update scan.
  A follow-up update inventory query approximately 15 seconds later still
  showed the same 1 pending / 18 installed state. The scan request was
  accepted, but completion and refreshed scan results were not independently
  confirmed in this test.

### Post-operation checks and safety

- `trmm_pending_actions` reported **0** pending actions for KUSANAGI.
- The ALG service's final state matched its initial state.
- No reboot, service startup-type modification, update installation,
  script execution or unrelated configuration change was performed.
- The MCP server's write permission remained enabled; each operation above
  was individually approved via MCP elicitation.

**Result:** Service discovery and reversible start/stop operations passed;
remote command execution and external ping passed; update inventory passed
and an update scan was accepted, with scan completion still unverified.

## 2026-12-20 Tactical script execution validation

A further validation pass tested the existing Tactical script-run path on
KUSANAGI. The script was selected from the live script library and its full
body was inspected before execution.

### Script selection and safety review

- Initial searches for `diagnostic`, `uptime`, `system info`,
  `disk space` and `hostname` returned no matches. An unfiltered
  `trmm_list_scripts(limit=130)` returned all 130 available scripts.
- Selected script **BIOS - Check Information** (ID **27**), PowerShell,
  Windows platform, 90-second default timeout.
- Inspected the complete script body with `trmm_get_script`. It performs
  read-only WMI access to `Win32_BIOS` and writes BIOS properties to
  standard output. It contains no file, registry, service, network or
  configuration mutations and accepts no arguments.
- The exact script, target agent ID, timeout, wait mode and execution context
  were presented in the MCP elicitation request and explicitly approved
  before execution.

### Execution result

- `trmm_run_script` executed script ID 27 on KUSANAGI and returned output.
- Reported BIOS status: **OK**.
- Primary BIOS: **True**.
- SMBIOS BIOS version: **4645**; major/minor: **3.3**.
- Manufacturer: **American Megatrends Inc.**
- Reported release date: **2026/01/05 02:00:00**.
- Script output ended with **Script Check passed**.
- Tactical returned plain text for this run, without a separate exit code
  or stderr field. The result is therefore confirmed from the returned
  script output, not from an independently reported process exit code.

### History, audit and queue verification

- `trmm_agent_history` recorded the run as a `script_run` entry under
  the Tactical API-key owner `webadmin`, with the BIOS script name and
  returned output excerpt.
- `trmm_audit_log` returned the corresponding event as
  `execute_script`. An initial query using the history label
  `script_run` returned zero rows; querying the actual audit action
  `execute_script` returned the expected single row. This documents a
  distinction between the agent-history event type and audit-log action
  vocabulary, not a missing execution record.
- `trmm_pending_actions` reported **0** pending actions after execution.

**Result:** Existing script discovery, full-body inspection, per-call
elicitation, remote script execution, output collection, agent history and
audit-log verification passed. The selected script was read-only. No
production configuration was changed and no cleanup was required.


## 2026-12-20 Windows MSI helper-bundling implementation

The Windows MSI packaging now includes the architecture-matched `trmm-mcp-setup.exe` AI-client registration helper alongside `trmm-mcp.exe`:

- `nfpm.msi.yaml` declares both executable payloads and their MSI file-version entries.
- `scripts/package-msi.sh` accepts a prebuilt `SETUP_BINARY_PATH` or builds the separate `client-installer/` Go module as a Windows executable for the requested AMD64/ARM64 target. The helper remains independently buildable and testable; it is not published as a separate release asset.
- Both development and tagged-release workflows already use the shared packaging script, so the new helper payload flows into both MSI architectures without a separate release-workflow artifact path.
- `scripts/test-msi-lifecycle.ps1` now builds the helper, inspects every MSI's File table for the helper, executes its `version` and read-only `detect --json` commands after install, checks it survives upgrades and repair, and verifies it is removed on uninstall.
- README, installer specification, release documentation and Unreleased changelog now describe the bundled Windows helper. MSI installation itself does not silently register or modify AI-client configuration.

Validation on KUSANAGI:

- Separate installer module tests: PASS (`go test -count=1 ./...`).
- Separate installer module build: PASS.
- Core module tests: PASS (`go test -count=1 ./...`).
- MSI packaging script Bash syntax: PASS using Git for Windows Bash.
- AMD64 package: PASS using the packaging script's automatic helper cross-build; MSI File table contains both executables.
- ARM64 server and helper cross-builds: PASS; ARM64 MSI package generated with the ARM64 helper; MSI File table contains both executables.
- PowerShell lifecycle test syntax: PASS.
- `git diff --check` on packaging and lifecycle files: PASS.

The full MSI install/upgrade/repair/uninstall lifecycle was not run on KUSANAGI because it would replace and then uninstall the maintainer's existing live MSI installation. That destructive lifecycle remains assigned to the disposable Windows GitHub Actions runner. No existing installation was modified. No commit or push was performed.


### Follow-up: MSI helper release identity and ARM64 confirmation

The helper now exposes a link-time `version` value. The packaging script stamps the full `PACKAGE_VERSION` into automatically built helpers, and the Windows lifecycle test builds a matching helper for each test release and asserts its reported version after install, every upgrade and repair.

Additional validation:

- Helper version stamping: PASS; the executable reports `trmm-mcp-setup 0.1.0-rc.2.dev.38.3` rather than a generic development label.
- AMD64 MSI administrative extraction: PASS; the helper extracted from the MSI runs and reports the exact release SemVer.
- ARM64 helper cross-build and MSI packaging-script automatic build: PASS; the extracted helper PE reports `GOOS=windows`, `GOARCH=arm64`, and contains the expected release version string.
- ARM64 MSI File table: includes `trmm-mcp-setup.exe`.

The ARM64 helper was not executed on the x64 KUSANAGI host; architecture and embedded version were checked from the extracted PE metadata and bytes. Native ARM64 execution remains a CI/community hardware validation item.


## 2026-12-21 release requirements implementation and final local reconciliation

This is the latest status addendum and supersedes earlier statements that the MSI omitted the setup helper, that status/doctor were unimplemented, that VS Code was preview-only, that OpenCode JSONC was detection-only, and that release controls were open.

### Stage 1: Windows MSI integration

- Both AMD64 and ARM64 MSI packages now contain trmm-mcp.exe and the architecture-matched trmm-mcp-setup.exe. The helper remains a separate Go module and is not a separate release asset.
- scripts/package-msi.sh builds the helper automatically for the requested Windows architecture when SETUP_BINARY_PATH is not supplied, and stamps the full PACKAGE_VERSION into the helper.
- The MSI lifecycle test builds a matching helper for every test release, inspects the MSI File table, runs the helper's version and read-only detection commands after install, checks it after upgrade and repair, and verifies removal on uninstall.
- Final local package verification: AMD64 and ARM64 MSI packages generated successfully; each File table contains the helper. AMD64 administrative extraction executed the helper and verified its exact release version. ARM64 administrative extraction verified PE GOARCH=arm64 and the embedded release version. No existing MSI installation was changed.
- Full install/upgrade/repair/uninstall lifecycle remains a disposable Windows CI test; it was deliberately not run on KUSANAGI because that would replace and uninstall the maintainer's active installation.

### Stage 2: installer management

Implemented trmm-mcp-setup status and doctor.

- status inspects actual Claude, Codex, Gemini, OpenCode, VS Code, Claude Desktop, Cursor, Windsurf and Antigravity registration locations; reports not-registered, managed, broken-command, name-conflict, invalid-config, unreadable, unsafe-target and invalid-registration states; exposes command/arguments and the explicit Tactical write override; and associates successful apply transactions with indexed recovery backup paths.
- Environment values are redacted. Only environment key names and the TRMM_ALLOW_WRITE boolean are displayed.
- Successful apply operations record a private recovery index under the user's configuration directory. Successful undo removes the index; the original transaction backup remains governed by the existing transaction format.
- doctor checks the helper/server executable, client CLI compatibility, known config syntax (JSON, JSONC and TOML), symlink safety, file readability/writability, registration conflicts and command reachability. It is read-only, emits stable diagnostic codes and remediation, and exits non-zero on blocking errors.
- Added status.schema.json and doctor.schema.json; updated the plan schema for the jsonc-file adapter. CI validates all installer schemas.

### Stage 3: automatic client registration

- VS Code stable user-profile Code/User/settings.json is now a supported JSONC file adapter under mcp.servers. Custom profiles and Insiders remain out of scope until explicitly selected.
- OpenCode opencode.jsonc now uses the same comment-preserving JSONC transaction when selected; strict opencode.json continues to use the staged native CLI.
- The JSONC parser accepts comments, trailing commas and UTF-8 BOM; rejects duplicate keys, malformed syntax and non-object target paths; and inserts only the requested registration while preserving existing comments and unrelated bytes.
- VS Code and OpenCode JSONC apply use a private transaction backup, atomic replacement and hash-guarded undo. Existing different entries are hard conflicts; identical entries are idempotent. Generic JSON file transactions also preserve a UTF-8 BOM and exact original bytes on undo.
- CLI integration tests used disposable config files for both VS Code and OpenCode. Both passed apply, comment preservation, repeat-apply idempotence and exact-byte undo. No actual AI-client profile on KUSANAGI was changed.

### Stage 4: release security controls

- Finding 12: COMPLETE WITH SINGLE-REVIEWER LIMITATION. GitHub Environment stable-release is configured with a required reviewer, administrator bypass disabled and no wait timer. The repository currently has one collaborator (the owner), who is the configured reviewer; self-review is permitted. Add a second trusted collaborator and change the reviewer list if independent second-person approval is required.
- Finding 13: COMPLETE. The development prerelease publisher and tagged-release publisher share trmm-mcp-release-publication concurrency with cancel-in-progress=false, preventing concurrent writes to GitHub Releases, assets, checksums and manifests.
- Finding 14: COMPLETE. Every third-party Action reference in .github/workflows/*.yml is pinned to a verified full commit SHA. The referenced tag-to-SHA mappings were checked against the upstream Git tag refs. actionlint passes all workflow files.
- Active repository ruleset Protect version tags from updates and deletion targets refs/tags/v*, blocks tag updates and deletion, has no bypass actors, and reports the current user cannot bypass it.
- scripts/check-release.sh now requires docs/STABLE_RELEASE_READINESS.md to contain the exact Status: READY marker for stable tags. RC and development prereleases are not blocked by this stable-only gate. An isolated Git fixture verified stable tags fail while NOT READY, pass when READY, and prereleases pass while stable readiness remains NOT READY.

### Local verification on KUSANAGI

- Installer module: go test -count=1 ./... PASS; go vet ./... PASS.
- Core module: go test -count=1 ./... PASS; go vet ./... PASS.
- Windows AMD64 and ARM64 cross-builds: core server and installer helper PASS.
- Installer JSON schemas: detection, plan, status and doctor all parse as valid JSON.
- actionlint on all workflow YAML files: PASS.
- bash -n for scripts/check-release.sh and scripts/package-msi.sh: PASS.
- PowerShell MSI lifecycle script parser: PASS.
- git diff --check: PASS.
- Live read-only CLI smoke: status --json schema version 1 with 10 detected registration targets; doctor --json healthy with only the informational all-checks-passed diagnostic.
- Disposable CLI integration: VS Code and OpenCode JSONC apply/comment-preservation/idempotence/exact undo PASS.
- AMD64 and ARM64 MSI payload/extraction/version checks PASS.

### Remaining release boundary

The stable-release readiness marker intentionally remains NOT READY. The final full GitHub CI run on the final reviewed commit, including the disposable Windows MSI lifecycle and all native platform/package jobs, has not yet run because the worktree is uncommitted and nothing has been pushed. The final audit must be reconciled against that exact commit and CI run before changing readiness to READY. Community Linux validation can supplement the automated coverage as agreed. Authenticode/Apple signing remains deferred until after the first stable release and is not a pre-stable blocker.

No files were staged, committed or pushed. Existing uncommitted work was preserved.


### Stage 2 follow-up: integrated server configuration diagnostics

The status inspection now validates the supported registration argument forms (`-standalone` or `-config` plus an absolute path), verifies that the referenced integrated server TOML is a regular non-symlink file and parses it without displaying values. It distinguishes broken server configuration from a missing command. Doctor checks POSIX server-config permissions for possible API-key exposure and verifies execute permission for registered Unix commands. Regression tests cover valid and malformed integrated server TOML and supported argument forms. Installer module tests and vet passed after this follow-up.

Final post-follow-up smoke on KUSANAGI: rebuilt the helper from the final installer source, ran status --json (schema_version 1; 10 detected registration targets; empty recovery list), and ran doctor --json against a freshly built core server. Doctor returned healthy=true, exit code 0 and only the informational all-checks-passed diagnostic. No client configuration was changed.

Custom-profile follow-up: apply now permits an explicit absolute --config-path for a known client even when its default profile or CLI is not detected. A disposable VS Code custom-profile test hid the code CLI and isolated APPDATA, then passed explicit-path apply, comment preservation and exact undo. No installed client profile was touched.


## 2026-12-21 Windows installer legal and documentation onboarding

The maintainer added the final user-facing installer onboarding requirements.

### Implemented

- The repository MIT \`LICENSE\` is now an MSI \`license\` content entry. nFPM generates the Windows Installer welcome screen with the full MIT License text and its \`Accept\` control. This is verified directly from the MSI \`Control\` table for both AMD64 and ARM64 packages.
- MSI installs \`LICENSE\`, \`README.md\`, \`CHANGELOG.md\`, \`config.example.toml\`, and the current project, Windows, installer, notice and security documentation under the application directory.
- MSI creates a Start Menu shortcut named \`trmm-mcp Setup and Documentation\` that launches \`trmm-mcp-setup.exe menu\`.
- The new helper menu provides direct navigation to the MIT License, project/installer notice, current release notes, project overview, Windows guide, client-installer guide and security audit.
- Client registration apply requires two separate acknowledgements: MIT License acceptance and project/installer notice acknowledgement. Interactive runs display both documents and require the exact confirmation words. Non-interactive runs must explicitly pass \`--accept-license\` and \`--acknowledge-notice\`, in addition to the existing \`--yes\` mutation confirmation. Declining either acknowledgement aborts before a client configuration is changed.
- Read-only \`detect\`, \`plan\`, \`status\` and \`doctor\` remain usable without accepting registration terms. Integrated mode continues to require a separate explicit read-only or write-enabled permission choice.
- Silent MSI deployment does not display interactive UI; the documentation explicitly requires administrators to review the same license and notice before silent deployment.

### Verification

- Installer module tests and \`go vet\`: PASS, including acceptance/decline and documentation-catalog tests.
- Core module tests and \`go vet\`: PASS.
- Windows AMD64 and ARM64 MSI packaging: PASS.
- MSI database inspection for both architectures: MIT License text in \`WelcomeDlg\`/\`License\`, \`WelcomeDlg\` \`Accept\` control, Start Menu shortcut targeting \`menu\`, and all required documentation payloads: PASS.
- Disposable VS Code JSONC integration: non-interactive apply without both acknowledgements was refused without changing the file; accepted apply preserved comments and exact-byte undo restored the original: PASS.
- PowerShell MSI lifecycle script parser: PASS after the new checks were added.
- Full MSI install/upgrade/repair/uninstall remains a disposable Windows CI test and has not been run on the maintainer's active KUSANAGI installation.

Stable readiness remains NOT READY until final CI runs on the final reviewed commit and the final audit is reconciled against that run.


## 2026-12-21 — Cross-platform command PATH installation follow-up

The existing native package destinations were reviewed before changing installer behavior:

- Linux DEB/RPM installs `trmm-mcp` at `/usr/bin/trmm-mcp`, which is a standard executable PATH directory on supported distributions.
- macOS PKG installs `trmm-mcp` at `/usr/local/bin/trmm-mcp`.
- Flatpak keeps the executable inside `/app/bin`; the host must invoke it through `flatpak run --command=trmm-mcp io.github.coff33ninja.trmm-mcp`. This is intentional sandbox behavior, not a missing host PATH entry.
- The Windows per-user MSI previously did not modify PATH, so bare `trmm-mcp` was not available from a normal terminal.

The Windows MSI now includes per-user PowerShell lifecycle hooks. On install, the postinstall action verifies the server executable at the canonical `%LOCALAPPDATA%\\Programs\\trmm-mcp` location, adds that directory once to the current user's PATH, preserves the original PATH value and registry value type, and broadcasts `WM_SETTINGCHANGE`. On uninstall, the preremove action removes only that exact directory and preserves unrelated entries. It does not modify the machine PATH. A new terminal or restarted desktop client is needed to inherit the change. Custom `INSTALLFOLDER` overrides are rejected by the hook rather than risking a stale or incorrect PATH entry. Upgrades retain the entry; the postinstall action is idempotent.

`nfpm.msi.yaml` wires the install/uninstall hooks into both MSI architectures. `scripts/test-msi-lifecycle.ps1` now verifies exactly one PATH entry after install, retention through each upgrade and repair, and exact restoration of the original PATH after uninstall. The PowerShell parser and nFPM custom-action size-limit checks passed. AMD64 and ARM64 MSI packages both built successfully. MSI database inspection confirmed that both packages embed the expected PATH hook scripts and schedule postinstall after `InstallFiles` and preremove before `RemoveFiles`, with the expected fresh-install/uninstall conditions. The full Windows install/upgrade/repair/uninstall lifecycle was deliberately not run on the active KUSANAGI installation; it must pass on the disposable Windows CI runner before this behavior is considered fully lifecycle-verified.
