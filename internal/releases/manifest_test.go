package releases

import (
	"strings"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.1", -1}, {"v1.2.0", "1.1.9", 1}, {"1.0.0-rc.1", "1.0.0-rc.2", -1},
		{"1.0.0-rc.2", "1.0.0-rc.10", -1}, {"1.0.0-rc.2", "1.0.0", -1},
		{"1.0.0", "1.0.0-rc.9", 1}, {"1.0.0+build.1", "1.0.0+build.2", 0}, {"2.0.0", "2.0.0", 0},
		{"1.0.0-99999999999999999999", "1.0.0-100000000000000000000", -1},
		{"999999999999999999999999.0.0", "1000000000000000000000000.0.0", -1},
	}
	for _, tt := range tests {
		got, err := CompareVersions(tt.a, tt.b)
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("%s vs %s=%d want %d", tt.a, tt.b, got, tt.want)
		}
	}
}
func TestCompareVersionsRejectsInvalid(t *testing.T) {
	for _, v := range []string{"", "1.2", "01.2.3", "1.2.3-", "1.0.0-01", "1.0.0-rc..1", "1.0.0+bad?", "x.y.z"} {
		if _, err := CompareVersions(v, "1.0.0"); err == nil {
			t.Errorf("accepted %q", v)
		}
	}
}
func TestManifestValidate(t *testing.T) {
	m := Manifest{SchemaVersion: 1, Project: "agent-systems-bridge", Component: "core", Version: "1.2.3", Channel: "stable", Tag: "v1.2.3", Commit: strings.Repeat("a", 40), PublishedAt: time.Now(), Source: "https://github.com/coff33ninja/TRMM_MCP", ReleaseURL: "https://github.com/coff33ninja/TRMM_MCP/releases/tag/v1.2.3", ChangelogURL: "https://github.com/coff33ninja/TRMM_MCP/blob/main/CHANGELOG.md", Assets: []Artifact{{Name: "app.exe", Format: "exe", URL: "https://github.com/coff33ninja/TRMM_MCP/releases/download/v1.2.3/app.exe", Size: 10, SHA256: strings.Repeat("a", 64)}}}
	if err := m.Validate("v1.2.3"); err != nil {
		t.Fatal(err)
	}
	if err := m.Validate("v1.2.4"); err == nil {
		t.Fatal("expected tag mismatch")
	}
	m.Assets[0].SHA256 = "bad"
	if err := m.Validate("v1.2.3"); err == nil {
		t.Fatal("expected invalid checksum")
	}
}
func TestBuildManifest(t *testing.T) {
	published := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	r := Release{TagName: "v0.1.0-rc.2", Prerelease: true, PublishedAt: published, HTMLURL: "https://github.com/coff33ninja/TRMM_MCP/releases/tag/v0.1.0-rc.2", Body: "Candidate notes", Assets: []Asset{
		{Name: "trmm-mcp_0.1.0-rc.2_windows_amd64.zip", Size: 123, BrowserDownloadURL: "https://github.com/coff33ninja/TRMM_MCP/releases/download/v0.1.0-rc.2/trmm-mcp_0.1.0-rc.2_windows_amd64.zip"},
		{Name: "trmm-mcp_0.1.0-rc.2_linux_arm64.tar.gz", Size: 456, BrowserDownloadURL: "https://github.com/coff33ninja/TRMM_MCP/releases/download/v0.1.0-rc.2/trmm-mcp_0.1.0-rc.2_linux_arm64.tar.gz"},
		{Name: "checksums.txt"},
	}}
	checksums := strings.Repeat("a", 64) + "  trmm-mcp_0.1.0-rc.2_windows_amd64.zip\n" + strings.Repeat("b", 64) + "  trmm-mcp_0.1.0-rc.2_linux_arm64.tar.gz\n"
	m, err := BuildManifest(DefaultRepository, r, strings.Repeat("c", 40), checksums)
	if err != nil {
		t.Fatal(err)
	}
	if m.Channel != "prerelease" || len(m.Assets) != 2 {
		t.Fatalf("unexpected manifest: %+v", m)
	}
	if m.Assets[0].OS != "windows" || m.Assets[0].Arch != "amd64" || m.Assets[1].Format != "tar.gz" {
		t.Fatalf("platform mapping failed: %+v", m.Assets)
	}
	if _, err := BuildManifest(DefaultRepository, r, strings.Repeat("c", 40), ""); err == nil {
		t.Fatal("expected missing checksum to fail")
	}
}

func TestBuildManifestMapsNativePackagesAndBinaries(t *testing.T) {
	names := []string{
		"trmm-mcp_1.2.3_windows_amd64.exe",
		"trmm-mcp_1.2.3_linux_amd64",
		"trmm-mcp_1.2.3_linux_amd64.deb",
		"trmm-mcp_1.2.3_linux_arm64.rpm",
		"trmm-mcp_1.2.3_windows_amd64.msi",
		"trmm-mcp_1.2.3_darwin_arm64",
		"trmm-mcp_1.2.3_linux_amd64.flatpak",
		"trmm-mcp_1.2.3_linux_arm64.flatpak",
		"trmm-mcp_1.2.3_darwin_amd64.pkg",
	}
	release := Release{
		TagName: "v1.2.3", PublishedAt: time.Now(),
		HTMLURL: "https://github.com/coff33ninja/TRMM_MCP/releases/tag/v1.2.3",
		Assets:  make([]Asset, 0, len(names)),
	}
	var checksums strings.Builder
	for i, name := range names {
		release.Assets = append(release.Assets, Asset{
			Name: name, Size: int64(i + 1),
			BrowserDownloadURL: "https://github.com/coff33ninja/TRMM_MCP/releases/download/v1.2.3/" + name,
		})
		checksums.WriteString(strings.Repeat("a", 64) + "  " + name + "\n")
	}
	manifest, err := BuildManifest(DefaultRepository, release, strings.Repeat("b", 40), checksums.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Assets) != len(names) {
		t.Fatalf("got %d artifacts, want %d", len(manifest.Assets), len(names))
	}
	if manifest.Assets[0].OS != "windows" || manifest.Assets[0].Arch != "amd64" || manifest.Assets[0].Format != "exe" {
		t.Fatalf("Windows executable not mapped: %+v", manifest.Assets[0])
	}
	if manifest.Assets[1].Format != "binary" || manifest.Assets[1].OS != "linux" {
		t.Fatalf("Linux binary not mapped: %+v", manifest.Assets[1])
	}
	if manifest.Assets[2].Format != "deb" || manifest.Assets[3].Format != "rpm" || manifest.Assets[4].Format != "msi" || manifest.Assets[5].OS != "darwin" || manifest.Assets[6].OS != "linux" || manifest.Assets[6].Arch != "amd64" || manifest.Assets[6].Format != "flatpak" || manifest.Assets[7].Arch != "arm64" || manifest.Assets[7].Format != "flatpak" || manifest.Assets[8].OS != "darwin" || manifest.Assets[8].Arch != "amd64" || manifest.Assets[8].Format != "pkg" {
		t.Fatalf("native package mapping failed: %+v", manifest.Assets)
	}
}
