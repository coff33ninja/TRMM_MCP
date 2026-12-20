package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/coff33ninja/trmm-mcp/client-installer/internal/cliadapter"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/clients"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/configedit"
)

type Request struct {
	BinaryPath string
	ConfigPath string
	Mode       string
	Permission string
	ServerName string
	Clients    []clients.Client
}

type Report struct {
	SchemaVersion  int          `json:"schema_version"`
	Mode           string       `json:"mode"`
	PermissionMode string       `json:"permission_mode"`
	ServerName     string       `json:"server_name"`
	BinaryPath     string       `json:"binary_path"`
	Arguments      []string     `json:"server_arguments"`
	Plans          []ClientPlan `json:"plans"`
	Notice         string       `json:"notice"`
}

type ClientPlan struct {
	ClientID      string                 `json:"client_id"`
	ClientName    string                 `json:"client_name"`
	Detected      bool                   `json:"detected"`
	Action        string                 `json:"action"`
	Method        string                 `json:"method"`
	Executable    string                 `json:"executable,omitempty"`
	Arguments     []string               `json:"arguments,omitempty"`
	ConfigPath    string                 `json:"config_path,omitempty"`
	Environment   map[string]string      `json:"environment,omitempty"`
	ConfigSnippet map[string]any         `json:"config_snippet,omitempty"`
	ConflictCheck string                 `json:"conflict_check"`
	Inspection    *configedit.Inspection `json:"inspection,omitempty"`
	Notes         []string               `json:"notes,omitempty"`
}

