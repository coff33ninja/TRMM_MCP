// Package handbook exposes the curated Tactical RMM handbook embedded in trmm-mcp.
package handbook

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

// Revision is incremented whenever embedded handbook content changes materially.
const Revision = "8"

//go:embed *.md
var files embed.FS

// Sections returns the stable, user-facing handbook section identifiers.
func Sections() []string {
	return []string{"index", "tool-map", "upstream-api"}
}

// Read returns one allowlisted handbook section. Arbitrary paths are never
// accepted, so callers cannot use this package to read files outside the embed.
func Read(section string) (string, error) {
	var name string
	switch strings.ToLower(strings.TrimSpace(section)) {
	case "", "index":
		name = "INDEX.md"
	case "tool-map", "tool_map":
		name = "TOOL_MAP.md"
	case "upstream-api", "upstream_api":
		name = "UPSTREAM_API.md"
	default:
		return "", fmt.Errorf("unknown handbook section %q; available sections: %s", section, strings.Join(Sections(), ", "))
	}
	data, err := files.ReadFile(name)
	if err != nil {
		return "", fmt.Errorf("read embedded handbook section %q: %w", section, err)
	}
	return string(data), nil
}

// Files lists the Markdown files embedded in this handbook package.
func Files() ([]string, error) {
	matches, err := fs.Glob(files, "*.md")
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	return matches, nil
}
