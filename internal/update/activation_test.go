package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeActivationFixture(t *testing.T, dir string) (StageResult, string) {
	t.Helper()
	stageDir := filepath.Join(dir, "stage")
	if err := os.Mkdir(stageDir, 0o700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(stageDir, "trmm-mcp.exe")
	payload := []byte("verified test executable")
	if err := os.WriteFile(binary, payload, 0o700); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	identity := "https://github.com/coff33ninja/TRMM_MCP/.github/workflows/ci.yml@refs/heads/main"
	result := StageResult{
		SchemaVersion: 1, Status: "staged-not-installed", StagingDir: stageDir,
		BinaryPath: binary, ManifestPath: filepath.Join(stageDir, "release-manifest.json"),
		BundlePath: filepath.Join(stageDir, "release-manifest.sigstore.json"),
		Version:    "0.2.0", Channel: "stable", Tag: "v0.2.0",
		Commit: "0123456789012345678901234567890123456789",
		OS:     "windows", Arch: "amd64", ArtifactName: "trmm-mcp_0.2.0_windows_amd64.exe",
		SignerIdentity: identity, SHA256: hex.EncodeToString(sum[:]),
		Size: int64(len(payload)), StagedAt: time.Now().UTC(),
	}
	manifest := map[string]any{
		"schema_version": 1, "project": "agent-systems-bridge", "component": "core-mcp",
		"version": "0.2.0", "channel": "stable", "tag": "v0.2.0",
		"commit": result.Commit, "published_at": time.Now().UTC(),
		"source":        "https://github.com/coff33ninja/TRMM_MCP",
		"release_url":   "https://github.com/coff33ninja/TRMM_MCP/releases/tag/v0.2.0",
		"changelog_url": "https://github.com/coff33ninja/TRMM_MCP/blob/main/CHANGELOG.md",
		"assets": []map[string]any{{
			"name": result.ArtifactName, "format": "exe", "os": "windows", "arch": "amd64",
			"url":  "https://github.com/coff33ninja/TRMM_MCP/releases/download/v0.2.0/" + result.ArtifactName,
			"size": result.Size, "sha256": result.SHA256,
		}},
	}
	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(result.ManifestPath, manifestBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(result.BundlePath, []byte("test signature bundle"), 0o600); err != nil {
		t.Fatal(err)
	}
	meta, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stageDir, "staged-update.json"), meta, 0o600); err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(dir, "installed", "trmm-mcp.exe")
	if err := os.MkdirAll(filepath.Dir(current), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(current, []byte("current executable"), 0o700); err != nil {
		t.Fatal(err)
	}
	return result, current
}

func TestValidateActivationAcceptsVerifiedPortableWindowsStage(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows portable activation policy")
	}
	dir := t.TempDir()
	_, current := writeActivationFixture(t, dir)
	if _, err := validateActivation(ActivationRequest{InstallPath: current, StageDir: filepath.Join(dir, "stage"), Approved: true, Verifier: verifierStub{identity: "https://github.com/coff33ninja/TRMM_MCP/.github/workflows/ci.yml@refs/heads/main"}, ManagedInstallCheck: func(string) (bool, error) { return false, nil }}); err != nil {
		t.Fatalf("valid staged update rejected: %v", err)
	}
}

func TestValidateActivationRejectsMissingApproval(t *testing.T) {
	dir := t.TempDir()
	_, current := writeActivationFixture(t, dir)
	_, err := validateActivation(ActivationRequest{InstallPath: current, StageDir: filepath.Join(dir, "stage")})
	if err == nil {
		t.Fatal("expected non-Windows host policy or missing approval to reject activation")
	}
}

