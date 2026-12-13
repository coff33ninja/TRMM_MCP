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
	calls [][]string
	run   func(executable string, args []string) error
}

func (f *fakeRunner) Run(_ context.Context, executable string, args ...string) ([]byte, []byte, error) {
	f.calls = append(f.calls, append([]string{executable}, args...))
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
		return os.WriteFile(config, []byte("[mcp_servers.trmm-mcp]\ncommand = \"C:/tools/trmm-mcp.exe\"\nargs = [\"-standalone\"]\n"), 0o600)
	}}
	result, err := Apply(context.Background(), runner, "codex-cli", cli, config, backup, "trmm-mcp", binary, []string{"-standalone"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "applied" || len(runner.calls) != 1 {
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
		return os.WriteFile(config, []byte("[mcp_servers.trmm-mcp]\ncommand = \"C:/tools/trmm-mcp.exe\"\nargs = [\"-standalone\"]\n"), 0o600)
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
