//go:build windows

package configedit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUndoAcceptsBackupPathWithDifferentWindowsCase(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "mcp.json")
	backup := filepath.Join(dir, "transaction.json")
	binary := filepath.Join(dir, "trmm-mcp.exe")
	if err := os.WriteFile(binary, []byte("test executable"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(config, backup, "trmm-mcp", binary, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Undo(strings.ToUpper(backup)); err != nil {
		t.Fatalf("undo rejected equivalent Windows backup path casing: %v", err)
	}
	if _, err := os.Stat(config); !os.IsNotExist(err) {
		t.Fatalf("undo did not remove newly created config: %v", err)
	}
}
