package releases

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const DefaultRepository = "coff33ninja/TRMM_MCP"

type Asset struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	APIURL             string `json:"url"`
	BrowserDownloadURL string `json:"browser_download_url"`
	ContentType        string `json:"content_type"`
}
type Release struct {
	TagName         string    `json:"tag_name"`
	Name            string    `json:"name"`
	Body            string    `json:"body"`
	Draft           bool      `json:"draft"`
	Prerelease      bool      `json:"prerelease"`
	CreatedAt       time.Time `json:"created_at"`
	PublishedAt     time.Time `json:"published_at"`
	HTMLURL         string    `json:"html_url"`
	TargetCommitish string    `json:"target_commitish"`
	Assets          []Asset   `json:"assets"`
}
type Client struct {
	repository, token, baseURL string
	http                       *http.Client
}

func NewClient(repository, token string) *Client {
	return NewClientWithHTTP(repository, token, "https://api.github.com", &http.Client{Timeout: 12 * time.Second})
}

// NewClientWithHTTP allows tests and controlled deployments to provide an API
// endpoint and HTTP client. Production defaults should use NewClient.
func NewClientWithHTTP(repository, token, baseURL string, httpClient *http.Client) *Client {
	repository = strings.Trim(strings.TrimSpace(repository), "/")
	if repository == "" {
		repository = DefaultRepository
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api.github.com"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 12 * time.Second}
	}
	return &Client{repository: repository, token: strings.TrimSpace(token), baseURL: strings.TrimRight(baseURL, "/"), http: httpClient}
}
func validRepository(repository string) bool {
	parts := strings.Split(repository, "/")
	if len(parts) != 2 {
		return false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return false
		}
		for _, r := range part {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.') {
				return false
			}
		}
	}
	return true
}

func (c *Client) List(ctx context.Context, limit int) ([]Release, error) {
	if limit < 1 || limit > 100 {
		return nil, fmt.Errorf("release limit must be between 1 and 100")
	}
	var rs []Release
	if err := c.getJSON(ctx, fmt.Sprintf("/repos/%s/releases?per_page=%d", c.repository, limit), &rs); err != nil {
		return nil, err
	}
	out := make([]Release, 0, len(rs))
	for _, r := range rs {
		if !r.Draft {
			out = append(out, r)
		}
	}
	return out, nil
}
func (c *Client) Get(ctx context.Context, tag string) (Release, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" || strings.ContainsAny(tag, "/?#") {
		return Release{}, fmt.Errorf("a valid release tag is required")
	}
	var r Release
	if err := c.getJSON(ctx, "/repos/"+c.repository+"/releases/tags/"+url.PathEscape(tag), &r); err != nil {
		return Release{}, err
	}
	if r.Draft {
		return Release{}, fmt.Errorf("release %s is not published", tag)
	}
	return r, nil
}
func (c *Client) Manifest(ctx context.Context, r Release) (Manifest, error) {
	for _, a := range r.Assets {
		if a.Name != "release-manifest.json" {
			continue
		}
		if a.APIURL == "" {
			return Manifest{}, fmt.Errorf("release manifest asset has no API URL")
		}
		assetURL, err := url.Parse(a.APIURL)
		if err != nil {
			return Manifest{}, fmt.Errorf("invalid release manifest API URL")
		}
		baseURL, err := url.Parse(c.baseURL)
		if err != nil || assetURL.Scheme != baseURL.Scheme || !strings.EqualFold(assetURL.Host, baseURL.Host) ||
			!strings.HasPrefix(assetURL.Path, "/repos/"+c.repository+"/releases/assets/") {
			return Manifest{}, fmt.Errorf("release manifest API URL is outside the configured GitHub repository")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL.String(), nil)
		if err != nil {
			return Manifest{}, err
		}
		req.Header.Set("Accept", "application/octet-stream")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		req.Header.Set("User-Agent", "trmm-mcp-release-client")
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return Manifest{}, fmt.Errorf("download release manifest: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return Manifest{}, fmt.Errorf("download release manifest: GitHub returned HTTP %d", resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
		if err != nil {
			return Manifest{}, err
		}
		if len(data) > 1<<20 {
			return Manifest{}, fmt.Errorf("release manifest exceeds 1 MiB")
		}
		var m Manifest
		if err := json.Unmarshal(data, &m); err != nil {
			return Manifest{}, fmt.Errorf("decode release manifest: %w", err)
		}
		if err := m.Validate(r.TagName); err != nil {
			return Manifest{}, err
		}
		expectedChannel := "stable"
		if r.Prerelease {
			expectedChannel = "prerelease"
		}
		if m.Channel != expectedChannel {
			return Manifest{}, fmt.Errorf("release manifest channel %q does not match GitHub release channel %q", m.Channel, expectedChannel)
		}
		return m, nil
	}
	return Manifest{}, fmt.Errorf("release %s does not contain release-manifest.json", r.TagName)
}
func (c *Client) getJSON(ctx context.Context, path string, dst any) error {
	if !validRepository(c.repository) {
		return fmt.Errorf("invalid GitHub repository identifier")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "trmm-mcp-release-client")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("query GitHub releases: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		switch resp.StatusCode {
		case 404:
			return fmt.Errorf("GitHub release was not found (repository may be private; configure TRMM_RELEASE_GITHUB_TOKEN for read access)")
		case 403, 429:
			return fmt.Errorf("GitHub release API rate limit or access restriction (HTTP %d)", resp.StatusCode)
		default:
			return fmt.Errorf("GitHub release API returned HTTP %d", resp.StatusCode)
		}
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, 4<<20))
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode GitHub release response: %w", err)
	}
	return nil
}

