//go:build windows

package configedit

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestAtomicReplacePreservesCustomDACL(t *testing.T) {
	icacls, err := exec.LookPath("icacls.exe")
	if err != nil {
		t.Skip("icacls.exe is unavailable")
	}
	whoami, err := exec.Command("whoami.exe").Output()
	if err != nil {
		t.Skipf("cannot resolve current Windows account: %v", err)
	}
	account := strings.TrimSpace(string(whoami))
	path := t.TempDir() + `\protected-config.json`
	if err := os.WriteFile(path, []byte(`{"before":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(icacls, path, "/inheritance:r", "/grant:r", account+":(R,W)").CombinedOutput(); err != nil {
		t.Skipf("cannot apply test DACL: %v: %s", err, output)
	}
	before, err := exec.Command(icacls, path).CombinedOutput()
	if err != nil || !strings.Contains(strings.ToLower(string(before)), strings.ToLower(account)) {
		t.Fatalf("custom DACL was not established: %v: %s", err, before)
	}
	if err := atomicReplaceSnapshot(path, []byte(`{"after":true}`), 0o600, true, []byte(`{"before":true}`)); err != nil {
		t.Fatal(err)
	}
	after, err := exec.Command(icacls, path).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(string(after)), strings.ToLower(account)) {
		t.Fatalf("replacement lost the explicit account ACE; before=%s after=%s", before, after)
	}
}
