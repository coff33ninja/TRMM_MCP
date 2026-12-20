package plan

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/coff33ninja/trmm-mcp/client-installer/internal/clients"
)

func TestBuildCLIPlans(t *testing.T) {
	binary := testBinary(t)
	detected := []clients.Client{
		{ID: "claude-code", Name: "Claude Code", Detected: true, Executable: "claude.exe", SupportLevel: "cli-managed", Version: "2.1.332", VersionStatus: "supported", ConfigPaths: []string{filepath.Join(t.TempDir(), ".claude.json")}},
		{ID: "codex-cli", Name: "Codex CLI", Detected: true, Executable: "codex.exe", SupportLevel: "cli-managed", Version: "0.146.1", VersionStatus: "supported", ConfigPaths: []string{filepath.Join(t.TempDir(), "config.toml")}},
		{ID: "opencode", Name: "OpenCode", Detected: true, Executable: "opencode.cmd", SupportLevel: "cli-managed", Version: "2.6.4", VersionStatus: "supported", ConfigPaths: []string{filepath.Join(t.TempDir(), "opencode.json")}},
		{ID: "gemini-cli", Name: "Gemini CLI", Detected: true, Executable: "gemini.cmd", SupportLevel: "cli-managed", Version: "0.74.1", VersionStatus: "supported", ConfigPaths: []string{filepath.Join(t.TempDir(), "settings.json")}},
		{ID: "vscode-copilot", Name: "VS Code", Detected: true, Executable: "code.cmd", SupportLevel: "file-managed", ConfigPaths: []string{filepath.Join(t.TempDir(), "settings.json")}},
	}
	report, err := Build(Request{BinaryPath: binary, Clients: detected})
	if err != nil {
		t.Fatal(err)
	}
	if report.SchemaVersion != 1 || report.Mode != "read-only-plan" {
		t.Fatalf("unexpected report metadata: %#v", report)
	}
	want := map[string][]string{
		"claude-code": {"mcp", "add", "--transport", "stdio", "--scope", "user", "trmm-mcp", "--", binary, "-standalone"},
		"codex-cli":   {"mcp", "add", "trmm-mcp", "--", binary, "-standalone"},
		"gemini-cli":  {"mcp", "add", "--scope", "user", "--transport", "stdio", "trmm-mcp", binary, "--", "-standalone"},
		"opencode":    {"mcp", "add", "trmm-mcp", "--global", "--", binary, "-standalone"},
	}
	for _, item := range report.Plans {
		if item.Action != "would-register" {
			t.Errorf("%s action = %q", item.ClientID, item.Action)
		}
		if item.ClientID == "vscode-copilot" {
			if item.Method != "jsonc-file" || item.ConfigPath == "" || item.ConflictCheck != "performed" {
				t.Fatalf("unexpected VS Code JSONC plan: %#v", item)
			}
			mcp := item.ConfigSnippet["mcp"].(map[string]any)
			servers := mcp["servers"].(map[string]any)
			entry := servers["trmm-mcp"].(map[string]any)
			if entry["type"] != "stdio" || entry["command"] != binary {
				t.Errorf("unexpected VS Code registration: %#v", entry)
			}
			continue
		}
		if !reflect.DeepEqual(item.Arguments, want[item.ClientID]) {
			t.Errorf("%s args = %#v, want %#v", item.ClientID, item.Arguments, want[item.ClientID])
		}
	}
}

func TestBuildFilePlans(t *testing.T) {
	binary := testBinary(t)
	config := filepath.Join(t.TempDir(), "claude_desktop_config.json")
	detected := []clients.Client{
		{ID: "claude-desktop", Name: "Claude Desktop", Detected: true, SupportLevel: "file-managed", ConfigPaths: []string{config}},
		{ID: "cursor", Name: "Cursor", Detected: true, SupportLevel: "file-managed", ConfigPaths: []string{"cursor-mcp.json"}},
		{ID: "windsurf", Name: "Windsurf", Detected: true, SupportLevel: "file-managed", ConfigPaths: []string{"windsurf-mcp.json"}},
		{ID: "antigravity", Name: "Google Antigravity", Detected: true, SupportLevel: "file-managed", ConfigPaths: []string{"antigravity-mcp.json"}},
	}
	report, err := Build(Request{BinaryPath: binary, Clients: detected})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range report.Plans {
		if item.Action != "would-register" || item.Method != "file" || item.ConfigPath == "" {
			t.Errorf("invalid file plan: %#v", item)
		}
		servers, ok := item.ConfigSnippet["mcpServers"].(map[string]any)
		if !ok {
			t.Fatalf("%s snippet missing mcpServers: %#v", item.ClientID, item.ConfigSnippet)
		}
		entry, ok := servers["trmm-mcp"].(map[string]any)
		if !ok {
			t.Errorf("%s snippet missing server entry", item.ClientID)
			continue
		}
		if entry["command"] != binary {
			t.Errorf("%s command = %v, want %s", item.ClientID, entry["command"], binary)
		}
	}
}

