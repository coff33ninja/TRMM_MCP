package releases

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Manifest is the stable, machine-readable release contract published beside
// each release's downloadable artifacts.
type Manifest struct {
	SchemaVersion int        `json:"schema_version"`
	Project       string     `json:"project"`
	Component     string     `json:"component"`
	Version       string     `json:"version"`
	Channel       string     `json:"channel"`
	Tag           string     `json:"tag"`
	Commit        string     `json:"commit"`
	PublishedAt   time.Time  `json:"published_at"`
	Source        string     `json:"source"`
	ReleaseURL    string     `json:"release_url"`
	ChangelogURL  string     `json:"changelog_url"`
	Notes         string     `json:"notes"`
	Assets        []Artifact `json:"assets"`
}

// Artifact identifies one immutable release artifact and its digest.
type Artifact struct {
	Name   string `json:"name"`
	Format string `json:"format"`
	OS     string `json:"os,omitempty"`
	Arch   string `json:"arch,omitempty"`
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

var platformArtifact = regexp.MustCompile(`_(windows|linux|darwin)_(amd64|arm64)(?:\.(exe|zip|tar\.gz|deb|rpm|msi|pkg|flatpak))?$`)

// BuildManifest combines the exact GitHub release metadata with GoReleaser's
// checksum file. Every published artifact must have a checksum entry.
func BuildManifest(repository string, release Release, commit, checksumText string) (Manifest, error) {
	repository = strings.Trim(strings.TrimSpace(repository), "/")
	if repository == "" || release.TagName == "" || commit == "" {
		return Manifest{}, fmt.Errorf("repository, release tag and commit are required")
	}
	hashes := make(map[string]string)
	for _, line := range strings.Split(checksumText, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		hashes[name] = strings.ToLower(fields[0])
	}
	m := Manifest{
		SchemaVersion: 1,
		Project:       "agent-systems-bridge",
		Component:     "core-mcp",
		Version:       strings.TrimPrefix(release.TagName, "v"),
		Channel:       "stable",
		Tag:           release.TagName,
		Commit:        commit,
		PublishedAt:   release.PublishedAt,
		Source:        "https://github.com/" + repository,
		ReleaseURL:    release.HTMLURL,
		ChangelogURL:  "https://github.com/" + repository + "/blob/" + commit + "/CHANGELOG.md",
		Notes:         release.Body,
	}
	if release.Prerelease {
		m.Channel = "prerelease"
	}
	for _, asset := range release.Assets {
		if asset.Name == "checksums.txt" || asset.Name == "release-manifest.json" {
			continue
		}
		digest, ok := hashes[asset.Name]
		if !ok {
			return Manifest{}, fmt.Errorf("checksums.txt has no entry for release asset %s", asset.Name)
		}
		entry := Artifact{
			Name:   asset.Name,
			Format: artifactFormat(asset.Name),
			URL:    asset.BrowserDownloadURL,
			Size:   asset.Size,
			SHA256: digest,
		}
		if match := platformArtifact.FindStringSubmatch(asset.Name); match != nil {
			entry.OS, entry.Arch = match[1], match[2]
			if match[3] != "" {
				entry.Format = match[3]
			} else {
				entry.Format = "binary"
			}
		}
		m.Assets = append(m.Assets, entry)
	}
	if err := m.Validate(release.TagName); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func artifactFormat(name string) string {
	if strings.HasSuffix(name, ".tar.gz") {
		return "tar.gz"
	}
	ext := filepath.Ext(name)
	if ext == "" {
		return "binary"
	}
	return strings.TrimPrefix(ext, ".")
}

// Validate checks the manifest schema and binding to the release tag.
func (m Manifest) Validate(expectedTag string) error {
	if m.SchemaVersion != 1 {
		return fmt.Errorf("unsupported release manifest schema_version %d", m.SchemaVersion)
	}
	if m.Project == "" || m.Component == "" || m.Version == "" || m.Tag == "" || m.Source == "" || m.ReleaseURL == "" || m.Commit == "" {
		return fmt.Errorf("release manifest is missing required project, version, source or release fields")
	}
	if m.Tag != expectedTag || strings.TrimPrefix(m.Version, "v") != strings.TrimPrefix(expectedTag, "v") {
		return fmt.Errorf("release manifest version/tag does not match GitHub release tag %s", expectedTag)
	}
	if len(m.Commit) != 40 {
		return fmt.Errorf("release manifest commit must be a full 40-character Git SHA")
	}
	for _, r := range m.Commit {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return fmt.Errorf("release manifest commit is not a valid Git SHA")
		}
	}
	if _, err := CompareVersions(m.Version, m.Version); err != nil {
		return fmt.Errorf("release manifest version is not valid SemVer: %w", err)
	}
	if m.Channel != "stable" && m.Channel != "prerelease" {
		return fmt.Errorf("release manifest has invalid channel %q", m.Channel)
	}
	if m.PublishedAt.IsZero() {
		return fmt.Errorf("release manifest is missing published_at")
	}
	if err := validateGitHubURL(m.Source); err != nil {
		return fmt.Errorf("invalid source URL: %w", err)
	}
	if err := validateGitHubURL(m.ReleaseURL); err != nil {
		return fmt.Errorf("invalid release URL: %w", err)
	}
	if err := validateGitHubURL(m.ChangelogURL); err != nil {
		return fmt.Errorf("invalid changelog URL: %w", err)
	}
	if len(m.Assets) == 0 {
		return fmt.Errorf("release manifest contains no artifacts")
	}
	seen := make(map[string]bool, len(m.Assets))
	for _, asset := range m.Assets {
		if asset.Name == "" || asset.Format == "" || asset.URL == "" || asset.Size < 0 || len(asset.SHA256) != 64 {
			return fmt.Errorf("release manifest contains an incomplete artifact entry")
		}
		if filepath.Base(asset.Name) != asset.Name || strings.ContainsAny(asset.Name, "/\\") || seen[asset.Name] {
			return fmt.Errorf("release manifest contains an unsafe or duplicate artifact name")
		}
		seen[asset.Name] = true
		if err := validateGitHubURL(asset.URL); err != nil {
			return fmt.Errorf("artifact %s has an invalid URL: %w", asset.Name, err)
		}
		for _, r := range asset.SHA256 {
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
				return fmt.Errorf("artifact %s has invalid SHA-256", asset.Name)
			}
		}
	}
	return nil
}

func validateGitHubURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.User != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") {
		return fmt.Errorf("URL must use HTTPS on github.com")
	}
	return nil
}
