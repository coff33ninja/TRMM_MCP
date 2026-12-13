package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/coff33ninja/trmm-mcp/internal/releases"
)

type verifierStub struct {
	identity string
	err      error
}

func (v verifierStub) Verify(context.Context, []byte, []byte, string) (string, error) {
	return v.identity, v.err
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func response(status int, body []byte) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(string(body))),
	}
}

func fixtureClient(t *testing.T, tamperArtifact bool) (*Client, []byte, string) {
	t.Helper()
	commit := "0123456789abcdef0123456789abcdef01234567"
	tag := "v1.2.3"
	published := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	artifactBytes := []byte("binary!")
	sum := sha256.Sum256(artifactBytes)
	artifactURL := "https://github.com/coff33ninja/TRMM_MCP/releases/download/" + tag + "/trmm-mcp_1.2.3_windows_amd64.exe"
	manifest := releases.Manifest{
		SchemaVersion: 1,
		Project:       "agent-systems-bridge",
		Component:     "core-mcp",
		Version:       "1.2.3",
		Channel:       "stable",
		Tag:           tag,
		Commit:        commit,
		PublishedAt:   published,
		Source:        "https://github.com/coff33ninja/TRMM_MCP",
		ReleaseURL:    "https://github.com/coff33ninja/TRMM_MCP/releases/tag/" + tag,
		ChangelogURL:  "https://github.com/coff33ninja/TRMM_MCP/blob/" + commit + "/CHANGELOG.md",
		Assets: []releases.Artifact{{
			Name: "trmm-mcp_1.2.3_windows_amd64.exe", Format: "exe", OS: "windows", Arch: "amd64",
			URL: artifactURL, Size: int64(len(artifactBytes)), SHA256: hex.EncodeToString(sum[:]),
		}},
	}
	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	bundleBytes := []byte("test-bundle")
	release := apiRelease{
		TagName:     tag,
		HTMLURL:     manifest.ReleaseURL,
		Prerelease:  false,
		PublishedAt: published,
		Assets: []apiAsset{
			{Name: "release-manifest.json", Size: int64(len(manifestBytes)), URL: "https://api.github.com/repos/coff33ninja/TRMM_MCP/releases/assets/11", BrowserDownloadURL: "https://github.com/coff33ninja/TRMM_MCP/releases/download/" + tag + "/release-manifest.json"},
			{Name: "release-manifest.sigstore.json", Size: int64(len(bundleBytes)), URL: "https://api.github.com/repos/coff33ninja/TRMM_MCP/releases/assets/12", BrowserDownloadURL: "https://github.com/coff33ninja/TRMM_MCP/releases/download/" + tag + "/release-manifest.sigstore.json"},
			{Name: manifest.Assets[0].Name, Size: manifest.Assets[0].Size, URL: "https://api.github.com/repos/coff33ninja/TRMM_MCP/releases/assets/13", BrowserDownloadURL: artifactURL},
		},
	}
	releaseBytes, err := json.Marshal([]apiRelease{release})
	if err != nil {
		t.Fatal(err)
	}
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/repos/coff33ninja/TRMM_MCP/releases":
			return response(http.StatusOK, releaseBytes), nil
		case "/repos/coff33ninja/TRMM_MCP/releases/assets/11":
			return response(http.StatusOK, manifestBytes), nil
		case "/repos/coff33ninja/TRMM_MCP/releases/assets/12":
			return response(http.StatusOK, bundleBytes), nil
		case "/repos/coff33ninja/TRMM_MCP/releases/assets/13":
			if tamperArtifact {
				return response(http.StatusOK, []byte("tamper!")), nil
			}
			return response(http.StatusOK, artifactBytes), nil
		default:
			return response(http.StatusNotFound, []byte("not found")), nil
		}
	})
	client := &Client{
		Repository: DefaultRepository,
		Token:      "test-token",
		HTTP:       &http.Client{Transport: transport},
		Verifier:   verifierStub{identity: expectedWorkflowIdentity(tag)},
		RunVersion: func(context.Context, string) ([]byte, error) {
			return []byte("trmm-mcp 1.2.3 (" + commit + ", build-time)"), nil
		},
	}
	return client, artifactBytes, commit
}

func TestLatestReleaseSelectsHighestSemVerNotAPIOrder(t *testing.T) {
	publishedLater := time.Date(2026, 12, 13, 14, 42, 0, 0, time.UTC)
	publishedEarlier := time.Date(2026, 12, 13, 14, 40, 0, 0, time.UTC)
	body, err := json.Marshal([]apiRelease{
		{TagName: "v0.1.0-rc.2.dev.9.1", Prerelease: true, PublishedAt: publishedLater},
		{TagName: "v0.1.0-rc.2.dev.10.1", Prerelease: true, PublishedAt: publishedEarlier},
		{TagName: "v0.1.0", Prerelease: false, PublishedAt: publishedLater},
	})
	if err != nil {
		t.Fatal(err)
	}
	client := &Client{
		Repository: DefaultRepository,
		APIBaseURL: "https://api.github.com",
		HTTP: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path != "/repos/"+DefaultRepository+"/releases" {
				return response(http.StatusNotFound, nil), nil
			}
			return response(http.StatusOK, body), nil
		})},
	}
	got, err := client.latestRelease(context.Background(), "prerelease")
	if err != nil {
		t.Fatal(err)
	}
	if got.TagName != "v0.1.0-rc.2.dev.10.1" {
		t.Fatalf("latest prerelease = %q, want highest SemVer v0.1.0-rc.2.dev.10.1", got.TagName)
	}
	stable, err := client.latestRelease(context.Background(), "stable")
	if err != nil {
		t.Fatal(err)
	}
	if stable.TagName != "v0.1.0" {
		t.Fatalf("latest stable = %q, want v0.1.0", stable.TagName)
	}
}