func TestFilePlanDetectsExistingConflictWithoutChangingConfig(t *testing.T) {
	binary := testBinary(t)
	config := filepath.Join(t.TempDir(), "mcp.json")
	original := `{"theme":"dark","mcpServers":{"trmm-mcp":{"command":"C:/other.exe","args":["--old"]}}}`
	if err := os.WriteFile(config, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := Build(Request{
		BinaryPath: binary,
		Clients: []clients.Client{
			{ID: "cursor", Name: "Cursor", Detected: true, SupportLevel: "file-managed", ConfigPaths: []string{config}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	item := report.Plans[0]
	if item.Action != "conflict" || item.ConflictCheck != "performed" || item.Inspection == nil || item.Inspection.Status != "conflict" {
		t.Fatalf("expected explicit conflict result, got %#v", item)
	}
	got, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatal("plan modified the existing client configuration")
	}
}

func TestIntegratedModeRequiresAbsoluteConfigPath(t *testing.T) {
	binary := testBinary(t)
	_, err := Build(Request{BinaryPath: binary, Mode: "integrated", ConfigPath: "relative.toml"})
	if err == nil {
		t.Fatal("expected integrated mode to reject a relative config path")
	}
}

func TestIntegratedModeUsesProtectedConfigArgument(t *testing.T) {
	binary := testBinary(t)
	config := filepath.Join(t.TempDir(), "trmm-mcp.toml")
	report, err := Build(Request{BinaryPath: binary, ConfigPath: config, Mode: "integrated"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(report.Arguments, []string{"-config", config}) {
		t.Fatalf("server arguments = %#v", report.Arguments)
	}
}

func TestBuildRejectsUnsafeServerNames(t *testing.T) {
	binary := testBinary(t)
	for _, name := range []string{"has space", "bad/name", "bad.name", string(make([]byte, 65))} {
		if _, err := Build(Request{BinaryPath: binary, ServerName: name}); err == nil {
			t.Errorf("expected server name %q to be rejected", name)
		}
	}
}

func TestBuildRejectsMissingOrRelativeBinary(t *testing.T) {
	if _, err := Build(Request{BinaryPath: "relative.exe"}); err == nil {
		t.Fatal("expected relative binary path to be rejected")
	}
	if _, err := Build(Request{BinaryPath: filepath.Join(t.TempDir(), "missing.exe")}); err == nil {
		t.Fatal("expected missing binary to be rejected")
	}
}

func TestCLIClientWithoutManagementCommandNeedsCLI(t *testing.T) {
	binary := testBinary(t)
	report, err := Build(Request{
		BinaryPath: binary,
		Clients: []clients.Client{
			{ID: "codex-cli", Name: "Codex CLI", Detected: true, SupportLevel: "cli-managed"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Plans[0].Action != "needs-cli" {
		t.Fatalf("action = %q, want needs-cli", report.Plans[0].Action)
	}
}

func TestBuildCLIPlanDetectsCodexConflict(t *testing.T) {
	binary := testBinary(t)
	config := filepath.Join(t.TempDir(), "config.toml")
	original := `[mcp_servers.trmm-mcp]
command = "C:/other.exe"
args = ["--other"]
`
	if err := os.WriteFile(config, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := Build(Request{
		BinaryPath: binary,
		Clients: []clients.Client{{
			ID: "codex-cli", Name: "Codex CLI", Detected: true, Executable: "codex.exe", Version: "0.146.1", VersionStatus: "supported",
			SupportLevel: "cli-managed", ConfigPaths: []string{config},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	item := report.Plans[0]
	if item.Action != "conflict" || item.ConflictCheck != "performed" || item.ConfigPath != config {
		t.Fatalf("expected a read-only Codex conflict plan, got %#v", item)
	}
	after, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != original {
		t.Fatal("plan changed Codex config")
	}
}

func TestUndetectedClientIsSkipped(t *testing.T) {
	binary := testBinary(t)
	report, err := Build(Request{
		BinaryPath: binary,
		Clients: []clients.Client{
			{ID: "cursor", Name: "Cursor", Detected: false, SupportLevel: "file-managed"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Plans[0].Action != "not-detected" {
		t.Fatalf("action = %q, want not-detected", report.Plans[0].Action)
	}
}

func testBinary(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "trmm-mcp")
	if err := os.WriteFile(path, []byte("test executable"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestIntegratedPlansCarryPermissionForEveryApplyAdapter(t *testing.T) {
	binary := testBinary(t)
	dir := t.TempDir()
	clientsToPlan := []clients.Client{
		{ID: "claude-code", Name: "Claude Code", Detected: true, Executable: "claude.exe", SupportLevel: "cli-managed", Version: "2.1.332", VersionStatus: "supported", ConfigPaths: []string{filepath.Join(dir, "claude.json")}},
		{ID: "codex-cli", Name: "Codex CLI", Detected: true, Executable: "codex.exe", SupportLevel: "cli-managed", Version: "0.146.1", VersionStatus: "supported", ConfigPaths: []string{filepath.Join(dir, "config.toml")}},
		{ID: "gemini-cli", Name: "Gemini CLI", Detected: true, Executable: "gemini.cmd", SupportLevel: "cli-managed", Version: "0.74.1", VersionStatus: "supported", ConfigPaths: []string{filepath.Join(dir, "settings.json")}},
		{ID: "opencode", Name: "OpenCode", Detected: true, Executable: "opencode.cmd", SupportLevel: "cli-managed", Version: "2.6.4", VersionStatus: "supported", ConfigPaths: []string{filepath.Join(dir, "opencode.json")}},
		{ID: "claude-desktop", Name: "Claude Desktop", Detected: true, SupportLevel: "file-managed", ConfigPaths: []string{filepath.Join(dir, "desktop.json")}},
		{ID: "cursor", Name: "Cursor", Detected: true, SupportLevel: "file-managed", ConfigPaths: []string{filepath.Join(dir, "cursor.json")}},
		{ID: "windsurf", Name: "Windsurf", Detected: true, SupportLevel: "file-managed", ConfigPaths: []string{filepath.Join(dir, "windsurf.json")}},
	}
	for _, permission := range []string{"read-only", "write-enabled"} {
		report, err := Build(Request{BinaryPath: binary, ConfigPath: filepath.Join(dir, "trmm-mcp.toml"), Mode: "integrated", Permission: permission, Clients: clientsToPlan})
		if err != nil {
			t.Fatal(err)
		}
		if report.PermissionMode != permission {
			t.Fatalf("permission mode=%q want %q", report.PermissionMode, permission)
		}
		wantValue := "false"
		if permission == "write-enabled" {
			wantValue = "true"
		}
		for _, item := range report.Plans {
			if item.Action != "would-register" {
				t.Errorf("%s action=%q", item.ClientID, item.Action)
				continue
			}
			if item.Environment["TRMM_ALLOW_WRITE"] != wantValue {
				t.Errorf("%s env=%v", item.ClientID, item.Environment)
			}
			if item.ClientID == "claude-code" || item.ClientID == "codex-cli" || item.ClientID == "gemini-cli" || item.ClientID == "opencode" {
				joined := strings.Join(item.Arguments, " ")
				if !strings.Contains(joined, "TRMM_ALLOW_WRITE="+wantValue) {
					t.Errorf("%s CLI args lack permission env: %v", item.ClientID, item.Arguments)
				}
			} else {
				servers := item.ConfigSnippet["mcpServers"].(map[string]any)
				entry := servers["trmm-mcp"].(map[string]any)
				env := entry["env"].(map[string]string)
				if env["TRMM_ALLOW_WRITE"] != wantValue {
					t.Errorf("%s config env=%v", item.ClientID, env)
				}
			}
		}
	}
}

func TestIntegratedPlanDefaultsToReadOnlyAndStandaloneRejectsPermission(t *testing.T) {
	binary := testBinary(t)
	report, err := Build(Request{BinaryPath: binary, Mode: "integrated", ConfigPath: filepath.Join(t.TempDir(), "trmm.toml")})
	if err != nil {
		t.Fatal(err)
	}
	if report.PermissionMode != "read-only" {
		t.Fatalf("default permission=%q", report.PermissionMode)
	}
	if _, err := Build(Request{BinaryPath: binary, Mode: "standalone", Permission: "write-enabled"}); err == nil {
		t.Fatal("standalone must reject Tactical permission setting")
	}
}

func TestBuildPlanKeepsUnverifiedCLIAtDetectionOnly(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "trmm-mcp")
	if err := os.WriteFile(binary, []byte("binary"), 0o700); err != nil {
		t.Fatal(err)
	}
	report, err := Build(Request{BinaryPath: binary, Clients: []clients.Client{{ID: "codex-cli", Name: "Codex CLI", Detected: true, SupportLevel: "cli-managed", Executable: "/usr/bin/codex", Version: "0.147.0", VersionStatus: "unsupported", Notes: []string{"outside tested range"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Plans) != 1 || report.Plans[0].Action != "detection-only" || report.Plans[0].ConflictCheck != "not-run" {
		t.Fatalf("unverified CLI received an apply plan: %#v", report.Plans)
	}
}

func TestBuildOpenCodeJSONCPlanUsesCommentPreservingAdapter(t *testing.T) {
	binary := testBinary(t)
	config := filepath.Join(t.TempDir(), "opencode.jsonc")
	if err := os.WriteFile(config, []byte("{\n // retain me\n \"mcp\": {\"servers\": {},},\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := Build(Request{BinaryPath: binary, Clients: []clients.Client{{ID: "opencode", Name: "OpenCode", Detected: true, SupportLevel: "cli-managed", ConfigPaths: []string{config}, ExistingConfigPaths: []string{config}}}})
	if err != nil {
		t.Fatal(err)
	}
	item := report.Plans[0]
	if item.Method != "jsonc-file" || item.ConfigPath != config || item.Action != "would-register" || item.ConflictCheck != "performed" {
		t.Fatalf("unexpected OpenCode JSONC plan: %#v", item)
	}
	entry := item.ConfigSnippet["mcp"].(map[string]any)["servers"].(map[string]any)["trmm-mcp"].(map[string]any)
	if entry["type"] != "local" {
		t.Fatalf("wrong OpenCode entry: %#v", entry)
	}
}
