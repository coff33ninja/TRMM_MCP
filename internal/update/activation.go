package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/coff33ninja/trmm-mcp/internal/releases"
)

// ActivationRequest describes an explicitly approved portable-binary activation
// preflight. It does not modify the installation.
type ActivationRequest struct {
	InstallPath         string
	StageDir            string
	Approved            bool
	Context             context.Context
	Verifier            ManifestVerifier
	RunVersion          func(context.Context, string) ([]byte, error)
	ManagedInstallCheck func(string) (bool, error)
}

// ActivationPreflight is the validated, immutable input to a later activation
// implementation. Validation itself never writes to the install directory.
type ActivationPreflight struct {
	Metadata          StageResult
	Manifest          releases.Manifest
	Binary            []byte
	InstalledSHA256   string
	InstalledFileMode os.FileMode
}

func validateActivation(req ActivationRequest) (ActivationPreflight, error) {
	return validateActivationForPlatform(req, runtime.GOOS, runtime.GOARCH)
}

func validateActivationForPlatform(req ActivationRequest, goos, goarch string) (ActivationPreflight, error) {
	if !req.Approved {
		return ActivationPreflight{}, fmt.Errorf("activation requires explicit approval")
	}
	if goos != "windows" || goarch != "amd64" && goarch != "arm64" {
		return ActivationPreflight{}, fmt.Errorf("portable activation is currently supported only on Windows amd64/arm64")
	}
	if req.Verifier == nil {
		return ActivationPreflight{}, fmt.Errorf("activation requires a signature verifier")
	}
	if !filepath.IsAbs(req.InstallPath) || !filepath.IsAbs(req.StageDir) {
		return ActivationPreflight{}, fmt.Errorf("install and staging paths must be absolute")
	}
	install := filepath.Clean(req.InstallPath)
	stage := filepath.Clean(req.StageDir)
	if !strings.EqualFold(filepath.Base(install), "trmm-mcp.exe") {
		return ActivationPreflight{}, fmt.Errorf("activation target must be the portable trmm-mcp.exe executable")
	}
	for _, managedDir := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if managedDir != "" && pathWithin(install, filepath.Clean(managedDir)) {
			return ActivationPreflight{}, fmt.Errorf("refusing to modify a Program Files installation; use the MSI upgrade path")
		}
	}
	managedCheck := req.ManagedInstallCheck
	if managedCheck == nil {
		managedCheck = isMSIManagedInstall
	}
	managed, err := managedCheck(install)
	if err != nil {
		return ActivationPreflight{}, fmt.Errorf("cannot establish whether installation is MSI-managed: %w", err)
	}
	if managed {
		return ActivationPreflight{}, fmt.Errorf("refusing to modify an MSI-managed installation; use the MSI upgrade path")
	}
	if strings.EqualFold(install, stage) || pathWithin(install, stage) || pathWithin(stage, install) {
		return ActivationPreflight{}, fmt.Errorf("install path and staging directory must be separate")
	}
	installInfo, err := os.Lstat(install)
	if err != nil {
		return ActivationPreflight{}, fmt.Errorf("inspect installed executable: %w", err)
	}
	if installInfo.Mode()&os.ModeSymlink != 0 || !installInfo.Mode().IsRegular() {
		return ActivationPreflight{}, fmt.Errorf("installation target must be a regular, non-symlink file")
	}
	installedBytes, err := os.ReadFile(install)
	if err != nil {
		return ActivationPreflight{}, fmt.Errorf("read installed executable: %w", err)
	}
	installedSum := sha256.Sum256(installedBytes)
	stageInfo, err := os.Lstat(stage)
	if err != nil {
		return ActivationPreflight{}, fmt.Errorf("inspect staging directory: %w", err)
	}
	if !stageInfo.IsDir() || stageInfo.Mode()&os.ModeSymlink != 0 {
		return ActivationPreflight{}, fmt.Errorf("staging path must be a real directory")
	}
	metadataPath := filepath.Join(stage, "staged-update.json")
	metadataInfo, err := os.Lstat(metadataPath)
	if err != nil || !metadataInfo.Mode().IsRegular() || metadataInfo.Mode()&os.ModeSymlink != 0 {
		return ActivationPreflight{}, fmt.Errorf("staged metadata must be a regular file")
	}
	metaBytes, err := os.ReadFile(metadataPath)
	if err != nil {
		return ActivationPreflight{}, fmt.Errorf("read staged metadata: %w", err)
	}
	if len(metaBytes) > 1<<20 {
		return ActivationPreflight{}, fmt.Errorf("staged metadata exceeds size limit")
	}
	var meta StageResult
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return ActivationPreflight{}, fmt.Errorf("decode staged metadata: %w", err)
	}
	if meta.SchemaVersion != 1 || meta.Status != "staged-not-installed" {
		return ActivationPreflight{}, fmt.Errorf("unsupported or non-staged update metadata")
	}
	if filepath.Clean(meta.StagingDir) != stage || meta.OS != goos || meta.Arch != goarch {
		return ActivationPreflight{}, fmt.Errorf("staged update path or platform does not match this host")
	}
	if filepath.Clean(meta.ManifestPath) != filepath.Join(stage, "release-manifest.json") ||
		filepath.Clean(meta.BundlePath) != filepath.Join(stage, "release-manifest.sigstore.json") {
		return ActivationPreflight{}, fmt.Errorf("staged signature material paths do not match expected files")
	}
	if meta.Version == "" || meta.Tag == "" || meta.Commit == "" || meta.SignerIdentity == "" || meta.Size <= 0 || len(meta.SHA256) != 64 {
		return ActivationPreflight{}, fmt.Errorf("staged metadata is incomplete")
	}
	binaryPath := filepath.Join(stage, "trmm-mcp.exe")
	if filepath.Clean(meta.BinaryPath) != binaryPath {
		return ActivationPreflight{}, fmt.Errorf("staged executable path does not match expected file")
	}
	binaryInfo, err := os.Lstat(binaryPath)
	if err != nil || !binaryInfo.Mode().IsRegular() || binaryInfo.Mode()&os.ModeSymlink != 0 {
		return ActivationPreflight{}, fmt.Errorf("staged executable must be a regular, non-symlink file")
	}
	binary, err := os.ReadFile(binaryPath)
	if err != nil {
		return ActivationPreflight{}, fmt.Errorf("read staged executable: %w", err)
	}
	if int64(len(binary)) != meta.Size {
		return ActivationPreflight{}, fmt.Errorf("staged executable size mismatch")
	}
	sum := sha256.Sum256(binary)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), meta.SHA256) {
		return ActivationPreflight{}, fmt.Errorf("staged executable SHA-256 mismatch")
	}
	manifestPath := filepath.Join(stage, "release-manifest.json")
	bundlePath := filepath.Join(stage, "release-manifest.sigstore.json")
	for _, p := range []string{manifestPath, bundlePath} {
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return ActivationPreflight{}, fmt.Errorf("signature material must be regular, non-symlink files")
		}
		if info.Size() <= 0 || info.Size() > maxMetadataBytes {
			return ActivationPreflight{}, fmt.Errorf("signature material exceeds metadata size limits")
		}
	}
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return ActivationPreflight{}, fmt.Errorf("read release manifest: %w", err)
	}
	bundleBytes, err := os.ReadFile(bundlePath)
	if err != nil {
		return ActivationPreflight{}, fmt.Errorf("read signature bundle: %w", err)
	}
	verifyContext := req.Context
	if verifyContext == nil {
		verifyContext = context.Background()
	}
	identity, err := req.Verifier.Verify(verifyContext, manifestBytes, bundleBytes, meta.Tag)
	if err != nil {
		return ActivationPreflight{}, fmt.Errorf("release manifest signature verification failed: %w", err)
	}
	if identity != meta.SignerIdentity {
		return ActivationPreflight{}, fmt.Errorf("release signer identity does not match staged metadata")
	}
	var manifest releases.Manifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return ActivationPreflight{}, fmt.Errorf("decode signed release manifest: %w", err)
	}
	if err := manifest.Validate(meta.Tag); err != nil {
		return ActivationPreflight{}, err
	}
	if manifest.Project != "agent-systems-bridge" || manifest.Component != "core-mcp" ||
		manifest.Source != "https://github.com/"+DefaultRepository {
		return ActivationPreflight{}, fmt.Errorf("signed manifest project or repository identity is unexpected")
	}
	if manifest.Version != meta.Version || manifest.Channel != meta.Channel || manifest.Commit != meta.Commit {
		return ActivationPreflight{}, fmt.Errorf("staged metadata does not match signed release manifest")
	}
	matched := false
	for _, asset := range manifest.Assets {
		if asset.Name == meta.ArtifactName && asset.Format == "exe" && asset.SHA256 == meta.SHA256 && asset.Size == meta.Size && asset.OS == meta.OS && asset.Arch == meta.Arch {
			matched = true
			break
		}
	}
	if !matched {
		return ActivationPreflight{}, fmt.Errorf("staged executable is not an artifact in the signed manifest")
	}
	return ActivationPreflight{
		Metadata: meta, Manifest: manifest, Binary: binary,
		InstalledSHA256: hex.EncodeToString(installedSum[:]), InstalledFileMode: installInfo.Mode(),
	}, nil
}

