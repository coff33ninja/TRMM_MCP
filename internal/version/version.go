// Package version carries build metadata injected with -ldflags.
package version

import (
	"fmt"
	"strings"
)

var (
	// Version is the semantic version or development version of this build.
	Version = "dev"
	// Commit is the full or abbreviated Git revision.
	Commit = "unknown"
	// Date is the UTC build timestamp in RFC 3339 format.
	Date = "unknown"
	// Dirty reports whether the source tree had uncommitted changes at build time.
	Dirty = "unknown"
)

// String renders a concise, human-readable build identity.
func String() string {
	identity := []string{}
	if Commit != "" && Commit != "unknown" && Commit != "dev" {
		identity = append(identity, Commit)
	}
	if Date != "" && Date != "unknown" {
		identity = append(identity, Date)
	}
	if Dirty == "true" {
		identity = append(identity, "dirty")
	}
	if len(identity) == 0 {
		return fmt.Sprintf("trmm-mcp %s (development build)", Version)
	}
	return fmt.Sprintf("trmm-mcp %s (%s)", Version, strings.Join(identity, ", "))
}
