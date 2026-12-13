package configedit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInspectMissingAndExistingRegistrations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp.json")
	missing := Inspect(path, "trmm-mcp", "C:/tools/trmm-mcp.exe", []string{"-standalone"})
	if missing.Status != "not-present" || missing.ConflictCheck != "performed" {
		t.Fatalf("missing inspection = %#v", missing)
	}
	data := "{\"theme\":\"dark\",\"mcpServers\":{\"other\":{\"command\":\"other\",\"args\":[]},\"trmm-mcp\":{\"command\":\"C:/tools/trmm-mcp.exe\",\"args\":[\"-standalone\"]}}}"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	same := Inspect(path, "trmm-mcp", "C:/tools/trmm-mcp.exe", []string{"-standalone"})
	if same.Status != "already-managed" {
		t.Fatalf("same registration = %#v", same)
	}
	conflict := Inspect(path, "trmm-mcp", "C:/other.exe", []string{"-standalone"})
	if conflict.Status != "conflict" {
		t.Fatalf("different registration = %#v", conflict)
	}
}

func TestInspectAcceptsClaudeCodeCLIStdioShape(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")
	data := `{"mcpServers":{"trmm-mcp":{"type":"stdio","command":"C:/tools/trmm-mcp.exe","args":["-standalone"],"env":{}}}}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got := Inspect(path, "trmm-mcp", "C:/tools/trmm-mcp.exe", []string{"-standalone"})
	if got.Status != "already-managed" {
		t.Fatalf("Claude Code's empty-env stdio entry should be idempotent: %#v", got)
	}
}

func TestInspectTreatsExtraRegistrationFieldsAsConflict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp.json")
	data := `{"mcpServers":{"trmm-mcp":{"command":"C:/tools/trmm-mcp.exe","args":["-standalone"],"env":{"TOKEN":"secret"}}}}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got := Inspect(path, "trmm-mcp", "C:/tools/trmm-mcp.exe", []string{"-standalone"})
	if got.Status != "conflict" {
		t.Fatalf("entry with an environment map must not be considered identical: %#v", got)
	}
}

func TestInspectRejectsMalformedAndDuplicateJSON(t *testing.T) {
	for _, input := range []string{
		"{\"mcpServers\":",
		"{\"mcpServers\":{},\"mcpServers\":{}}",
		"{\"mcpServers\":{\"x\":{\"command\":\"a\",\"command\":\"b\"}}}",
		"[]",
		"{\"mcpServers\":[]}",
	} {
		path := filepath.Join(t.TempDir(), "mcp.json")
		if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
			t.Fatal(err)
		}
		got := Inspect(path, "trmm-mcp", "binary", nil)
		if got.Status != "invalid-config" || got.ConflictCheck != "failed" {
			t.Errorf("input %q was not rejected: %#v", input, got)
		}
	}
}

func TestInspectDoesNotModifyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp.json")
	original := "{\n  \"mcpServers\": {}\n}\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = Inspect(path, "trmm-mcp", "binary", []string{"-standalone"})
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatal("inspection modified configuration bytes")
	}
}