func Build(req Request) (Report, error) {
	if req.ServerName == "" {
		req.ServerName = "trmm-mcp"
	}
	if !validServerName(req.ServerName) {
		return Report{}, fmt.Errorf("server name must be 1-64 characters using only letters, numbers, hyphens or underscores")
	}
	if req.Mode == "" {
		req.Mode = "standalone"
	}
	if req.Mode != "standalone" && req.Mode != "integrated" {
		return Report{}, fmt.Errorf("unsupported mode %q: use standalone or integrated", req.Mode)
	}
	permissionMode := "not-applicable"
	environment := map[string]string(nil)
	if req.Mode == "integrated" {
		permissionMode = req.Permission
		if permissionMode == "" {
			permissionMode = "read-only"
		}
		if permissionMode != "read-only" && permissionMode != "write-enabled" {
			return Report{}, fmt.Errorf("permission must be read-only or write-enabled")
		}
		writeValue := "false"
		if permissionMode == "write-enabled" {
			writeValue = "true"
		}
		environment = map[string]string{"TRMM_ALLOW_WRITE": writeValue}
	} else if req.Permission != "" {
		return Report{}, fmt.Errorf("permission is only applicable to integrated mode")
	}
	if !filepath.IsAbs(req.BinaryPath) {
		return Report{}, fmt.Errorf("binary path must be absolute")
	}
	info, err := os.Stat(req.BinaryPath)
	if err != nil {
		return Report{}, fmt.Errorf("cannot access core binary: %w", err)
	}
	if info.IsDir() {
		return Report{}, fmt.Errorf("binary path points to a directory")
	}
	if req.Mode == "integrated" {
		if req.ConfigPath == "" || !filepath.IsAbs(req.ConfigPath) {
			return Report{}, fmt.Errorf("integrated mode requires an absolute --config path")
		}
	}

	serverArgs := []string{"-standalone"}
	if req.Mode == "integrated" {
		serverArgs = []string{"-config", filepath.Clean(req.ConfigPath)}
	}

	report := Report{
		SchemaVersion:  1,
		Mode:           "read-only-plan",
		PermissionMode: permissionMode,
		ServerName:     req.ServerName,
		BinaryPath:     filepath.Clean(req.BinaryPath),
		Arguments:      serverArgs,
		Plans:          make([]ClientPlan, 0, len(req.Clients)),
		Notice:         "Preview only. JSON and TOML adapters inspect only the selected registration without changing configuration. Claude Code, Codex CLI, Gemini CLI and OpenCode use isolated staged profiles with their official CLIs; Claude Desktop, Cursor, Windsurf and Antigravity use guarded JSON file adapters. Existing registration values and secrets are not copied into installer output.",
	}

	for _, client := range req.Clients {
		item := ClientPlan{
			ClientID:      client.ID,
			ClientName:    client.Name,
			Detected:      client.Detected,
			Action:        "not-detected",
			Method:        client.SupportLevel,
			ConflictCheck: "not-supported",
		}
		if !client.Detected {
			item.Notes = []string{"Client was not detected; no registration is proposed."}
			report.Plans = append(report.Plans, item)
			continue
		}

		item.Action = "would-register"
		if (client.ID == "opencode" && filepath.Ext(preferredConfigPath(client)) == ".jsonc") || client.ID == "vscode-copilot" {
			item.Method = "jsonc-file"
			item.ConfigPath = preferredConfigPath(client)
			var entry map[string]any
			if client.ID == "opencode" {
				command := append([]string{req.BinaryPath}, serverArgs...)
				entry = map[string]any{"type": "local", "command": command}
				if len(environment) > 0 {
					entry["environment"] = environment
				}
			} else {
				entry = map[string]any{"type": "stdio", "command": req.BinaryPath, "args": serverArgs}
				if len(environment) > 0 {
					entry["env"] = environment
				}
			}
			item.Environment = environment
			item.ConfigSnippet = map[string]any{"mcp": map[string]any{"servers": map[string]any{req.ServerName: entry}}}
			format := "vscode"
			if client.ID == "opencode" {
				format = "opencode"
			}
			inspection := configedit.InspectJSONC(item.ConfigPath, req.ServerName, req.BinaryPath, serverArgs, environment, format)
			item.Inspection = &inspection
			item.ConflictCheck = inspection.ConflictCheck
			switch inspection.Status {
			case "already-managed":
				item.Action = "already-configured"
			case "conflict", "invalid-config", "unreadable":
				item.Action = "conflict"
				item.Notes = append(item.Notes, inspection.Reason)
			}
			item.Notes = append(item.Notes, "Comment-preserving JSONC registration preview; no configuration was changed.")
			if req.Mode == "integrated" {
				item.Notes = append(item.Notes, "TRMM_ALLOW_WRITE is explicitly set by the selected permission mode.")
			}
			report.Plans = append(report.Plans, item)
			continue
		}
		switch client.ID {
		case "claude-code", "codex-cli", "gemini-cli", "opencode":
			if !hasCLI(&item, client.Executable) {
				break
			}
			if client.VersionStatus != "supported" {
				item.Action = "detection-only"
				item.ConflictCheck = "not-run"
				item.Notes = append(item.Notes, client.Notes...)
				if client.VersionStatus == "" {
					item.Notes = append(item.Notes, "CLI version is unknown; apply remains disabled until a tested version is verified.")
				}
				break
			}
			if client.Version != "" {
				item.Notes = append(item.Notes, "Detected tested CLI version "+client.Version+".")
			}
			item.Method = "cli"
			item.Arguments, _ = cliadapter.BuildAddArgsWithEnv(client.ID, req.ServerName, req.BinaryPath, serverArgs, environment)
			item.Environment = environment
			if len(client.ConfigPaths) == 0 {
				item.ConflictCheck = "failed"
				item.Action = "conflict"
				item.Notes = append(item.Notes, "No supported user configuration path was detected; refusing to offer an apply plan.")
				break
			}
			item.ConfigPath = preferredConfigPath(client)
			status, reason, inspectErr := cliadapter.InspectWithEnv(client.ID, item.ConfigPath, req.ServerName, req.BinaryPath, serverArgs, environment)
			if inspectErr != nil {
				item.ConflictCheck = "failed"
				item.Action = "conflict"
				item.Notes = append(item.Notes, inspectErr.Error())
				break
			}
			item.ConflictCheck = "performed"
			switch status {
			case "already-managed":
				item.Action = "already-configured"
			case "conflict":
				item.Action = "conflict"
				item.Notes = append(item.Notes, reason)
			default:
				item.Notes = append(item.Notes, reason)
			}
		case "vscode-copilot":
			if !hasCLI(&item, client.Executable) {
				break
			}
			config := map[string]any{
				"name":    req.ServerName,
				"type":    "stdio",
				"command": req.BinaryPath,
				"args":    serverArgs,
			}
			if len(environment) > 0 {
				config["env"] = environment
			}
			item.Environment = environment
			payload, err := json.Marshal(config)
			if err != nil {
				return Report{}, fmt.Errorf("encode VS Code registration: %w", err)
			}
			item.Arguments = []string{"--add-mcp", string(payload)}
			item.ConfigSnippet = config
		case "claude-desktop", "cursor", "windsurf", "antigravity":
			item.Method = "file"
			if len(client.ConfigPaths) == 0 {
				return Report{}, fmt.Errorf("client %s has no known configuration path", client.ID)
			}
			item.ConfigPath = client.ConfigPaths[0]
			entry := map[string]any{"command": req.BinaryPath, "args": serverArgs}
			if len(environment) > 0 {
				entry["env"] = environment
			}
			item.Environment = environment
			item.ConfigSnippet = map[string]any{"mcpServers": map[string]any{req.ServerName: entry}}
			inspection := configedit.InspectWithEnv(item.ConfigPath, req.ServerName, req.BinaryPath, serverArgs, environment)
			item.Inspection = &inspection
			item.ConflictCheck = inspection.ConflictCheck
			switch inspection.Status {
			case "already-managed":
				item.Action = "already-configured"
			case "conflict", "invalid-config", "unreadable":
				item.Action = "conflict"
				item.Notes = append(item.Notes, inspection.Reason)
			}
		default:
			item.Action = "unsupported"
			item.Notes = []string{"No registration adapter exists for this client."}
		}
		if req.Mode == "integrated" {
			item.Notes = append(item.Notes, "Permission choice is explicit in this preview; the client registration sets TRMM_ALLOW_WRITE to override the protected TOML value.")
		}
		item.Notes = append(item.Notes, "Preview only; no configuration was changed.")
		report.Plans = append(report.Plans, item)
	}
	return report, nil
}

func validServerName(value string) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func preferredConfigPath(client clients.Client) string {
	if len(client.ExistingConfigPaths) > 0 {
		return client.ExistingConfigPaths[0]
	}
	if len(client.ConfigPaths) > 0 {
		return client.ConfigPaths[0]
	}
	return ""
}

func hasCLI(item *ClientPlan, executable string) bool {
	item.Method = "cli"
	item.Executable = executable
	if executable == "" {
		item.Action = "needs-cli"
		item.Notes = append(item.Notes, "The client configuration was found, but its management CLI is not available on PATH.")
		return false
	}
	return true
}
