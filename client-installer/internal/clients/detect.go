package clients

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Client struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	Detected            bool     `json:"detected"`
	SupportLevel        string   `json:"support_level"`
	Executable          string   `json:"executable,omitempty"`
	ConfigPaths         []string `json:"config_paths,omitempty"`
	ExistingConfigPaths []string `json:"existing_config_paths,omitempty"`
	DetectedBy          []string `json:"detected_by,omitempty"`
	Notes               []string `json:"notes,omitempty"`
	Version             string   `json:"version,omitempty"`
	VersionStatus       string   `json:"version_status,omitempty"`
}

type Detector struct {
	GOOS            string
	HomeDir         string
	AppData         string
	LocalAppData    string
	XDGConfigHome   string
	CodexHome       string
	ClaudeConfigDir string
	GeminiCLIHome   string
	LookPath        func(string) (string, error)
	Exists          func(string) bool
	VersionProbe    func(string) (string, error)
}

func NewDetector() Detector {
	home, _ := os.UserHomeDir()
	return Detector{
		GOOS:            runtime.GOOS,
		HomeDir:         home,
		AppData:         os.Getenv("APPDATA"),
		LocalAppData:    os.Getenv("LOCALAPPDATA"),
		XDGConfigHome:   os.Getenv("XDG_CONFIG_HOME"),
		CodexHome:       os.Getenv("CODEX_HOME"),
		ClaudeConfigDir: os.Getenv("CLAUDE_CONFIG_DIR"),
		GeminiCLIHome:   os.Getenv("GEMINI_CLI_HOME"),
		LookPath:        exec.LookPath,
		Exists: func(path string) bool {
			info, err := os.Stat(path)
			return err == nil && !info.IsDir()
		},
		VersionProbe: probeCLI,
	}
}

