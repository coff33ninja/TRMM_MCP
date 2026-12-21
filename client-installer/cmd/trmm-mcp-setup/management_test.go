package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/coff33ninja/trmm-mcp/client-installer/internal/clients"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/configedit"
)

func TestStatusInspectsOpenCodeJSONCWithoutExposingEnvValues(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "trmm-mcp.exe")
	config := filepath.Join(dir, "opencode.jsonc")
	if err := os.WriteFile(binary, []byte("server"), 0o700); err != nil {
		t.Fatal(err)
	}
	commandJSON, _ := json.Marshal([]string{binary, "-standalone"})
	content := []byte("{\n // preserve this comment\n \"mcp\": {\"servers\": {\"trmm-mcp\": {\"type\":\"local\",\"command\":" + string(commandJSON) + ",\"environment\":{\"TRMM_ALLOW_WRITE\":\"false\",\"API_TOKEN\":\"secret-value\"}}}}\n}\n")
	if err := os.WriteFile(config, content, 0o600); err != nil {
		t.Fatal(err)
	}
	state := inspectRegistration(clients.Client{ID: "opencode", Name: "OpenCode", Detected: true}, config, "trmm-mcp")
	if state.Status != "managed" || !state.CommandExists {
		t.Fatalf("unexpected state: %+v", state)
	}
	if state.WritePermission != "read-only" {
		t.Fatalf("permission=%q", state.WritePermission)
	}
	if !reflect.DeepEqual(state.EnvironmentKeys, []string{"API_TOKEN", "TRMM_ALLOW_WRITE"}) {
		t.Fatalf("keys=%v", state.EnvironmentKeys)
	}
	if state.Command == "" || state.Arguments[0] != "-standalone" {
		t.Fatalf("registration details missing: %+v", state)
	}
	for _, key := range state.EnvironmentKeys {
		if key == "secret-value" {
			t.Fatal("environment value leaked")
		}
	}
}

func TestStatusInspectsVSCodeJSONCAndBrokenCommand(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "settings.json")
	commandJSON, _ := json.Marshal(filepath.Join(dir, "trmm-mcp.exe"))
	content := []byte("{\n // user setting comment\n \"mcp\": {\"servers\": {\"trmm-mcp\": {\"type\":\"stdio\",\"command\":" + string(commandJSON) + ",\"args\":[\"-standalone\"]}}}\n}\n")
	if err := os.WriteFile(config, content, 0o600); err != nil {
		t.Fatal(err)
	}
	state := inspectRegistration(clients.Client{ID: "vscode-copilot", Name: "VS Code", Detected: true}, config, "trmm-mcp")
	if state.Status != "broken-command" || state.CommandExists {
		t.Fatalf("unexpected state: %+v", state)
	}
}

func TestStatusInspectsCodexTOML(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "trmm-mcp.exe")
	config := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(binary, []byte("server"), 0o700); err != nil {
		t.Fatal(err)
	}
	content := "theme = \"dark\"\n[mcp_servers.trmm-mcp]\ncommand = '" + binary + "'\nargs = [\"-standalone\"]\n"
	if err := os.WriteFile(config, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	state := inspectRegistration(clients.Client{ID: "codex-cli", Name: "Codex"}, config, "trmm-mcp")
	if state.Status != "managed" || !state.CommandExists {
		t.Fatalf("unexpected state: %+v", state)
	}
}

func TestRecoveryIndexTracksAndRemovesBackupPath(t *testing.T) {
	configRoot := t.TempDir()
	configPath := filepath.Join(configRoot, "Code", "User", "settings.json")
	recoveryDir := filepath.Join(configRoot, "trmm-mcp", "transactions")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "trmm-mcp.exe")
	if err := os.WriteFile(binary, []byte("server"), 0o700); err != nil {
		t.Fatal(err)
	}
	commandJSON, _ := json.Marshal(binary)
	content := []byte("{\"mcp\":{\"servers\":{\"trmm-mcp\":{\"type\":\"stdio\",\"command\":" + string(commandJSON) + ",\"args\":[\"-standalone\"]}}}}")
	if err := os.WriteFile(configPath, content, 0o600); err != nil {
		t.Fatal(err)
	}
	backupPath := filepath.Join(t.TempDir(), "transaction.json")
	if err := os.WriteFile(backupPath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	result := configedit.ApplyResult{ConfigPath: configPath, BackupPath: backupPath, Status: "applied"}
	if err := recordRecoveryAt(recoveryDir, "vscode-copilot", "trmm-mcp", result); err != nil {
		t.Fatal(err)
	}
	report, err := collectStatusFrom("trmm-mcp", "all", []clients.Client{{ID: "vscode-copilot", Name: "VS Code", Detected: true, ConfigPaths: []string{configPath}}}, recoveryDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.RecoveryBackups) != 1 || report.RecoveryBackups[0] != backupPath {
		t.Fatalf("status did not expose recovery backup: %#v", report.RecoveryBackups)
	}
	found := false
	for _, registration := range report.Registrations {
		if registration.ClientID == "vscode-copilot" && registration.ConfigPath == configPath {
			found = registration.Status == "managed" && len(registration.Recovery) > 0
		}
	}
	if !found {
		t.Fatal("status did not associate the recovery backup with the VS Code registration")
	}
	removeRecoveryIndexAt(recoveryDir, backupPath)
	entries, err := os.ReadDir(recoveryDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("recovery index was not removed after undo: %d", len(entries))
	}
}

func TestStatusValidatesIntegratedServerConfigAndArguments(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "trmm-mcp.exe")
	config := filepath.Join(dir, "server.toml")
	clientConfig := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(binary, []byte("server"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("[tactical]\napi_url = \"https://example.invalid\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	commandJSON, _ := json.Marshal(binary)
	configJSON, _ := json.Marshal(config)
	content := []byte("{\"mcp\":{\"servers\":{\"trmm-mcp\":{\"type\":\"stdio\",\"command\":" + string(commandJSON) + ",\"args\":[\"-config\"," + string(configJSON) + "]}}}}")
	if err := os.WriteFile(clientConfig, content, 0o600); err != nil {
		t.Fatal(err)
	}
	state := inspectRegistration(clients.Client{ID: "vscode-copilot", Name: "VS Code"}, clientConfig, "trmm-mcp")
	if state.Status != "managed" || state.ServerConfigPath != config {
		t.Fatalf("unexpected integrated registration: %+v", state)
	}
	if !validServerArguments([]string{"-standalone"}) || !validServerArguments([]string{"-config", config}) || validServerArguments([]string{"--config", config}) || validServerArguments([]string{"-config", "relative.toml"}) {
		t.Fatal("server argument validation did not enforce supported absolute forms")
	}
	if err := os.WriteFile(config, []byte("[tactical\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state = inspectRegistration(clients.Client{ID: "vscode-copilot", Name: "VS Code"}, clientConfig, "trmm-mcp")
	if state.Status != "broken-config" {
		t.Fatalf("invalid server TOML not detected: %+v", state)
	}
}
