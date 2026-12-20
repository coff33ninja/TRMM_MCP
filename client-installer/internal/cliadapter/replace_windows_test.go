//go:build windows

package cliadapter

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
	if err := os.WriteFile(path, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(icacls, path, "/inheritance:r", "/grant:r", account+":(R,W)").CombinedOutput(); err != nil {
		t.Skipf("cannot apply test DACL: %v: %s", err, output)
	}
	if err := atomicReplace(path, []byte("after"), 0o600); err != nil {
		t.Fatal(err)
	}
	after, err := exec.Command(icacls, path).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(string(after)), strings.ToLower(account)) {
		t.Fatalf("replacement lost explicit account ACE: %s", after)
	}
}
