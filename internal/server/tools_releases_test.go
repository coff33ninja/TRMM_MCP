package server

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/coff33ninja/trmm-mcp/internal/releases"
)

func TestSelectLatestReleaseBySemVer(t *testing.T) {
	rs := []releases.Release{
		{TagName: "v0.1.0-rc.2.dev.9.1", Prerelease: true},
		{TagName: "v0.1.0-rc.2.dev.10.1", Prerelease: true},
		{TagName: "v0.1.0-rc.2.dev.99.1", Prerelease: true, Draft: true},
		{TagName: "v0.1.0", Prerelease: false},
	}
	if got := selectLatestRelease(rs, "prerelease"); got == nil || got.TagName != "v0.1.0-rc.2.dev.10.1" {
		t.Fatalf("latest prerelease = %#v, want v0.1.0-rc.2.dev.10.1", got)
	}
	if got := selectLatestRelease(rs, "stable"); got == nil || got.TagName != "v0.1.0" {
		t.Fatalf("latest stable = %#v, want v0.1.0", got)
	}
}

func TestResolveUpdaterHelperRequiresAbsoluteRegularFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trmm-mcp-update")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if ok, available := resolveUpdaterHelper(path, runtime.GOOS); available || ok != "" {
		t.Fatalf("missing helper should not be available: path=%q available=%v", ok, available)
	}
	if err := os.WriteFile(path, []byte("helper"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if got, available := resolveUpdaterHelper(path, runtime.GOOS); available || got != "" {
			t.Fatalf("non-executable helper should not be available: path=%q available=%v", got, available)
		}
		if err := os.Chmod(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	got, available := resolveUpdaterHelper(path, runtime.GOOS)
	if !available || got != path {
		t.Fatalf("valid companion helper not detected: path=%q available=%v", got, available)
	}
	if got, available := resolveUpdaterHelper("relative-helper", runtime.GOOS); available || got != "" {
		t.Fatalf("relative helper path must be rejected: path=%q available=%v", got, available)
	}
}