func (d Detector) DetectAll() []Client {
	home := d.HomeDir
	configHome := d.XDGConfigHome
	if configHome == "" {
		configHome = filepath.Join(home, ".config")
	}
	codexHome := d.CodexHome
	geminiHome := d.GeminiCLIHome
	if geminiHome == "" {
		geminiHome = home
	}
	if codexHome == "" {
		codexHome = filepath.Join(home, ".codex")
	}
	openCodeConfigHome := configHome
	switch d.GOOS {
	case "windows":
		if d.AppData != "" {
			openCodeConfigHome = d.AppData
		} else {
			openCodeConfigHome = filepath.Join(home, "AppData", "Roaming")
		}
	case "darwin":
		openCodeConfigHome = filepath.Join(home, "Library", "Application Support")
	}
	claudeConfigHome := d.XDGConfigHome
	claudeMCPConfig := d.ClaudeConfigDir
	if claudeMCPConfig != "" {
		claudeMCPConfig = filepath.Join(claudeMCPConfig, ".claude.json")
	} else {
		claudeMCPConfig = filepath.Join(home, ".claude.json")
	}
	switch d.GOOS {
	case "windows":
		claudeConfigHome = d.AppData
		if claudeConfigHome == "" {
			claudeConfigHome = filepath.Join(home, "AppData", "Roaming")
		}
	case "darwin":
		claudeConfigHome = filepath.Join(home, "Library", "Application Support")
	default:
		if claudeConfigHome == "" {
			claudeConfigHome = configHome
		}
	}

	clients := []Client{
		{
			ID:           "claude-code",
			Name:         "Claude Code",
			SupportLevel: "cli-managed",
			ConfigPaths:  []string{claudeMCPConfig},
			Notes:        []string{"Detection invokes only the CLI --version command; it does not launch the interactive client."},
		},
		{
			ID:           "codex-cli",
			Name:         "Codex CLI",
			SupportLevel: "cli-managed",
			ConfigPaths:  []string{filepath.Join(codexHome, "config.toml")},
			Notes:        []string{"Detection invokes only the CLI --version command; it does not launch the interactive client."},
		},
		{
			ID:           "opencode",
			Name:         "OpenCode",
			SupportLevel: "cli-managed",
			ConfigPaths: []string{
				filepath.Join(openCodeConfigHome, "opencode", "opencode.json"),
				filepath.Join(openCodeConfigHome, "opencode", "opencode.jsonc"),
			},
			Notes: []string{"Current configuration nests servers under mcp.servers; the installer uses OPENCODE_CONFIG_DIR to isolate the native CLI profile during staging."},
		},
		{
			ID: "gemini-cli", Name: "Gemini CLI", SupportLevel: "cli-managed",
			ConfigPaths: []string{filepath.Join(geminiHome, ".gemini", "settings.json")},
			Notes:       []string{"MCP servers use mcpServers in settings.json. Apply uses GEMINI_CLI_HOME to isolate the native CLI profile during staging."},
		},
		{
			ID: "antigravity", Name: "Google Antigravity", SupportLevel: "file-managed",
			ConfigPaths: []string{filepath.Join(home, ".gemini", "config", "mcp_config.json")},
			Notes:       []string{"Global MCP configuration uses ~/.gemini/config/mcp_config.json; workspace scope is a separate opt-in target."},
		},
		{
			ID:           "vscode-copilot",
			Name:         "VS Code with GitHub Copilot",
			SupportLevel: "file-managed",
			ConfigPaths:  []string{vscodeSettingsConfig(d.GOOS, home, configHome, d.AppData)},
			Notes:        []string{"The stable VS Code user profile stores MCP servers in settings.json under mcp.servers. The JSONC editor preserves comments and unrelated settings; custom profiles and Insiders are not modified automatically."},
		},
		{
			ID:           "claude-desktop",
			Name:         "Claude Desktop",
			SupportLevel: "file-managed",
			ConfigPaths: []string{
				claudeDesktopConfig(d.GOOS, home, claudeConfigHome),
			},
		},
		{
			ID:           "cursor",
			Name:         "Cursor",
			SupportLevel: "file-managed",
			ConfigPaths:  []string{filepath.Join(home, ".cursor", "mcp.json")},
		},
		{
			ID:           "windsurf",
			Name:         "Windsurf",
			SupportLevel: "file-managed",
			ConfigPaths:  []string{filepath.Join(home, ".codeium", "windsurf", "mcp_config.json")},
		},
	}

	commands := map[string]string{
		"claude-code":    "claude",
		"codex-cli":      "codex",
		"opencode":       "opencode",
		"gemini-cli":     "gemini",
		"antigravity":    "agy",
		"vscode-copilot": "code",
	}
	for i := range clients {
		if command := commands[clients[i].ID]; command != "" && d.LookPath != nil {
			if path, err := d.LookPath(command); err == nil && path != "" {
				clients[i].Executable = path
				clients[i].DetectedBy = append(clients[i].DetectedBy, "command:"+command)
			}
		}
		if clients[i].ID == "claude-desktop" || clients[i].ID == "cursor" || clients[i].ID == "windsurf" {
			if path := d.findDesktopApp(clients[i].ID); path != "" {
				clients[i].Executable = path
				clients[i].DetectedBy = append(clients[i].DetectedBy, "application:"+path)
			}
		}
		for _, path := range clients[i].ConfigPaths {
			if path != "" && d.Exists != nil && d.Exists(path) {
				clients[i].ExistingConfigPaths = append(clients[i].ExistingConfigPaths, path)
				clients[i].DetectedBy = append(clients[i].DetectedBy, "config:"+path)
			}
		}
		clients[i].Detected = len(clients[i].DetectedBy) > 0
		if clients[i].Detected && clients[i].Executable != "" && (clients[i].ID == "claude-code" || clients[i].ID == "codex-cli" || clients[i].ID == "opencode" || clients[i].ID == "gemini-cli") {
			probe := d.VersionProbe
			if probe == nil {
				probe = probeCLI
			}
			version, err := probe(clients[i].Executable)
			if err != nil {
				clients[i].VersionStatus = "unavailable"
				clients[i].Notes = append(clients[i].Notes, "CLI version could not be verified; apply is disabled until the version is known.")
			} else {
				clients[i].Version = version
				if IsSupportedVersion(clients[i].ID, version) {
					clients[i].VersionStatus = "supported"
				} else {
					clients[i].VersionStatus = "unsupported"
					clients[i].Notes = append(clients[i].Notes, "This CLI version is outside the tested compatibility range; apply is disabled.")
				}
			}
		}
		if !clients[i].Detected {
			clients[i].Notes = append(clients[i].Notes, "No supported executable or configuration file was found in the documented locations.")
		}
	}
	return clients
}

