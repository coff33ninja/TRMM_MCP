package cliadapter

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type fakeRunner struct {
	calls         [][]string
	versionOutput []byte
	run           func(executable string, args []string) error
}

func (f *fakeRunner) Run(_ context.Context, executable string, args ...string) ([]byte, []byte, error) {
	f.calls = append(f.calls, append([]string{executable}, args...))
	if len(args) == 1 && args[0] == "--version" {
		if len(f.versionOutput) > 0 {
			return f.versionOutput, nil, nil
		}
		return []byte("Claude Code 2.1.332\ncodex-cli 0.146.1"), nil, nil
	}
	if f.run != nil {
		if err := f.run(executable, args); err != nil {
			return nil, []byte(err.Error()), err
		}
	}
	return []byte("ok"), nil, nil
}

func fixture(t *testing.T) (string, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	cli := filepath.Join(dir, "client.exe")
	binary := filepath.Join(dir, "trmm-mcp.exe")
	config := filepath.Join(dir, "profile", "config.toml")
	backup := filepath.Join(dir, "state", "transaction.json")
	for _, p := range []string{cli, binary} {
		if err := os.WriteFile(p, []byte("binary"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(config), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("model = \"test\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return cli, binary, config, backup
}

func TestBuildAddArgs(t *testing.T) {
	binary, err := filepath.Abs(filepath.Join("Tools", "trmm-mcp.exe"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		id   string
		want []string
	}{
		{"claude-code", []string{"mcp", "add", "--transport", "stdio", "--scope", "user", "trmm-mcp", "--", binary, "-standalone"}},
		{"codex-cli", []string{"mcp", "add", "trmm-mcp", "--", binary, "-standalone"}},
	}
	for _, tt := range tests {
		got, err := BuildAddArgs(tt.id, "trmm-mcp", binary, []string{"-standalone"})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Fatalf("%s args = %#v, want %#v", tt.id, got, tt.want)
		}
	}
	if _, err := BuildAddArgs("unknown", "trmm-mcp", binary, nil); err == nil {
		t.Fatal("unknown adapter should be rejected")
	}
}
func TestApplyAndUndoRestoresExactBytes(t *testing.T) {
	cli, binary, config, backup := fixture(t)
	before, _ := os.ReadFile(config)
	runner := &fakeRunner{run: func(_ string, _ []string) error {
		return os.WriteFile(config, []byte("model = \"test\"\n\n[mcp_servers.trmm-mcp]\ncommand = \"C:/tools/trmm-mcp.exe\"\nargs = [\"-standalone\"]\n"), 0o600)
	}}
	result, err := Apply(context.Background(), runner, "codex-cli", cli, config, backup, "trmm-mcp", binary, []string{"-standalone"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "applied" || len(runner.calls) != 2 || runner.calls[0][1] != "--version" || runner.calls[1][1] != "mcp" {
		t.Fatalf("unexpected apply result: %#v", result)
	}
	undone, err := Undo(backup)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(config)
	if undone.Status != "undone" || !reflect.DeepEqual(before, after) {
		t.Fatalf("undo did not restore exact bytes: %#v", undone)
	}
}

func TestCodexPreflightRefusesExistingDifferentRegistration(t *testing.T) {
	cli, binary, config, backup := fixture(t)
	original := "[mcp_servers.trmm-mcp]\ncommand = \"C:/other.exe\"\nargs = [\"--different\"]\n"
	if err := os.WriteFile(config, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{}
	if _, err := Apply(context.Background(), runner, "codex-cli", cli, config, backup, "trmm-mcp", binary, []string{"-standalone"}); err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("expected duplicate-name conflict, got %v", err)
	}
	if len(runner.calls) != 0 {
		t.Fatal("CLI must not be called when preflight finds a conflict")
	}
	after, _ := os.ReadFile(config)
	if string(after) != original {
		t.Fatal("conflicting configuration was modified")
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatal("no transaction backup should be created for a rejected conflict")
	}
}

func TestClaudePreflightRecognizesIdenticalRegistration(t *testing.T) {
	cli, binary, config, backup := fixture(t)
	config = filepath.Join(filepath.Dir(config), "claude.json")
	entry, err := json.Marshal(map[string]any{"mcpServers": map[string]any{"trmm-mcp": map[string]any{"command": binary, "args": []string{"-standalone"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, entry, 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{}
	result, err := Apply(context.Background(), runner, "claude-code", cli, config, backup, "trmm-mcp", binary, []string{"-standalone"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "already-managed" || len(runner.calls) != 0 {
		t.Fatalf("identical registration should be a no-op: %#v", result)
	}
}

func TestCodexPreflightTreatsExtraFieldsAsConflict(t *testing.T) {
	cli, binary, config, backup := fixture(t)
	original := `[mcp_servers.trmm-mcp]
command = "C:/tools/trmm-mcp.exe"
args = ["-standalone"]
env = { TOKEN = "secret" }
`
	if err := os.WriteFile(config, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	status, _, err := Inspect("codex-cli", config, "trmm-mcp", binary, []string{"-standalone"})
	if err != nil {
		t.Fatal(err)
	}
	if status != "conflict" {
		t.Fatalf("entry with extra environment must conflict, got %s", status)
	}
	runner := &fakeRunner{}
	if _, err := Apply(context.Background(), runner, "codex-cli", cli, config, backup, "trmm-mcp", binary, []string{"-standalone"}); err == nil {
		t.Fatal("apply should refuse an entry with additional fields")
	}
	if len(runner.calls) != 0 {
		t.Fatal("CLI must not run after a conflict")
	}
}

func TestUndoRefusesPostApplyEdits(t *testing.T) {
	cli, binary, config, backup := fixture(t)
	runner := &fakeRunner{run: func(_ string, _ []string) error {
		return os.WriteFile(config, []byte("model = \"test\"\n\n[mcp_servers.trmm-mcp]\ncommand = \"C:/tools/trmm-mcp.exe\"\nargs = [\"-standalone\"]\n"), 0o600)
	}}
	if _, err := Apply(context.Background(), runner, "codex-cli", cli, config, backup, "trmm-mcp", binary, []string{"-standalone"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("user edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Undo(backup); err == nil || !strings.Contains(err.Error(), "changed after apply") {
		t.Fatalf("expected guarded undo refusal, got %v", err)
	}
}

func TestApplyRejectsCLIThatReportsSuccessWithoutChangingConfig(t *testing.T) {
	dir := t.TempDir()
	cli := filepath.Join(dir, "client.exe")
	binary := filepath.Join(dir, "trmm-mcp.exe")
	config := filepath.Join(dir, "profile", "config.toml")
	backup := filepath.Join(dir, "state", "transaction.json")
	for _, path := range []string{cli, binary} {
		if err := os.WriteFile(path, []byte("binary"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	runner := &fakeRunner{}
	if _, err := Apply(context.Background(), runner, "codex-cli", cli, config, backup, "trmm-mcp", binary, []string{"-standalone"}); err == nil || !strings.Contains(err.Error(), "did not change the expected config") {
		t.Fatalf("expected no-change failure, got %v", err)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("recovery backup should be retained: %v", err)
	}
	if _, err := Undo(backup); err != nil {
		t.Fatalf("undo of unchanged absent config should be a safe no-op: %v", err)
	}
}

func TestApplyPreservesBackupOnCLIError(t *testing.T) {
	cli, binary, config, backup := fixture(t)
	runner := &fakeRunner{run: func(_ string, _ []string) error { return errors.New("client rejected registration") }}
	if _, err := Apply(context.Background(), runner, "codex-cli", cli, config, backup, "trmm-mcp", binary, []string{"-standalone"}); err == nil {
		t.Fatal("expected CLI error")
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("pre-change backup should remain for recovery: %v", err)
	}
}

func TestApplyRejectsExistingBackup(t *testing.T) {
	cli, binary, config, backup := fixture(t)
	if err := os.MkdirAll(filepath.Dir(backup), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backup, []byte("occupied"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), &fakeRunner{}, "codex-cli", cli, config, backup, "trmm-mcp", binary, nil); err == nil {
		t.Fatal("expected existing backup rejection")
	}
}

func TestBuildAddArgsWithPermissionForCLIAdapters(t *testing.T) {
	binary, err := filepath.Abs(filepath.Join("Tools", "trmm-mcp.exe"))
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"TRMM_ALLOW_WRITE": "false"}
	serverArgs := []string{"-config", "C:/secure/trmm-mcp.toml"}
	cases := []struct {
		id   string
		want []string
	}{
		{"claude-code", []string{"mcp", "add", "--env", "TRMM_ALLOW_WRITE=false", "--transport", "stdio", "--scope", "user", "trmm-mcp", "--", binary, "-config", "C:/secure/trmm-mcp.toml"}},
		{"codex-cli", []string{"mcp", "add", "trmm-mcp", "--env", "TRMM_ALLOW_WRITE=false", "--", binary, "-config", "C:/secure/trmm-mcp.toml"}},
	}
	for _, tc := range cases {
		got, err := BuildAddArgsWithEnv(tc.id, "trmm-mcp", binary, serverArgs, env)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s args = %#v, want %#v", tc.id, got, tc.want)
		}
	}
}

func TestCodexInspectChecksPermissionEnvironment(t *testing.T) {
	_, binary, config, _ := fixture(t)
	content := "model = \"test\"\n\n[mcp_servers.trmm-mcp]\ncommand = '" + binary + "'\nargs = [\"-config\", \"C:/secure/trmm-mcp.toml\"]\n[mcp_servers.trmm-mcp.env]\nTRMM_ALLOW_WRITE = \"false\"\n"
	if err := os.WriteFile(config, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-config", "C:/secure/trmm-mcp.toml"}
	status, _, err := InspectWithEnv("codex-cli", config, "trmm-mcp", binary, args, map[string]string{"TRMM_ALLOW_WRITE": "false"})
	if err != nil || status != "already-managed" {
		t.Fatalf("read-only registration status=%q err=%v", status, err)
	}
	status, _, err = InspectWithEnv("codex-cli", config, "trmm-mcp", binary, args, map[string]string{"TRMM_ALLOW_WRITE": "true"})
	if err != nil || status != "conflict" {
		t.Fatalf("different permission must conflict, status=%q err=%v", status, err)
	}
}

func TestApplyWithEnvPersistsPermissionForBothCLIAdapters(t *testing.T) {
	for _, id := range []string{"claude-code", "codex-cli"} {
		t.Run(id, func(t *testing.T) {
			cli, binary, config, backup := fixture(t)
			serverArgs := []string{"-config", "C:/secure/trmm-mcp.toml"}
			env := map[string]string{"TRMM_ALLOW_WRITE": "true"}
			if id == "claude-code" {
				config = filepath.Join(filepath.Dir(config), "claude.json")
				if err := os.WriteFile(config, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			runner := &fakeRunner{run: func(_ string, args []string) error {
				joined := strings.Join(args, " ")
				if !strings.Contains(joined, "TRMM_ALLOW_WRITE=true") {
					t.Fatalf("CLI arguments omitted selected permission: %v", args)
				}
				if id == "claude-code" {
					entry := map[string]any{"type": "stdio", "command": binary, "args": serverArgs, "env": env}
					payload, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"trmm-mcp": entry}})
					return os.WriteFile(config, payload, 0o600)
				}
				content := "model = \"test\"\n\n[mcp_servers.trmm-mcp]\ncommand = '" + binary + "'\nargs = [\"-config\", \"C:/secure/trmm-mcp.toml\"]\n[mcp_servers.trmm-mcp.env]\nTRMM_ALLOW_WRITE = \"true\"\n"
				return os.WriteFile(config, []byte(content), 0o600)
			}}
			result, err := ApplyWithEnv(context.Background(), runner, id, cli, config, backup, "trmm-mcp", binary, serverArgs, env)
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != "applied" {
				t.Fatalf("apply status=%q", result.Status)
			}
			status, _, err := InspectWithEnv(id, config, "trmm-mcp", binary, serverArgs, env)
			if err != nil || status != "already-managed" {
				t.Fatalf("post-apply status=%q err=%v", status, err)
			}
			if _, err := Undo(backup); err != nil {
				t.Fatalf("undo failed: %v", err)
			}
		})
	}
}

func TestApplyRejectsConcurrentUnrelatedClientEdit(t *testing.T) {
	cli, binary, config, backup := fixture(t)
	runner := &fakeRunner{run: func(_ string, _ []string) error {
		content := "model = \"changed-by-client\"\n\n[mcp_servers.trmm-mcp]\ncommand = \"C:/tools/trmm-mcp.exe\"\nargs = [\"-standalone\"]\n"
		return os.WriteFile(config, []byte(content), 0o600)
	}}
	result, err := Apply(context.Background(), runner, "codex-cli", cli, config, backup, "trmm-mcp", binary, []string{"-standalone"})
	if err == nil || !strings.Contains(err.Error(), "unrelated configuration") {
		t.Fatalf("expected unrelated concurrent edit refusal, result=%#v err=%v", result, err)
	}
	if result.Status != "recovery-required" {
		t.Fatalf("status=%q, want recovery-required", result.Status)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("recovery backup was not retained: %v", err)
	}
	if _, err := Undo(backup); err == nil || !strings.Contains(err.Error(), "invalid CLI transaction backup") {
		t.Fatalf("recovery-required transaction must not auto-rollback unrelated edits: %v", err)
	}
	current, err := os.ReadFile(config)
	if err != nil || !strings.Contains(string(current), "changed-by-client") {
		t.Fatalf("concurrent edit was not preserved: %s err=%v", current, err)
	}
}

func TestVerifyOnlyRegistrationChangedAllowsClaudeFirstRunMetadata(t *testing.T) {
	before := []byte(nil)
	after := []byte(`{"firstStartVersion":"2.1.332","machineID":"generated","migrationVersion":15,"userID":"generated","mcpServers":{"trmm-mcp":{"type":"stdio"}}}`)
	if err := verifyOnlyRegistrationChanged("claude-code", before, false, after, true, "trmm-mcp"); err != nil {
		t.Fatalf("expected documented first-run metadata to be allowed: %v", err)
	}
	withUnexpected := []byte(`{"firstStartVersion":"2.1.332","unexpected":"concurrent edit","mcpServers":{"trmm-mcp":{"type":"stdio"}}}`)
	if err := verifyOnlyRegistrationChanged("claude-code", before, false, withUnexpected, true, "trmm-mcp"); err == nil {
		t.Fatal("unexpected extra field should be treated as an unrelated concurrent change")
	}
}

func TestApplyRefusesUnverifiedCLIVersionBeforeWriting(t *testing.T) {
	cli, binary, config, backup := fixture(t)
	original, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{versionOutput: []byte("codex-cli 0.147.0")}
	if _, err := Apply(context.Background(), runner, "codex-cli", cli, config, backup, "trmm-mcp", binary, []string{"-standalone"}); err == nil || !strings.Contains(err.Error(), "outside the tested compatibility range") {
		t.Fatalf("expected unsupported-version refusal, got %v", err)
	}
	if len(runner.calls) != 1 || runner.calls[0][1] != "--version" {
		t.Fatalf("unexpected CLI calls: %#v", runner.calls)
	}
	current, err := os.ReadFile(config)
	if err != nil || !reflect.DeepEqual(current, original) {
		t.Fatalf("config changed for unsupported CLI version: %s err=%v", current, err)
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatalf("unsupported version must not create transaction backup: %v", err)
	}
}
