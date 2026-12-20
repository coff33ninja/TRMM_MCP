package cliadapter

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRealCLIApplyUndoInDisposableProfiles(t *testing.T) {
	cases := []struct {
		id, cliEnv, homeEnv, configName string
	}{
		{"claude-code", "TRMM_TEST_CLAUDE_PATH", "CLAUDE_CONFIG_DIR", ".claude.json"},
		{"codex-cli", "TRMM_TEST_CODEX_PATH", "CODEX_HOME", "config.toml"},
		{"gemini-cli", "TRMM_TEST_GEMINI_PATH", "GEMINI_CLI_HOME", filepath.Join(".gemini", "settings.json")},
		{"opencode", "TRMM_TEST_OPENCODE_PATH", "OPENCODE_CONFIG_DIR", "opencode.json"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			cliPath := os.Getenv(tc.cliEnv)
			if cliPath == "" {
				t.Skipf("set %s to run the real-client disposable-profile test", tc.cliEnv)
			}
			profile := t.TempDir()
			t.Setenv(tc.homeEnv, profile)
			configPath := filepath.Join(profile, tc.configName)
			backupPath := filepath.Join(t.TempDir(), "transaction.json")
			binary, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			name := "trmm-mcp-integration-test"
			permissionEnv := map[string]string{"TRMM_ALLOW_WRITE": "false"}
			result, err := ApplyWithEnv(context.Background(), ExecRunner{}, tc.id, cliPath, configPath, backupPath, name, binary, []string{"-test.run=^$"}, permissionEnv)
			if err != nil {
				t.Fatalf("real CLI apply failed: %#v: %v", result, err)
			}
			status, reason, err := InspectWithEnv(tc.id, configPath, name, binary, []string{"-test.run=^$"}, permissionEnv)
			if err != nil || status != "already-managed" {
				t.Fatalf("real CLI did not persist the expected registration: status=%q reason=%q err=%v", status, reason, err)
			}
			if _, err := Undo(backupPath); err != nil {
				t.Fatalf("undo failed: %v", err)
			}
			if _, err := os.Stat(configPath); !os.IsNotExist(err) {
				t.Fatalf("undo should restore the originally missing config, stat err=%v", err)
			}
		})
	}
}
