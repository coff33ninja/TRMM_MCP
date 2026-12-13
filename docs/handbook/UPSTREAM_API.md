# Tactical RMM upstream API guide

**Handbook revision:** 3
**Source reviewed:** 2026-12-13
**Primary source:** https://docs.tacticalrmm.com/functions/api/
**Important:** This is a curated interpretation of official documentation. It is not a complete OpenAPI specification and does not guarantee endpoint compatibility across Tactical versions.

## How the upstream API is designed

Tactical RMM documents its backend as a Django REST Framework API primarily designed to serve the Tactical Vue frontend. The documentation explains that UI operations can be performed through the API, but that the endpoint and payload details are not comprehensively documented as a stable public contract.

For a feature not covered by the official docs, the upstream-recommended discovery method is to open the Tactical web UI in a browser, inspect Developer Tools → Network, perform the intended operation manually, and review the request path and payload. Treat this as evidence for maintainer investigation, not permission for the AI to replay arbitrary mutations.

Important URL rules:

- Use the API host, normally `https://api.<domain>`, not the web UI host.
- Preserve trailing slashes. The upstream documentation explicitly warns that they matter.
- The current trmm-mcp client uses `X-API-KEY` and expects JSON responses.
- Redirects are not followed with the API key, to prevent credential forwarding to another host.

## Authentication and permission model

The upstream documentation states that an API key is created for a selected Tactical user and inherits that user's role permissions. API-key requests bypass the web UI's 2FA step and are audited under the key owner's user identity.

Consequences for the AI:

- Never ask the user to paste an API key into a prompt, script, chat, or command.
- Never read the local trmm-mcp config or API-key file.
- Never print or return authorization headers, cookies, API keys or raw credential-bearing requests.
- Treat 401/403 as authentication or permission findings first, not API schema drift.
- Explain that API activity is attributable to the user who owns the key.

## Swagger and beta API

The official documentation describes an optional Swagger UI at `/api/schema/swagger-ui/`. Enabling it requires an administrator to edit Tactical's `local_settings.py`, set `SWAGGER_ENABLED = True`, and restart the Django service.

The same documentation describes a beta API under `/beta/v1`, introduced in Tactical RMM v0.16.5, with filtering and pagination. It requires Swagger to be enabled and a separate `BETA_API_ENABLED = True` setting, followed by a service restart.

These are administrator-controlled server changes. trmm-mcp must not enable Swagger, toggle the beta API, edit Tactical server files, or restart Tactical services automatically. The current adapter does not use the beta API.

## Officially documented examples not yet exposed as trmm-mcp tools

The upstream API guide includes examples for capabilities beyond the current adapter. These are candidate areas for future, narrowly scoped tools:

| Upstream example | Documented operation | Current trmm-mcp status |
| --- | --- | --- |
| Agent inventory | GET `/agents/`, optionally with `detail=false` | Implemented as `trmm_list_agents`. |
| Task inventory | GET `/tasks/` | Implemented as `trmm_list_tasks`. |
| Create collector task | POST `/tasks/` with a task payload | Not implemented. No task creation tool. |
| Custom-field definitions | GET `/core/customfields` | Not implemented as a dedicated tool; the generic GET-only tool may query a validated relative path. |
| Update agent custom fields | PUT `/agents/{agent_id}/` with a custom_fields payload | Not implemented. No arbitrary PUT tool. |
| Run script | POST `/agents/{agent_id}/runscript/` | Implemented as `trmm_run_script` when write tools are enabled. |
| Run a remote command | POST `/agents/{agent_id}/cmd/` | Implemented as `trmm_run_command` when write tools are enabled. |
| Test a script against an agent | POST `/scripts/{agent_id}/test` in the documentation example | Not implemented as a dedicated tool. Confirm the current upstream route and semantics before considering support. |
| Read agent task results | Agent-scoped task/result endpoints shown in the docs | Not currently exposed as dedicated tools. |

The examples above show that Tactical's upstream API has a broader surface than trmm-mcp currently exposes. They do not authorize the AI to issue those operations directly. The MCP server must own endpoint validation, request schemas, permissions and audit-safe behaviour.

## Safe workflow for a missing capability

1. Check the live MCP tool list and this handbook first. Do not infer support from examples or undocumented assumptions.
2. Identify the user's intended outcome, the exact Tactical UI workflow, affected resource and intended scope.
3. Check the official docs for an endpoint example. If undocumented, ask the maintainer to inspect the relevant browser Network request on an authorized instance.
4. Record the HTTP method, relative path, request/response shape, permission requirements, audit behaviour and Tactical version tested. Sanitize all example values.
5. Decide whether the operation is read-only or mutating. Do not infer this solely from the endpoint name.
6. Ask the maintainer to evaluate a dedicated, narrowly scoped MCP tool. Never recommend arbitrary write passthrough.
7. Until the required tool appears in the live MCP tool list, explain that the operation is not supported by this server. Offer a safe manual workflow or a copy-ready feature request.
8. Never include credentials, customer records or unnecessary endpoint identifiers in a compatibility or feature report.

## Sources and caveats

- Official API access documentation: https://docs.tacticalrmm.com/functions/api/
- Official API examples include script execution, agent inventory, task inventory, collector task creation, custom fields and audit queries.
- Endpoint examples can become stale. Always verify current behaviour against the target Tactical version and a sanitized observed response.
- The compatibility tool currently probes only six safe endpoints and samples the first record of list responses. A compatible result is not proof that every upstream API operation works.
