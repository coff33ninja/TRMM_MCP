// Package version carries build metadata injected with -ldflags.
package version

import "fmt"

var (
	// Version is the release version.
	Version = "0.1.0"
	// Commit is the git revision.
	Commit = "dev"
	// Date is the build date.
	Date = "unknown"
)

// String renders a single build identification line.
func String() string {
	if Commit == "" || Commit == "dev" {
		return fmt.Sprintf("trmm-mcp %s", Version)
	}
	return fmt.Sprintf("trmm-mcp %s (%s, %s)", Version, Commit, Date)
}
