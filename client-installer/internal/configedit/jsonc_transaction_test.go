package configedit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyOpenCodeJSONCPreservesCommentsAndUndoRestoresExactBytes(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "opencode.jsonc")
	backup := filepath.Join(dir, "backup.json")
	binary := filepath.Join(dir, "trmm-mcp.exe")
	original := []byte("{\n  // top-level comment\n  \"theme\": \"dark\",\n  \"mcp\": {\n    // keep OpenCode comment\n    \"servers\": {\n      \"other\": {\"type\":\"local\",\"command\":[\"other\"]},\n    },\n  },\n}\n")
	if err := os.WriteFile(config, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("test executable"), 0o700); err != nil {
		t.Fatal(err)
	}
	result, err := ApplyJSONC(config, backup, "trmm-mcp", binary, []string{"-standalone"}, nil, "opencode")
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "applied" {
		t.Fatalf("status=%s", result.Status)
	}
	updated, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	for _, comment := range []string{"// top-level comment", "// keep OpenCode comment"} {
		if !strings.Contains(string(updated), comment) {
			t.Fatalf("comment lost: %s", comment)
		}
	}
	inspection := InspectJSONC(config, "trmm-mcp", binary, []string{"-standalone"}, nil, "opencode")
	if inspection.Status != "already-managed" {
		t.Fatalf("inspection=%+v", inspection)
	}
	if _, err := Undo(backup); err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if string(restored) != string(original) {
		t.Fatal("undo did not restore exact original JSONC bytes")
	}
}

func TestApplyVSCodeJSONCRejectsConflictsWithoutChangingFile(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "settings.json")
	backup := filepath.Join(dir, "backup.json")
	binary := filepath.Join(dir, "trmm-mcp.exe")
	original := []byte("{\n // VS Code setting\n \"mcp\": {\"servers\": {\"trmm-mcp\": {\"type\":\"stdio\",\"command\":\"other\",\"args\":[]}}}\n}\n")
	_ = os.WriteFile(config, original, 0o600)
	_ = os.WriteFile(binary, []byte("test"), 0o700)
	if _, err := ApplyJSONC(config, backup, "trmm-mcp", binary, []string{"-standalone"}, nil, "vscode"); err == nil {
		t.Fatal("expected server-name conflict")
	}
	after, _ := os.ReadFile(config)
	if string(after) != string(original) {
		t.Fatal("conflicting file was modified")
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatal("backup should not be created for a rejected conflict")
	}
}

func TestApplyVSCodeJSONCAddsRegistrationAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "settings.json")
	backup := filepath.Join(dir, "backup.json")
	binary := filepath.Join(dir, "trmm-mcp.exe")
	original := []byte("{\n // keep existing user setting\n \"editor.fontSize\": 14,\n}\n")
	_ = os.WriteFile(config, original, 0o600)
	_ = os.WriteFile(binary, []byte("test"), 0o700)
	result, err := ApplyJSONC(config, backup, "trmm-mcp", binary, []string{"-standalone"}, nil, "vscode")
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "applied" {
		t.Fatalf("status=%s", result.Status)
	}
	data, _ := os.ReadFile(config)
	if !strings.Contains(string(data), "// keep existing user setting") {
		t.Fatal("comment was removed")
	}
	again, err := ApplyJSONC(config, filepath.Join(dir, "second.json"), "trmm-mcp", binary, []string{"-standalone"}, nil, "vscode")
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != "already-managed" {
		t.Fatalf("status=%s", again.Status)
	}
}
