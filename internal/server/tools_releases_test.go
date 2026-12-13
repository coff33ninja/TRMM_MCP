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

func TestResolveExecutableRequiresAbsoluteRegularExecutable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trmm-mcp")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if got, available := resolveExecutable(path, runtime.GOOS); available || got != "" {
		t.Fatalf("missing executable should not be available: path=%q available=%v", got, available)
	}
	if err := os.WriteFile(path, []byte("binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if got, available := resolveExecutable(path, runtime.GOOS); available || got != "" {
			t.Fatalf("non-executable file should not be available: path=%q available=%v", got, available)
		}
		if err := os.Chmod(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	got, available := resolveExecutable(path, runtime.GOOS)
	if !available || got != path {
		t.Fatalf("valid executable not detected: path=%q available=%v", got, available)
	}
	if got, available := resolveExecutable("relative-executable", runtime.GOOS); available || got != "" {
		t.Fatalf("relative executable path must be rejected: path=%q available=%v", got, available)
	}
}
