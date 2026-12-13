package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/coff33ninja/trmm-mcp/internal/releases"
)

const (
	DefaultRepository = "coff33ninja/TRMM_MCP"
	githubAPI         = "https://api.github.com"
	maxMetadataBytes  = 4 << 20
	maxArtifactBytes  = 128 << 20
)

type ManifestVerifier interface {
	Verify(ctx context.Context, manifest, signatureBundle []byte, tag string) (string, error)
}

type Client struct {
	Repository string
	Token      string
	HTTP       *http.Client
	APIBaseURL string
	Verifier   ManifestVerifier
	RunVersion func(context.Context, string) ([]byte, error)
}

type apiAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	URL                string `json:"url"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type apiRelease struct {
	TagName     string     `json:"tag_name"`
	HTMLURL     string     `json:"html_url"`
	Prerelease  bool       `json:"prerelease"`
	Draft       bool       `json:"draft"`
	PublishedAt time.Time  `json:"published_at"`
	Assets      []apiAsset `json:"assets"`
}

type Plan struct {
	SchemaVersion     int               `json:"schema_version"`
	Repository        string            `json:"repository"`
	Version           string            `json:"version"`
	Channel           string            `json:"channel"`
	Tag               string            `json:"tag"`
	Commit            string            `json:"commit"`
	PublishedAt       time.Time         `json:"published_at"`
	ReleaseURL        string            `json:"release_url"`
	OS                string            `json:"os"`
	Arch              string            `json:"arch"`
	Artifact          releases.Artifact `json:"artifact"`
	SignatureVerified bool              `json:"signature_verified"`
	SignerIdentity    string            `json:"signer_identity"`
	manifestBytes     []byte
	bundleBytes       []byte
	assetAPIURL       string
}

type StageResult struct {
	SchemaVersion  int       `json:"schema_version"`
	Status         string    `json:"status"`
	StagingDir     string    `json:"staging_dir"`
	BinaryPath     string    `json:"binary_path"`
	ManifestPath   string    `json:"manifest_path"`
	BundlePath     string    `json:"signature_bundle_path"`
	Version        string    `json:"version"`
	Channel        string    `json:"channel"`
	Tag            string    `json:"tag"`
	Commit         string    `json:"commit"`
	OS             string    `json:"os"`
	Arch           string    `json:"arch"`
	ArtifactName   string    `json:"artifact_name"`
	SignerIdentity string    `json:"signer_identity"`
	SHA256         string    `json:"sha256"`
	Size           int64     `json:"size"`
	StagedAt       time.Time `json:"staged_at"`
}

func (c *Client) defaults() {
	if c.Repository == "" {
		c.Repository = DefaultRepository
	}
	if c.APIBaseURL == "" {
		c.APIBaseURL = githubAPI
	}
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 45 * time.Second}
	}
	if c.Verifier == nil {
		c.Verifier = SigstoreVerifier{}
	}
}

func (c *Client) Plan(ctx context.Context, channel, goos, goarch string) (Plan, error) {
	c.defaults()
	if channel != "stable" && channel != "prerelease" {
		return Plan{}, fmt.Errorf("channel must be stable or prerelease")
	}
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	if !supportedPlatform(goos, goarch) {
		return Plan{}, fmt.Errorf("unsupported platform %s/%s", goos, goarch)
	}

	release, err := c.latestRelease(ctx, channel)
	if err != nil {
		return Plan{}, err
	}
	manifestAsset, ok := findAPIAsset(release.Assets, "release-manifest.json")
	if !ok {
		return Plan{}, fmt.Errorf("release %s has no signed release manifest", release.TagName)
	}
	bundleAsset, ok := findAPIAsset(release.Assets, "release-manifest.sigstore.json")
	if !ok {
		return Plan{}, fmt.Errorf("release %s has no Sigstore bundle", release.TagName)
	}
	manifestBytes, err := c.downloadAPIAsset(ctx, manifestAsset, maxMetadataBytes)
	if err != nil {
		return Plan{}, fmt.Errorf("download release manifest: %w", err)
	}
	bundleBytes, err := c.downloadAPIAsset(ctx, bundleAsset, maxMetadataBytes)
	if err != nil {
		return Plan{}, fmt.Errorf("download manifest signature bundle: %w", err)
	}
	identity, err := c.Verifier.Verify(ctx, manifestBytes, bundleBytes, release.TagName)
	if err != nil {
		return Plan{}, fmt.Errorf("release manifest signature verification failed: %w", err)
	}

	var manifest releases.Manifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return Plan{}, fmt.Errorf("decode signed release manifest: %w", err)
	}
	if err := manifest.Validate(release.TagName); err != nil {
		return Plan{}, err
	}
	expectedChannel := "stable"
	if release.Prerelease {
		expectedChannel = "prerelease"
	}
	if manifest.Channel != expectedChannel || manifest.Channel != channel {
		return Plan{}, fmt.Errorf("release channel mismatch: GitHub=%s manifest=%s requested=%s", expectedChannel, manifest.Channel, channel)
	}
	if !release.PublishedAt.IsZero() && !manifest.PublishedAt.Equal(release.PublishedAt) {
		return Plan{}, fmt.Errorf("signed manifest publication time does not match GitHub release metadata")
	}
	if manifest.Project != "agent-systems-bridge" || manifest.Component != "core-mcp" {
		return Plan{}, fmt.Errorf("unexpected release project/component %q/%q", manifest.Project, manifest.Component)
	}
	expectedSource := "https://github.com/" + c.Repository
	if manifest.Source != expectedSource || manifest.ReleaseURL != release.HTMLURL {
		return Plan{}, fmt.Errorf("signed manifest repository or release URL does not match GitHub release metadata")
	}
	if err := validateManifestAssets(c.Repository, release, manifest); err != nil {
		return Plan{}, err
	}

	format := "binary"
	if goos == "windows" {
		format = "exe"
	}
	var selected *releases.Artifact
	for i := range manifest.Assets {
		asset := &manifest.Assets[i]
		if strings.HasPrefix(asset.Name, "trmm-mcp_") && asset.OS == goos && asset.Arch == goarch && asset.Format == format {
			if selected != nil {
				return Plan{}, fmt.Errorf("release manifest has multiple core binaries for %s/%s", goos, goarch)
			}
			selected = asset
		}
	}
	if selected == nil {
		return Plan{}, fmt.Errorf("release %s has no portable core binary for %s/%s", release.TagName, goos, goarch)
	}
	apiArtifact, ok := findAPIAsset(release.Assets, selected.Name)
	if !ok || apiArtifact.Size != selected.Size {
		return Plan{}, fmt.Errorf("manifest artifact %s does not match GitHub release asset metadata", selected.Name)
	}
	if !validAssetAPIURL(apiArtifact.URL, c.Repository) {
		return Plan{}, fmt.Errorf("GitHub returned an unexpected asset API URL for %s", selected.Name)
	}
	return Plan{
		SchemaVersion: 1, Repository: c.Repository, Version: manifest.Version, Channel: manifest.Channel,
		Tag: manifest.Tag, Commit: manifest.Commit, PublishedAt: manifest.PublishedAt,
		ReleaseURL: manifest.ReleaseURL, OS: goos, Arch: goarch, Artifact: *selected,
		SignatureVerified: true, SignerIdentity: identity,
		manifestBytes: manifestBytes, bundleBytes: bundleBytes, assetAPIURL: apiArtifact.URL,
	}, nil
}

func (c *Client) Stage(ctx context.Context, plan Plan, destination string, approved bool) (StageResult, error) {
	c.defaults()
	if !approved {
		return StageResult{}, fmt.Errorf("staging requires explicit approval (--yes)")
	}
	if !plan.SignatureVerified || len(plan.manifestBytes) == 0 || len(plan.bundleBytes) == 0 || plan.assetAPIURL == "" {
		return StageResult{}, fmt.Errorf("stage requires a fresh, signature-verified plan from this process")
	}
	if plan.Repository != c.Repository {
		return StageResult{}, fmt.Errorf("staging plan repository does not match the configured repository")
	}
	if c.RunVersion == nil && (plan.OS != runtime.GOOS || plan.Arch != runtime.GOARCH) {
		return StageResult{}, fmt.Errorf("staging can only execute and verify a binary for the current host platform %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	identity, err := c.Verifier.Verify(ctx, plan.manifestBytes, plan.bundleBytes, plan.Tag)
	if err != nil {
		return StageResult{}, fmt.Errorf("release manifest signature re-verification failed: %w", err)
	}
	if identity != plan.SignerIdentity {
		return StageResult{}, fmt.Errorf("release signer identity changed after planning")
	}
	var stagedManifest releases.Manifest
	if err := json.Unmarshal(plan.manifestBytes, &stagedManifest); err != nil {
		return StageResult{}, fmt.Errorf("decode staged manifest: %w", err)
	}
	if err := stagedManifest.Validate(plan.Tag); err != nil {
		return StageResult{}, err
	}
	if stagedManifest.Version != plan.Version || stagedManifest.Channel != plan.Channel || stagedManifest.Commit != plan.Commit {
		return StageResult{}, fmt.Errorf("staging plan no longer matches signed manifest")
	}
	matched := false
	for _, asset := range stagedManifest.Assets {
		if asset.Name == plan.Artifact.Name && asset.SHA256 == plan.Artifact.SHA256 && asset.Size == plan.Artifact.Size && asset.URL == plan.Artifact.URL && asset.OS == plan.Artifact.OS && asset.Arch == plan.Artifact.Arch && asset.Format == plan.Artifact.Format {
			matched = true
			break
		}
	}
	if !matched || !validAssetAPIURL(plan.assetAPIURL, c.Repository) {
		return StageResult{}, fmt.Errorf("selected artifact or download endpoint does not match signed manifest")
	}
	if !filepath.IsAbs(destination) {
		return StageResult{}, fmt.Errorf("staging destination must be an absolute path")
	}
	destination = filepath.Clean(destination)
	if info, err := os.Lstat(destination); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return StageResult{}, fmt.Errorf("staging destination must not be a symlink")
	}
	if err := os.MkdirAll(destination, 0o700); err != nil {
		return StageResult{}, err
	}
	dirInfo, err := os.Lstat(destination)
	if err != nil || !dirInfo.IsDir() || dirInfo.Mode()&os.ModeSymlink != 0 {
		return StageResult{}, fmt.Errorf("staging destination must be a real directory")
	}
	stageDir := filepath.Join(destination, "trmm-mcp-"+plan.Version)
	if err := os.Mkdir(stageDir, 0o700); err != nil {
		return StageResult{}, fmt.Errorf("create unique staging directory: %w", err)
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(stageDir)
		}
	}()

	artifactBytes, err := c.downloadAssetURL(ctx, plan.assetAPIURL, maxArtifactBytes)
	if err != nil {
		return StageResult{}, fmt.Errorf("download selected artifact: %w", err)
	}
	if int64(len(artifactBytes)) != plan.Artifact.Size {
		return StageResult{}, fmt.Errorf("artifact size mismatch: got %d bytes, expected %d", len(artifactBytes), plan.Artifact.Size)
	}
	sum := sha256.Sum256(artifactBytes)
	digest := hex.EncodeToString(sum[:])
	if !strings.EqualFold(digest, plan.Artifact.SHA256) {
		return StageResult{}, fmt.Errorf("artifact SHA-256 mismatch")
	}

	extension := ""
	if plan.OS == "windows" {
		extension = ".exe"
	}
	binaryPath := filepath.Join(stageDir, "trmm-mcp"+extension)
	if err := writeAtomic(binaryPath, artifactBytes, 0o700); err != nil {
		return StageResult{}, err
	}
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	runVersion := c.RunVersion
	if runVersion == nil {
		runVersion = runBinaryVersion
	}
	output, err := runVersion(checkCtx, binaryPath)
	if err != nil {
		return StageResult{}, fmt.Errorf("staged binary version check failed: %w", err)
	}
	versionText := string(output)
	if !strings.Contains(versionText, plan.Version) || !strings.Contains(versionText, plan.Commit) {
		return StageResult{}, fmt.Errorf("staged binary metadata does not match signed manifest")
	}

	manifestPath := filepath.Join(stageDir, "release-manifest.json")
	bundlePath := filepath.Join(stageDir, "release-manifest.sigstore.json")
	if err := writeExclusive(manifestPath, plan.manifestBytes, 0o600); err != nil {
		return StageResult{}, err
	}
	if err := writeExclusive(bundlePath, plan.bundleBytes, 0o600); err != nil {
		return StageResult{}, err
	}
	metadata := StageResult{
		SchemaVersion: 1, Status: "staged-not-installed", StagingDir: stageDir,
		BinaryPath: binaryPath, ManifestPath: manifestPath, BundlePath: bundlePath,
		Version: plan.Version, Channel: plan.Channel, Tag: plan.Tag, Commit: plan.Commit,
		OS: plan.OS, Arch: plan.Arch, ArtifactName: plan.Artifact.Name, SignerIdentity: plan.SignerIdentity,
		SHA256: digest, Size: int64(len(artifactBytes)), StagedAt: time.Now().UTC(),
	}
	metaBytes, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return StageResult{}, err
	}
	if err := writeExclusive(filepath.Join(stageDir, "staged-update.json"), append(metaBytes, '\n'), 0o600); err != nil {
		return StageResult{}, err
	}
	keep = true
	return metadata, nil
}

func (c *Client) latestRelease(ctx context.Context, channel string) (apiRelease, error) {
	var latest *apiRelease
	for page := 1; page <= 10; page++ {
		endpoint := fmt.Sprintf("%s/repos/%s/releases?per_page=100&page=%d", strings.TrimRight(c.APIBaseURL, "/"), c.Repository, page)
		body, err := c.getContext(ctx, endpoint, "application/vnd.github+json", maxMetadataBytes*10)
		if err != nil {
			return apiRelease{}, err
		}
		var releasesList []apiRelease
		if err := json.Unmarshal(body, &releasesList); err != nil {
			return apiRelease{}, fmt.Errorf("decode GitHub releases: %w", err)
		}
		for _, release := range releasesList {
			if release.Draft || release.Prerelease != (channel == "prerelease") {
				continue
			}
			// GitHub orders releases by creation time, not SemVer. Concurrent
			// publishing can therefore put a lower dev build ahead of a higher one.
			if _, err := releases.CompareVersions(release.TagName, release.TagName); err != nil {
				continue
			}
			if latest == nil {
				candidate := release
				latest = &candidate
				continue
			}
			comparison, err := releases.CompareVersions(release.TagName, latest.TagName)
			if err == nil && comparison > 0 {
				candidate := release
				latest = &candidate
			}
		}
		if len(releasesList) < 100 {
			break
		}
	}
	if latest != nil {
		return *latest, nil
	}
	return apiRelease{}, fmt.Errorf("no %s release found in %s", channel, c.Repository)
}

func (c *Client) downloadAPIAsset(ctx context.Context, asset apiAsset, limit int64) ([]byte, error) {
	if !validAssetAPIURL(asset.URL, c.Repository) {
		return nil, fmt.Errorf("unexpected GitHub asset API URL")
	}
	return c.downloadAssetURL(ctx, asset.URL, limit)
}

func (c *Client) downloadAssetURL(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	if !validAssetAPIURL(rawURL, c.Repository) {
		return nil, fmt.Errorf("unexpected GitHub asset API URL")
	}
	return c.getContext(ctx, rawURL, "application/octet-stream", limit)
}

func (c *Client) getContext(ctx context.Context, endpoint, accept string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "trmm-mcp/update/"+runtime.GOOS+"-"+runtime.GOARCH)
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("GitHub request returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("response exceeds the %d-byte safety limit", limit)
	}
	return body, nil
}

func findAPIAsset(assets []apiAsset, name string) (apiAsset, bool) {
	for _, asset := range assets {
		if asset.Name == name {
			return asset, true
		}
	}
	return apiAsset{}, false
}

func validateManifestAssets(repository string, release apiRelease, manifest releases.Manifest) error {
	prefix := "https://github.com/" + repository + "/releases/download/" + release.TagName + "/"
	for _, asset := range manifest.Assets {
		api, ok := findAPIAsset(release.Assets, asset.Name)
		if !ok || api.Size != asset.Size || api.BrowserDownloadURL != asset.URL {
			return fmt.Errorf("signed manifest asset %s does not match GitHub release metadata", asset.Name)
		}
		if !strings.HasPrefix(asset.URL, prefix) {
			return fmt.Errorf("signed manifest asset %s is not hosted under the expected release tag", asset.Name)
		}
	}
	return nil
}

func validAssetAPIURL(rawURL, repository string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "api.github.com") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	prefix := "/repos/" + repository + "/releases/assets/"
	suffix := strings.TrimPrefix(u.Path, prefix)
	if suffix == "" {
		return false
	}
	for _, r := range suffix {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func supportedPlatform(goos, goarch string) bool {
	switch goos {
	case "windows", "linux", "darwin":
	default:
		return false
	}
	return goarch == "amd64" || goarch == "arm64"
}

func runBinaryVersion(ctx context.Context, path string) ([]byte, error) {
	return exec.CommandContext(ctx, path, "-version").CombinedOutput()
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".trmm-update-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(mode.Perm()); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("refusing to overwrite existing staged file %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Rename(tmp, path)
}

func writeExclusive(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	return f.Close()
}
