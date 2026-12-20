package configedit

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyAndUndoRestoresExactOriginalBytes(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "mcp.json")
	backup := filepath.Join(dir, "transaction.json")
	binary := testExecutable(t)
	original := "{\n  \"theme\": \"dark\",\n  \"mcpServers\": {\n    \"other\": {\"command\": \"other\", \"args\": []}\n  }\n}\n"
	if err := os.WriteFile(config, []byte(original), 0o640); err != nil {
		t.Fatal(err)
	}
	result, err := Apply(config, backup, "trmm-mcp", binary, []string{"-standalone"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "applied" {
		t.Fatalf("apply status = %q", result.Status)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("transaction backup missing: %v", err)
	}
	updated, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(updated, &root); err != nil {
		t.Fatalf("applied config invalid JSON: %v", err)
	}
	servers := root["mcpServers"].(map[string]any)
	if servers["other"] == nil || servers["trmm-mcp"] == nil {
		t.Fatalf("existing entries not preserved: %#v", servers)
	}
	undo, err := Undo(backup)
	if err != nil {
		t.Fatal(err)
	}
	if undo.Status != "undone" {
		t.Fatalf("undo status = %q", undo.Status)
	}
	restored, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if string(restored) != original {
		t.Fatal("undo did not restore exact original bytes")
	}
}

func TestApplyAndUndoMissingConfig(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "new-config", "new-mcp.json")
	backup := filepath.Join(dir, "transactions", "transaction.json")
	if _, err := Apply(config, backup, "trmm-mcp", testExecutable(t), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(config); err != nil {
		t.Fatal(err)
	}
	if _, err := Undo(backup); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(config); !os.IsNotExist(err) {
		t.Fatalf("undo should remove newly created config, stat err=%v", err)
	}
}

func TestUndoRefusesToOverwriteSubsequentUserChanges(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "mcp.json")
	backup := filepath.Join(dir, "transaction.json")
	if err := os.WriteFile(config, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(config, backup, "trmm-mcp", testExecutable(t), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte(`{"mcpServers":{},"user_edit":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Undo(backup); err == nil || !strings.Contains(err.Error(), "refusing to overwrite user changes") {
		t.Fatalf("undo should refuse changed config, got %v", err)
	}
}

func TestApplyRefusesExistingNameAndBackupCollision(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "mcp.json")
	backup := filepath.Join(dir, "transaction.json")
	if err := os.WriteFile(config, []byte(`{"mcpServers":{"trmm-mcp":{"command":"other","args":[]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(config, backup, "trmm-mcp", testExecutable(t), nil); err == nil {
		t.Fatal("expected name collision refusal")
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatal("backup should not be created on conflict")
	}
	if err := os.WriteFile(config, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backup, []byte("occupied"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(config, backup, "trmm-mcp", testExecutable(t), nil); err == nil {
		t.Fatal("expected backup collision refusal")
	}
}

func testExecutable(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "trmm-mcp")
	if err := os.WriteFile(path, []byte("test executable"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestApplyIsIdempotentForIdenticalRegistration(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "mcp.json")
	backup := filepath.Join(dir, "transaction.json")
	binary := testExecutable(t)
	if _, err := Apply(config, backup, "trmm-mcp", binary, []string{"-standalone"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	secondBackup := filepath.Join(dir, "second-transaction.json")
	result, err := Apply(config, secondBackup, "trmm-mcp", binary, []string{"-standalone"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "already-managed" {
		t.Fatalf("second apply status = %q", result.Status)
	}
	after, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("idempotent apply changed config bytes")
	}
	if _, err := os.Stat(secondBackup); !os.IsNotExist(err) {
		t.Fatal("idempotent apply should not create another backup")
	}
}

func TestVerifyUnchangedRejectsConcurrentEditsAndNewFiles(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "existing.json")
	original := []byte("{\"mcpServers\":{}}")
	if err := os.WriteFile(existing, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyUnchanged(existing, true, original); err != nil {
		t.Fatalf("unchanged config rejected: %v", err)
	}
	if err := os.WriteFile(existing, []byte("{\"mcpServers\":{},\"external\":true}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyUnchanged(existing, true, original); err == nil {
		t.Fatal("concurrent edit should be detected")
	}
	missing := filepath.Join(dir, "new.json")
	if err := verifyUnchanged(missing, false, nil); err != nil {
		t.Fatalf("missing config rejected: %v", err)
	}
	if err := os.WriteFile(missing, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyUnchanged(missing, false, nil); err == nil {
		t.Fatal("newly appeared config should be detected")
	}
}

func TestApplyWithEnvWritesExplicitPermissionAndUndoRestores(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "mcp.json")
	backup := filepath.Join(dir, "permission-transaction.json")
	binary := testExecutable(t)
	env := map[string]string{"TRMM_ALLOW_WRITE": "false"}
	result, err := ApplyWithEnv(config, backup, "trmm-mcp", binary, []string{"-config", "C:/secure/trmm-mcp.toml"}, env)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "applied" {
		t.Fatalf("status=%q", result.Status)
	}
	inspection := InspectWithEnv(config, "trmm-mcp", binary, []string{"-config", "C:/secure/trmm-mcp.toml"}, env)
	if inspection.Status != "already-managed" {
		t.Fatalf("permission registration not recognized: %#v", inspection)
	}
	other := InspectWithEnv(config, "trmm-mcp", binary, []string{"-config", "C:/secure/trmm-mcp.toml"}, map[string]string{"TRMM_ALLOW_WRITE": "true"})
	if other.Status != "conflict" {
		t.Fatalf("permission mismatch must not be treated as identical: %#v", other)
	}
	if _, err := Undo(backup); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(config); !os.IsNotExist(err) {
		t.Fatalf("undo should remove newly created config, stat err=%v", err)
	}
}

func TestAtomicReplaceCheckedPreservesLastMomentConcurrentEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp.json")
	original := []byte(`{"mcpServers":{}}`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	err := atomicReplaceChecked(path, []byte(`{"mcpServers":{"trmm-mcp":{}}}`), 0o600, func() error {
		if err := os.WriteFile(path, []byte(`{"external":true}`), 0o600); err != nil {
			return err
		}
		return verifyUnchanged(path, true, original)
	})
	if err == nil || !strings.Contains(err.Error(), "changed before atomic replacement") {
		t.Fatalf("expected final concurrency check failure, got %v", err)
	}
	current, readErr := os.ReadFile(path)
	if readErr != nil || string(current) != `{"external":true}` {
		t.Fatalf("concurrent edit was overwritten: %s err=%v", current, readErr)
	}
}

func TestApplyAndUndoPreservesUTF8BOM(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "client.json")
	backup := filepath.Join(dir, "backup.json")
	binary := testExecutable(t)
	original := append([]byte{0xef, 0xbb, 0xbf}, []byte("{\n  \"other\": 1\n}\n")...)
	if err := os.WriteFile(config, original, 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := Apply(config, backup, "trmm-mcp", binary, []string{"-standalone"})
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
	if !bytes.HasPrefix(updated, []byte{0xef, 0xbb, 0xbf}) {
		t.Fatal("apply removed UTF-8 BOM")
	}
	if _, err := Undo(backup); err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored, original) {
		t.Fatal("undo did not restore exact BOM-prefixed original")
	}
}