func TestPlanVerifiesManifestAndSelectsExactPlatformArtifact(t *testing.T) {
	client, _, commit := fixtureClient(t, false)
	plan, err := client.Plan(context.Background(), "stable", "windows", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if !plan.SignatureVerified || plan.SignerIdentity != expectedWorkflowIdentity("v1.2.3") {
		t.Fatalf("signature identity was not retained: %#v", plan)
	}
	if plan.Version != "1.2.3" || plan.Commit != commit || plan.Artifact.Format != "exe" {
		t.Fatalf("unexpected plan: %#v", plan)
	}
}

func TestStageRequiresExplicitApproval(t *testing.T) {
	client, _, _ := fixtureClient(t, false)
	plan, err := client.Plan(context.Background(), "stable", "windows", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Stage(context.Background(), plan, t.TempDir(), false); err == nil {
		t.Fatal("expected approval requirement")
	}
}

func TestStageWritesVerifiedBinaryAndProvenance(t *testing.T) {
	client, artifactBytes, _ := fixtureClient(t, false)
	plan, err := client.Plan(context.Background(), "stable", "windows", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Stage(context.Background(), plan, t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "staged-not-installed" || result.Version != "1.2.3" {
		t.Fatalf("unexpected stage result: %#v", result)
	}
	got, err := os.ReadFile(result.BinaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(artifactBytes) {
		t.Fatal("staged artifact bytes changed")
	}
	for _, path := range []string{result.ManifestPath, result.BundlePath, filepath.Join(result.StagingDir, "staged-update.json")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing provenance file %s: %v", path, err)
		}
	}
}

func TestStageRejectsCrossPlatformExecution(t *testing.T) {
	client, _, _ := fixtureClient(t, false)
	plan, err := client.Plan(context.Background(), "stable", "windows", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	client.RunVersion = nil
	if runtime.GOOS == "windows" {
		plan.OS = "linux"
	} else {
		plan.OS = "windows"
	}
	if _, err := client.Stage(context.Background(), plan, t.TempDir(), true); err == nil || !strings.Contains(err.Error(), "current host platform") {
		t.Fatalf("expected cross-platform staging refusal, got %v", err)
	}
}

func TestStageRejectsTamperedArtifactAndCleansStageDirectory(t *testing.T) {
	client, _, _ := fixtureClient(t, true)
	plan, err := client.Plan(context.Background(), "stable", "windows", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	if _, err := client.Stage(context.Background(), plan, dest, true); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected checksum failure, got %v", err)
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("failed staging left files behind: %#v", entries)
	}
}

func TestPlanRejectsSignatureAndWrongPlatform(t *testing.T) {
	client, _, _ := fixtureClient(t, false)
	client.Verifier = verifierStub{err: errors.New("bad signature")}
	if _, err := client.Plan(context.Background(), "stable", "windows", "amd64"); err == nil {
		t.Fatal("expected signature verification failure")
	}
	if _, err := client.Plan(context.Background(), "stable", "freebsd", "amd64"); err == nil {
		t.Fatal("expected unsupported platform failure")
	}
}

func TestExpectedWorkflowIdentityHandlesBothDevelopmentVersionForms(t *testing.T) {
	want := "https://github.com/coff33ninja/TRMM_MCP/.github/workflows/ci.yml@refs/heads/main"
	for _, tag := range []string{"v0.1.0-rc.2.dev.7.1", "v0.1.1-dev.7.1"} {
		if got := expectedWorkflowIdentity(tag); got != want {
			t.Fatalf("%s identity = %q, want %q", tag, got, want)
		}
	}
	if got := expectedWorkflowIdentity("v1.2.3"); !strings.Contains(got, "release.yml@refs/tags/v1.2.3") {
		t.Fatalf("stable identity = %q", got)
	}
}

func TestValidAssetAPIURLRejectsNonNumericAssetID(t *testing.T) {
	if validAssetAPIURL("https://api.github.com/repos/coff33ninja/TRMM_MCP/releases/assets/12/../13", DefaultRepository) {
		t.Fatal("path traversal in GitHub asset URL must be rejected")
	}
	if !validAssetAPIURL("https://api.github.com/repos/coff33ninja/TRMM_MCP/releases/assets/13", DefaultRepository) {
		t.Fatal("valid GitHub asset URL was rejected")
	}
}

func Example_expectedWorkflowIdentity() {
	fmt.Println(expectedWorkflowIdentity("v0.1.0-rc.2.dev.7.1"))
	// Output: https://github.com/coff33ninja/TRMM_MCP/.github/workflows/ci.yml@refs/heads/main
}
