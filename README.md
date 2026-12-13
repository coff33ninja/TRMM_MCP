# Tactical RMM MCP

A Go-based Model Context Protocol server for interacting with Tactical RMM.

## Development

```powershell
go test ./...
go build ./cmd/trmm-mcp
```

## Configuration and secrets

Keep API credentials out of source control. The local `API_KEY.txt` file and local configuration files are excluded by `.gitignore`. Configure credentials through the supported configuration file, `api_key_file`, or the `TRMM_API_KEY` environment variable.

Never commit API keys, access tokens, passwords, or production configuration.