func pathWithin(path, parent string) bool {
	rel, err := filepath.Rel(parent, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

type ActivationResult struct {
	Version      string    `json:"version"`
	Commit       string    `json:"commit"`
	InstallPath  string    `json:"install_path"`
	RollbackPath string    `json:"rollback_path"`
	ActivatedAt  time.Time `json:"activated_at"`
}

// activatePortable performs a guarded two-rename replacement. The previous
// executable is retained as a rollback copy after successful verification.
func activatePortable(ctx context.Context, req ActivationRequest) (ActivationResult, error) {
	return activatePortableForPlatform(ctx, req, runtime.GOOS, runtime.GOARCH)
}

func activatePortableForPlatform(ctx context.Context, req ActivationRequest, goos, goarch string) (ActivationResult, error) {
	preflight, err := validateActivationForPlatform(req, goos, goarch)
	if err != nil {
		return ActivationResult{}, err
	}
	runVersion := req.RunVersion
	if runVersion == nil {
		runVersion = runBinaryVersion
	}
	install := filepath.Clean(req.InstallPath)
	currentOutput, err := runVersion(ctx, install)
	if err != nil {
		return ActivationResult{}, fmt.Errorf("cannot query installed version; refusing activation: %w", err)
	}
	currentVersion, err := reportedVersion(currentOutput)
	if err != nil {
		return ActivationResult{}, fmt.Errorf("cannot determine installed version: %w", err)
	}
	comparison, err := releases.CompareVersions(preflight.Metadata.Version, currentVersion)
	if err != nil {
		return ActivationResult{}, fmt.Errorf("compare installed and staged versions: %w", err)
	}
	if comparison <= 0 {
		return ActivationResult{}, fmt.Errorf("staged version %s is not newer than installed version %s", preflight.Metadata.Version, currentVersion)
	}
	stagedOutput, err := runVersion(ctx, filepath.Join(preflight.Metadata.StagingDir, "trmm-mcp.exe"))
	if err != nil {
		return ActivationResult{}, fmt.Errorf("staged executable failed its version check: %w", err)
	}
	if !versionOutputMatches(stagedOutput, preflight.Metadata.Version, preflight.Metadata.Commit) {
		return ActivationResult{}, fmt.Errorf("staged executable version/commit does not match signed manifest")
	}

	currentBytes, err := os.ReadFile(install)
	if err != nil {
		return ActivationResult{}, fmt.Errorf("re-read installed executable: %w", err)
	}
	currentSum := sha256.Sum256(currentBytes)
	if !strings.EqualFold(hex.EncodeToString(currentSum[:]), preflight.InstalledSHA256) {
		return ActivationResult{}, fmt.Errorf("installed executable changed during activation preflight")
	}
	info, err := os.Lstat(install)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return ActivationResult{}, fmt.Errorf("installation target changed or is no longer a regular file")
	}

	temp, err := os.CreateTemp(filepath.Dir(install), ".trmm-update-*.exe")
	if err != nil {
		return ActivationResult{}, fmt.Errorf("prepare replacement beside installation: %w", err)
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(preflight.InstalledFileMode.Perm()); err != nil {
		_ = temp.Close()
		return ActivationResult{}, fmt.Errorf("set replacement permissions: %w", err)
	}
	if _, err := temp.Write(preflight.Binary); err != nil {
		_ = temp.Close()
		return ActivationResult{}, fmt.Errorf("write replacement executable: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return ActivationResult{}, fmt.Errorf("flush replacement executable: %w", err)
	}
	if err := temp.Close(); err != nil {
		return ActivationResult{}, fmt.Errorf("close replacement executable: %w", err)
	}

	rollback := install + ".rollback-" + time.Now().UTC().Format("20060102T150405.000000000Z")
	if _, err := os.Lstat(rollback); err == nil {
		return ActivationResult{}, fmt.Errorf("rollback destination already exists: %s", rollback)
	} else if !os.IsNotExist(err) {
		return ActivationResult{}, fmt.Errorf("inspect rollback destination: %w", err)
	}
	if err := os.Rename(install, rollback); err != nil {
		return ActivationResult{}, fmt.Errorf("cannot move installed executable; it may still be running: %w", err)
	}
	if err := os.Rename(tempPath, install); err != nil {
		if restoreErr := os.Rename(rollback, install); restoreErr != nil {
			return ActivationResult{}, fmt.Errorf("install replacement failed: %v; CRITICAL: rollback also failed: %w", err, restoreErr)
		}
		return ActivationResult{}, fmt.Errorf("install replacement failed; previous executable restored: %w", err)
	}

	installedOutput, verifyErr := runVersion(ctx, install)
	if verifyErr == nil && !versionOutputMatches(installedOutput, preflight.Metadata.Version, preflight.Metadata.Commit) {
		verifyErr = fmt.Errorf("installed executable reports unexpected version or commit")
	}
	if verifyErr != nil {
		removeErr := os.Remove(install)
		restoreErr := os.Rename(rollback, install)
		if restoreErr != nil {
			return ActivationResult{}, fmt.Errorf("new executable verification failed: %v; remove new executable: %v; CRITICAL: rollback failed: %w", verifyErr, removeErr, restoreErr)
		}
		if removeErr != nil {
			return ActivationResult{}, fmt.Errorf("new executable verification failed: %v; previous executable restored but failed to remove rejected binary: %w", verifyErr, removeErr)
		}
		return ActivationResult{}, fmt.Errorf("new executable verification failed; previous executable restored: %w", verifyErr)
	}

	return ActivationResult{
		Version: preflight.Metadata.Version, Commit: preflight.Metadata.Commit,
		InstallPath: install, RollbackPath: rollback, ActivatedAt: time.Now().UTC(),
	}, nil
}

func reportedVersion(output []byte) (string, error) {
	fields := strings.Fields(string(output))
	if len(fields) < 2 || fields[0] != "trmm-mcp" {
		return "", fmt.Errorf("unexpected version output %q", strings.TrimSpace(string(output)))
	}
	return fields[1], nil
}

func versionOutputMatches(output []byte, version, commit string) bool {
	got, err := reportedVersion(output)
	return err == nil && got == version && strings.Contains(string(output), commit)
}

// ActivatePortable validates and replaces a Windows portable installation.
// It keeps a timestamped rollback copy and never force-stops a running process.
func ActivatePortable(ctx context.Context, req ActivationRequest) (ActivationResult, error) {
	return activatePortable(ctx, req)
}
