# OpenAI-compatible function calling

The core executable exposes the existing MCP tools through an additional
function-calling command interface. This is an executable-first adapter, not
another server or a network listener. It supports the two common tool-definition
shapes:

- Chat Completions: [{ "type": "function", "function": { "name": "...", "parameters": {} } }]
- Responses API: [{ "type": "function", "name": "...", "parameters": {} }]

The Go package at internal/openai_compat remains available to Go applications
that want to embed the bridge directly. Both paths use the same in-process MCP
server and original tool handlers. Tactical validation, permission gates,
output limits and server-side write confirmation are not duplicated.

## Executable interface

List the registered tools in Chat Completions format:

```powershell
trmm-mcp functions tools --format chat-completions
```

List them in Responses API format:

```powershell
trmm-mcp functions tools --format responses
```

Run without Tactical configuration to expose only standalone project and
release tools:

```powershell
trmm-mcp functions tools --standalone
```

Execute a function by passing its JSON arguments as one line on standard input:

```powershell
'{"agent":"KUSANAGI"}' | trmm-mcp functions call --name trmm_get_agent
```

Use --config PATH to select a non-default configuration file. Without it, the
same config discovery and environment-variable rules as the regular server
apply. The command writes only the machine-readable result to stdout; errors,
logs and approval prompts go to stderr. It does not contact a model provider or
start a listener. The calling application owns the model request/response loop
and sends the returned output back as the function result.

The interface is suitable for subprocess integrations from Python, JavaScript,
PowerShell and other languages. A host can launch the executable, parse the
tool-definition JSON, pass a function call to the executable, then return the
JSON result to its model provider. No Go runtime or HTTP service is required
for those hosts.

## Write-tool safety

- Read-only tools are exported by default.
- Write tools are registered only when the protected server configuration
  explicitly enables tactical.allow_write.
- When write tools are enabled, each call still triggers the server's own
  cryptographically bound, per-call MCP confirmation. The executable displays
  the exact server-provided confirmation message and schema on stderr.
- The operator must type the exact word approve at the terminal prompt.
  Anything else, an unavailable prompt, or an unsupported elicitation mode
  declines or fails closed.
- Do not automate the approval response or treat a model-generated function
  call as user approval.
- Keep API credentials in the protected server configuration or environment.
  They are never included in tool definitions or function results.

The stdin contract for functions call is one JSON object per line. If a write
requires approval, the same interactive stdin stream is then used for the
approval response. Non-interactive hosts should leave writes disabled unless
they provide a separate, explicitly user-controlled approval workflow through
the embeddable Go bridge.

## Go embedding

Go applications can bypass the subprocess boundary and use the package directly:

```go
bridge, err := openai_compat.New(ctx, server.New(cfg, api, logger), approvalHandler)
if err != nil {
    return err
}
defer bridge.Close()

chatTools := bridge.Tools()
responsesTools := bridge.ResponsesTools()

result, err := bridge.Call(ctx, functionName, json.RawMessage(argumentsJSON))
if err != nil {
    return err
}
// Send result.Output as the function result and preserve result.IsError.
```

When approvalHandler is nil, only read-only tools are exported. To expose
write tools, the host must present the exact MCP elicitation request to the
user and return accept, decline or cancel. The bridge never automatically
approves a write.

## Protocol boundary

OpenAI-compatible function calling is a model-to-application tool-call
contract, not a standalone remote execution protocol. The executable interface
provides local subprocess interoperability while keeping MCP as the primary
server protocol. No HTTP function host, daemon, listening port or extra service
is introduced.