func vscodeSettingsConfig(goos, home, configHome, appData string) string {
	switch goos {
	case "windows":
		if appData == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(appData, "Code", "User", "settings.json")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Code", "User", "settings.json")
	default:
		return filepath.Join(configHome, "Code", "User", "settings.json")
	}
}

func claudeDesktopConfig(goos, home, configHome string) string {
	switch goos {
	case "windows":
		return filepath.Join(configHome, "Claude", "claude_desktop_config.json")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json")
	default:
		return filepath.Join(configHome, "Claude", "claude_desktop_config.json")
	}
}

func (d Detector) findDesktopApp(id string) string {
	var candidates []string
	switch d.GOOS {
	case "windows":
		base := d.LocalAppData
		if base == "" {
			base = filepath.Join(d.HomeDir, "AppData", "Local")
		}
		switch id {
		case "claude-desktop":
			candidates = []string{filepath.Join(base, "Programs", "Claude", "Claude.exe")}
		case "cursor":
			candidates = []string{filepath.Join(base, "Programs", "Cursor", "Cursor.exe")}
		case "windsurf":
			candidates = []string{filepath.Join(base, "Programs", "Windsurf", "Windsurf.exe")}
		}
	case "darwin":
		app := map[string]string{
			"claude-desktop": "Claude",
			"cursor":         "Cursor",
			"windsurf":       "Windsurf",
		}[id]
		if app != "" {
			candidates = []string{
				filepath.Join("/Applications", app+".app", "Contents", "MacOS", app),
				filepath.Join(d.HomeDir, "Applications", app+".app", "Contents", "MacOS", app),
			}
		}
	default:
		command := map[string]string{
			"claude-desktop": "claude-desktop",
			"cursor":         "cursor",
			"windsurf":       "windsurf",
		}[id]
		if command != "" && d.LookPath != nil {
			if path, err := d.LookPath(command); err == nil {
				return path
			}
		}
	}
	for _, path := range candidates {
		if d.Exists != nil && d.Exists(path) {
			return path
		}
	}
	return ""
}

func probeCLI(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var command *exec.Cmd
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(path), ".cmd") {
		base := filepath.Dir(path)
		geminiEntrypoint := filepath.Join(base, "node_modules", "@google", "gemini-cli", "bundle", "gemini.js")
		opencodeEntrypoint := filepath.Join(base, "node_modules", "@opencode", "cli", "bin", "opencode.exe")
		switch {
		case strings.EqualFold(filepath.Base(path), "gemini.cmd"):
			if _, err := os.Stat(geminiEntrypoint); err != nil {
				return "", fmt.Errorf("Gemini CLI entrypoint: %w", err)
			}
			node, err := exec.LookPath("node")
			if err != nil {
				return "", err
			}
			command = exec.CommandContext(ctx, node, geminiEntrypoint, "--version")
		case strings.EqualFold(filepath.Base(path), "opencode.cmd"):
			if _, err := os.Stat(opencodeEntrypoint); err != nil {
				return "", fmt.Errorf("OpenCode executable: %w", err)
			}
			command = exec.CommandContext(ctx, opencodeEntrypoint, "--version")
		default:
			return "", fmt.Errorf("unsupported shell-based CLI shim %q", filepath.Base(path))
		}
	} else {
		command = exec.CommandContext(ctx, path, "--version")
	}
	output, err := command.CombinedOutput()
	if err != nil {
		return "", err
	}
	return ParseVersionOutput("", output)
}
