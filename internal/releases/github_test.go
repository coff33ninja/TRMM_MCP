package releases

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestListSendsOptionalBearerTokenAndFiltersDrafts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo/releases" {
			t.Errorf("path=%s", r.URL.Path)
		}
		if r.URL.Query().Get("per_page") != "5" {
			t.Errorf("per_page=%s", r.URL.Query().Get("per_page"))
		}
		if r.Header.Get("Authorization") != "Bearer read-token" {
			t.Errorf("missing token")
		}
		_ = json.NewEncoder(w).Encode([]Release{{TagName: "v1.0.0"}, {TagName: "v1.1.0", Draft: true}})
	}))
	defer srv.Close()
	c := NewClient("owner/repo", "read-token")
	c.baseURL = srv.URL
	c.http = srv.Client()
	rs, err := c.List(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 1 || rs[0].TagName != "v1.0.0" {
		t.Fatalf("unexpected releases: %+v", rs)
	}
}
func TestListRejectsInvalidLimit(t *testing.T) {
	c := NewClient("owner/repo", "")
	if _, err := c.List(context.Background(), 101); err == nil {
		t.Fatal("expected invalid limit error")
	}
}
func TestGetRejectsUnsafeTag(t *testing.T) {
	c := NewClient("owner/repo", "")
	if _, err := c.Get(context.Background(), "../../secret"); err == nil {
		t.Fatal("expected invalid tag error")
	}
}
func TestGetReportsPrivateRepositoryAccessHint(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	c := NewClient("owner/repo", "")
	c.baseURL = srv.URL
	c.http = srv.Client()
	_, err := c.Get(context.Background(), "v1.0.0")
	if err == nil || !contains(err.Error(), "TRMM_RELEASE_GITHUB_TOKEN") {
		t.Fatalf("expected private repository hint, got %v", err)
	}
}
func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestManifestDownloadsOnlyFromConfiguredGitHubAPIHost(t *testing.T) {
	manifest := Manifest{
		SchemaVersion: 1, Project: "agent-systems-bridge", Component: "core",
		Version: "1.2.3", Channel: "stable", Tag: "v1.2.3",
		Commit:       "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		PublishedAt:  time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC),
		Source:       "https://github.com/owner/repo",
		ReleaseURL:   "https://github.com/owner/repo/releases/tag/v1.2.3",
		ChangelogURL: "https://github.com/owner/repo/blob/main/CHANGELOG.md",
		Assets:       []Artifact{{Name: "app.exe", Format: "exe", URL: "https://github.com/owner/repo/releases/download/v1.2.3/app.exe", SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo/releases/assets/7" {
			t.Errorf("unexpected asset path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer read-token" {
			t.Error("asset request did not include configured read token")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(manifest)
	}))
	defer server.Close()
	client := NewClientWithHTTP("owner/repo", "read-token", server.URL, server.Client())
	release := Release{TagName: "v1.2.3", Assets: []Asset{{Name: "release-manifest.json", APIURL: server.URL + "/repos/owner/repo/releases/assets/7"}}}
	got, err := client.Manifest(context.Background(), release)
	if err != nil {
		t.Fatal(err)
	}
	if got.Tag != release.TagName {
		t.Fatalf("manifest tag = %s", got.Tag)
	}
	release.Assets[0].APIURL = "https://evil.example/steal"
	if _, err := client.Manifest(context.Background(), release); err == nil {
		t.Fatal("expected external manifest API URL to be rejected")
	}
}
