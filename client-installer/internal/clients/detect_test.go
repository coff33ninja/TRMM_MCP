package clients

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectCLIClientsAndProbeSupportedVersions(t *testing.T) {
	home := t.TempDir()
	calls := map[string]string{
		"claude":   filepath.Join(home, "bin", "claude.exe"),
		"codex":    filepath.Join(home, "bin", "codex.exe"),
		"opencode": filepath.Join(home, "bin", "opencode.exe"),
		"code":     filepath.Join(home, "bin", "code.cmd"),
	}
	lookups := 0
	probes := 0
	d := Detector{
		GOOS:    "windows",
		HomeDir: home,
		AppData: filepath.Join(home, "AppData", "Roaming"),
		LookPath: func(name string) (string, error) {
			lookups++
			if path, ok := calls[name]; ok {
				return path, nil
			}
			return "", os.ErrNotExist
		},
		Exists: func(string) bool { return false },
		VersionProbe: func(path string) (string, error) {
			probes++
			if strings.Contains(path, "claude") {
				return "2.1.332", nil
			}
			return "0.146.1", nil
		},
	}
	got := d.DetectAll()
	if lookups != 4 {
		t.Fatalf("expected four PATH lookups, got %d", lookups)
	}
	if probes != 2 {
		t.Fatalf("expected two CLI version probes, got %d", probes)
	}
	for _, id := range []string{"claude-code", "codex-cli", "opencode", "vscode-copilot"} {
		client := findClient(t, got, id)
		if !client.Detected || client.Executable == "" {
			t.Errorf("%s should be detected from PATH: %#v", id, client)
		}
	}
	if findClient(t, got, "claude-desktop").Detected {
		t.Fatal("Claude Desktop must not be inferred from the Claude Code CLI")
	}
	if client := findClient(t, got, "claude-code"); client.Version != "2.1.332" || client.VersionStatus != "supported" {
		t.Fatalf("Claude Code version was not reported as supported: %#v", client)
	}
	if client := findClient(t, got, "codex-cli"); client.Version != "0.146.1" || client.VersionStatus != "supported" {
		t.Fatalf("Codex version was not reported as supported: %#v", client)
	}
}

func TestDetectFileManagedClientsFromKnownConfigPaths(t *testing.T) {
	home := t.TempDir()
	appData := filepath.Join(home, "AppData", "Roaming")
	claude := filepath.Join(appData, "Claude", "claude_desktop_config.json")
	cursor := filepath.Join(home, ".cursor", "mcp.json")
	windsurf := filepath.Join(home, ".codeium", "windsurf", "mcp_config.json")
	for _, path := range []string{claude, cursor, windsurf} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d := Detector{
		GOOS:         "windows",
		HomeDir:      home,
		AppData:      appData,
		LocalAppData: filepath.Join(home, "AppData", "Local"),
		LookPath:     func(string) (string, error) { return "", os.ErrNotExist },
		Exists: func(path string) bool {
			info, err := os.Stat(path)
			return err == nil && !info.IsDir()
		},
	}
	got := d.DetectAll()
	for id, expected := range map[string]string{
		"claude-desktop": claude,
		"cursor":         cursor,
		"windsurf":       windsurf,
	} {
		client := findClient(t, got, id)
		if !client.Detected {
			t.Errorf("%s should be detected from config file", id)
			continue
		}
		if len(client.ExistingConfigPaths) != 1 || client.ExistingConfigPaths[0] != expected {
			t.Errorf("%s config path mismatch: %#v", id, client.ExistingConfigPaths)
		}
	}
}

func TestClaudeConfigDirOverridesDefaultMCPConfigPath(t *testing.T) {
	home := t.TempDir()
	configDir := filepath.Join(t.TempDir(), "claude-profile")
	d := Detector{
		GOOS:            "windows",
		HomeDir:         home,
		ClaudeConfigDir: configDir,
		LookPath:        func(string) (string, error) { return "", os.ErrNotExist },
		Exists:          func(string) bool { return false },
	}
	client := findClient(t, d.DetectAll(), "claude-code")
	want := filepath.Join(configDir, ".claude.json")
	if client.ConfigPaths[0] != want {
		t.Fatalf("Claude Code config path = %q, want %q", client.ConfigPaths[0], want)
	}
}

func TestCodexHomeEnvironmentOverridesDefaultConfigDirectory(t *testing.T) {
	home := t.TempDir()
	codexHome := filepath.Join(t.TempDir(), "custom-codex-home")
	d := Detector{
		GOOS:      "windows",
		HomeDir:   home,
		CodexHome: codexHome,
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
		Exists:    func(string) bool { return false },
	}
	client := findClient(t, d.DetectAll(), "codex-cli")
	want := filepath.Join(codexHome, "config.toml")
	if client.ConfigPaths[0] != want {
		t.Fatalf("Codex config path = %q, want %q", client.ConfigPaths[0], want)
	}
}

func TestOpenCodeUsesUserDotConfigOnWindows(t *testing.T) {
	home := t.TempDir()
	appData := filepath.Join(home, "AppData", "Roaming")
	config := filepath.Join(home, ".config", "opencode", "opencode.json")
	if err := os.MkdirAll(filepath.Dir(config), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := Detector{
		GOOS:    "windows",
		HomeDir: home,
		AppData: appData,
		LookPath: func(name string) (string, error) {
			if name == "opencode" {
				return filepath.Join(home, "bin", "opencode.exe"), nil
			}
			return "", os.ErrNotExist
		},
		Exists: func(path string) bool {
			info, err := os.Stat(path)
			return err == nil && !info.IsDir()
		},
	}
	client := findClient(t, d.DetectAll(), "opencode")
	if client.ConfigPaths[0] != config {
		t.Fatalf("OpenCode config path = %q, want %q", client.ConfigPaths[0], config)
	}
	if len(client.ExistingConfigPaths) != 1 || client.ExistingConfigPaths[0] != config {
		t.Fatalf("OpenCode existing config path mismatch: %#v", client.ExistingConfigPaths)
	}
}

func TestUnknownClientsRemainNotDetected(t *testing.T) {
	d := Detector{
		GOOS:     "linux",
		HomeDir:  t.TempDir(),
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
		Exists:   func(string) bool { return false },
	}
	for _, client := range d.DetectAll() {
		if client.Detected {
			t.Errorf("unexpected detection for %s", client.ID)
		}
	}
}

func findClient(t *testing.T, all []Client, id string) Client {
	t.Helper()
	for _, client := range all {
		if client.ID == id {
			return client
		}
	}
	t.Fatalf("client %q not found", id)
	return Client{}
}