type parsedVersion struct {
	core [3]string
	pre  []string
}

func CompareVersions(a, b string) (int, error) {
	pa, e := parseVersion(a)
	if e != nil {
		return 0, e
	}
	pb, e := parseVersion(b)
	if e != nil {
		return 0, e
	}
	for i := range pa.core {
		if len(pa.core[i]) < len(pb.core[i]) {
			return -1, nil
		}
		if len(pa.core[i]) > len(pb.core[i]) {
			return 1, nil
		}
		if pa.core[i] < pb.core[i] {
			return -1, nil
		}
		if pa.core[i] > pb.core[i] {
			return 1, nil
		}
	}
	if len(pa.pre) == 0 && len(pb.pre) == 0 {
		return 0, nil
	}
	if len(pa.pre) == 0 {
		return 1, nil
	}
	if len(pb.pre) == 0 {
		return -1, nil
	}
	for i := 0; i < len(pa.pre) && i < len(pb.pre); i++ {
		x, y := pa.pre[i], pb.pre[i]
		xNumeric, yNumeric := numericIdentifier(x), numericIdentifier(y)
		switch {
		case xNumeric && yNumeric:
			if len(x) < len(y) {
				return -1, nil
			}
			if len(x) > len(y) {
				return 1, nil
			}
			if x < y {
				return -1, nil
			}
			if x > y {
				return 1, nil
			}
		case xNumeric:
			return -1, nil
		case yNumeric:
			return 1, nil
		default:
			if x < y {
				return -1, nil
			}
			if x > y {
				return 1, nil
			}
		}
	}
	if len(pa.pre) < len(pb.pre) {
		return -1, nil
	}
	if len(pa.pre) > len(pb.pre) {
		return 1, nil
	}
	return 0, nil
}
func parseVersion(s string) (parsedVersion, error) {
	var p parsedVersion
	original := strings.TrimSpace(s)
	s = strings.TrimPrefix(original, "v")
	if s == "" {
		return p, fmt.Errorf("invalid semantic version %q", original)
	}
	if strings.Count(s, "+") > 1 {
		return p, fmt.Errorf("invalid semantic version %q", original)
	}
	coreAndPre := s
	if buildParts := strings.SplitN(s, "+", 2); len(buildParts) == 2 {
		if !validIdentifiers(buildParts[1], false) {
			return p, fmt.Errorf("invalid semantic version %q", original)
		}
		coreAndPre = buildParts[0]
	}
	parts := strings.SplitN(coreAndPre, "-", 2)
	core := strings.Split(parts[0], ".")
	if len(core) != 3 {
		return p, fmt.Errorf("invalid semantic version %q", original)
	}
	for i, x := range core {
		if !numericIdentifier(x) || (len(x) > 1 && x[0] == '0') {
			return p, fmt.Errorf("invalid semantic version %q", original)
		}
		p.core[i] = x
	}
	if len(parts) == 2 {
		if !validIdentifiers(parts[1], true) {
			return p, fmt.Errorf("invalid semantic version %q", original)
		}
		p.pre = strings.Split(parts[1], ".")
	}
	return p, nil
}

func validIdentifiers(value string, prerelease bool) bool {
	if value == "" {
		return false
	}
	for _, id := range strings.Split(value, ".") {
		if id == "" {
			return false
		}
		numeric := true
		for _, r := range id {
			if !((r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '-') {
				return false
			}
			if r < '0' || r > '9' {
				numeric = false
			}
		}
		if prerelease && numeric && len(id) > 1 && id[0] == '0' {
			return false
		}
	}
	return true
}

func numericIdentifier(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