func TestValidateActivationRejectsModifiedStagedBinary(t *testing.T) {
	dir := t.TempDir()
	_, current := writeActivationFixture(t, dir)
	binary := filepath.Join(dir, "stage", "trmm-mcp.exe")
	if err := os.WriteFile(binary, []byte("tampered"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := validateActivation(ActivationRequest{InstallPath: current, StageDir: filepath.Join(dir, "stage"), Approved: true, Verifier: verifierStub{identity: "https://github.com/coff33ninja/TRMM_MCP/.github/workflows/ci.yml@refs/heads/main"}, ManagedInstallCheck: func(string) (bool, error) { return false, nil }})
	if err == nil {
		t.Fatal("tampered staged binary must be rejected")
	}
}

func TestValidateActivationRejectsSymlinkedInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may require elevated privileges")
	}
	dir := t.TempDir()
	_, _ = writeActivationFixture(t, dir)
	target := filepath.Join(dir, "real.exe")
	if err := os.WriteFile(target, []byte("real"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "linked.exe")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	_, err := validateActivation(ActivationRequest{InstallPath: link, StageDir: filepath.Join(dir, "stage"), Approved: true, Verifier: verifierStub{identity: "https://github.com/coff33ninja/TRMM_MCP/.github/workflows/ci.yml@refs/heads/main"}, ManagedInstallCheck: func(string) (bool, error) { return false, nil }})
	if err == nil {
		t.Fatal("symlinked installation target must be rejected")
	}
}

func TestActivatePortableReplacesAndKeepsRollback(t *testing.T) {
	dir := t.TempDir()
	stage, current := writeActivationFixture(t, dir)
	installChecks := 0
	runVersion := func(_ context.Context, path string) ([]byte, error) {
		if strings.Contains(path, ".trmm-update-") || strings.EqualFold(path, stage.BinaryPath) {
			return []byte("trmm-mcp 0.2.0 (" + stage.Commit + ")"), nil
		}
		installChecks++
		if installChecks > 1 {
			return []byte("trmm-mcp 0.2.0 (" + stage.Commit + ")"), nil
		}
		return []byte("trmm-mcp 0.1.0 (aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa)"), nil
	}
	result, err := activatePortableForPlatform(context.Background(), ActivationRequest{
		InstallPath: current, StageDir: filepath.Join(dir, "stage"), Approved: true,
		Verifier: verifierStub{identity: stage.SignerIdentity}, RunVersion: runVersion, ManagedInstallCheck: func(string) (bool, error) { return false, nil },
	}, "windows", "amd64")
	if err != nil {
		t.Fatalf("activation failed: %v", err)
	}
	if result.Version != stage.Version || result.RollbackPath == "" {
		t.Fatalf("unexpected activation result: %+v", result)
	}
	got, err := os.ReadFile(current)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "verified test executable" {
		t.Fatalf("installed payload mismatch: %q", got)
	}
	old, err := os.ReadFile(result.RollbackPath)
	if err != nil {
		t.Fatalf("rollback copy missing: %v", err)
	}
	if string(old) != "current executable" {
		t.Fatalf("rollback payload mismatch: %q", old)
	}
}

func TestActivatePortableRestoresPreviousBinaryWhenPostSwapVerificationFails(t *testing.T) {
	dir := t.TempDir()
	stage, current := writeActivationFixture(t, dir)
	installChecks := 0
	runVersion := func(_ context.Context, path string) ([]byte, error) {
		if strings.Contains(path, ".trmm-update-") {
			return []byte("trmm-mcp 0.2.0 (" + stage.Commit + ")"), nil
		}
		if strings.EqualFold(path, current) {
			installChecks++
			if installChecks > 1 {
				return []byte("unexpected version"), nil
			}
		}
		return []byte("trmm-mcp 0.1.0 (aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa)"), nil
	}
	_, err := activatePortableForPlatform(context.Background(), ActivationRequest{
		InstallPath: current, StageDir: filepath.Join(dir, "stage"), Approved: true,
		Verifier: verifierStub{identity: stage.SignerIdentity}, RunVersion: runVersion, ManagedInstallCheck: func(string) (bool, error) { return false, nil },
	}, "windows", "amd64")
	if err == nil {
		t.Fatal("expected post-swap verification failure")
	}
	got, readErr := os.ReadFile(current)
	if readErr != nil {
		t.Fatalf("previous executable was not restored: %v", readErr)
	}
	if string(got) != "current executable" {
		t.Fatalf("rollback restored unexpected payload: %q", got)
	}
}

func TestActivatePortableRejectsDowngrade(t *testing.T) {
	dir := t.TempDir()
	stage, current := writeActivationFixture(t, dir)
	runVersion := func(_ context.Context, path string) ([]byte, error) {
		if strings.EqualFold(path, stage.BinaryPath) {
			return []byte("trmm-mcp 0.2.0 (" + stage.Commit + ")"), nil
		}
		return []byte("trmm-mcp 0.3.0 (bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb)"), nil
	}
	_, err := activatePortableForPlatform(context.Background(), ActivationRequest{
		InstallPath: current, StageDir: filepath.Join(dir, "stage"), Approved: true,
		Verifier: verifierStub{identity: stage.SignerIdentity}, RunVersion: runVersion, ManagedInstallCheck: func(string) (bool, error) { return false, nil },
	}, "windows", "amd64")
	if err == nil {
		t.Fatal("downgrade must be rejected")
	}
	got, readErr := os.ReadFile(current)
	if readErr != nil || string(got) != "current executable" {
		t.Fatalf("installed executable changed on rejected downgrade: %q, %v", got, readErr)
	}
}

func TestValidateActivationRejectsMSIManagedInstallation(t *testing.T) {
	dir := t.TempDir()
	_, current := writeActivationFixture(t, dir)
	_, err := validateActivationForPlatform(ActivationRequest{
		InstallPath:         current,
		StageDir:            filepath.Join(dir, "stage"),
		Approved:            true,
		Verifier:            verifierStub{identity: "https://github.com/coff33ninja/TRMM_MCP/.github/workflows/ci.yml@refs/heads/main"},
		ManagedInstallCheck: func(string) (bool, error) { return true, nil },
	}, "windows", "amd64")
	if err == nil || !strings.Contains(err.Error(), "MSI-managed") {
		t.Fatalf("expected MSI-managed installation rejection, got %v", err)
	}
}

func TestValidateActivationFailsClosedWhenInstallOwnershipCannotBeChecked(t *testing.T) {
	dir := t.TempDir()
	_, current := writeActivationFixture(t, dir)
	_, err := validateActivationForPlatform(ActivationRequest{
		InstallPath:         current,
		StageDir:            filepath.Join(dir, "stage"),
		Approved:            true,
		Verifier:            verifierStub{identity: "https://github.com/coff33ninja/TRMM_MCP/.github/workflows/ci.yml@refs/heads/main"},
		ManagedInstallCheck: func(string) (bool, error) { return false, os.ErrPermission },
	}, "windows", "amd64")
	if err == nil || !strings.Contains(err.Error(), "cannot establish") {
		t.Fatalf("expected ownership-check failure to reject activation, got %v", err)
	}
}
