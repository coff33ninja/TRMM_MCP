//go:build windows

package configedit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceFileCASPreservesConcurrentVersion(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config.json")
	source := filepath.Join(dir, "staged.json")
	concurrent := []byte("{\"user\":\"newer\"}")
	if err := os.WriteFile(target, concurrent, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("{\"managed\":true}"), 0o600); err != nil {
		t.Fatal(err)
	}

	conflict, err := replaceFileCAS(source, target, true, []byte("{\"user\":\"older\"}"))
	if err == nil || !strings.Contains(err.Error(), "concurrent configuration change") {
		t.Fatalf("expected concurrent-change error, got conflict=%q err=%v", conflict, err)
	}
	if conflict == "" {
		t.Fatal("concurrent version was not retained")
	}
	got, readErr := os.ReadFile(conflict)
	if readErr != nil {
		t.Fatalf("read preserved concurrent version: %v", readErr)
	}
	if string(got) != string(concurrent) {
		t.Fatalf("preserved bytes = %q, want %q", got, concurrent)
	}
	updated, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(updated) != "{\"managed\":true}" {
		t.Fatalf("destination was not atomically updated: %q", updated)
	}
}

func TestReplaceFileCASDoesNotCreateOverExistingTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config.json")
	source := filepath.Join(dir, "staged.json")
	if err := os.WriteFile(target, []byte("external"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("ours"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := replaceFileCAS(source, target, false, nil); err == nil {
		t.Fatal("expected no-replace operation to reject an existing target")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "external" {
		t.Fatalf("existing target was overwritten: %q", got)
	}
}
