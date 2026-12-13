//go:build windows

package update

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// isMSIManagedInstall fails closed if the current-user or machine uninstall
// registry cannot be inspected. The current MSI is per-user, but checking both
// hives also protects future machine-wide packaging.
func isMSIManagedInstall(installPath string) (bool, error) {
	roots := []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE}
	for _, root := range roots {
		key, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, registry.READ)
		if err == registry.ErrNotExist {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("open uninstall registry: %w", err)
		}
		names, readErr := key.ReadSubKeyNames(-1)
		_ = key.Close()
		if readErr != nil {
			return false, fmt.Errorf("enumerate uninstall registry: %w", readErr)
		}
		for _, name := range names {
			entry, openErr := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\Uninstall\`+name, registry.READ)
			if openErr != nil {
				continue
			}
			displayName, _, valueErr := entry.GetStringValue("DisplayName")
			_ = entry.Close()
			if valueErr == nil && strings.EqualFold(strings.TrimSpace(displayName), "trmm-mcp") {
				return true, nil
			}
		}
	}
	_ = installPath // retained in the interface for future exact InstallLocation matching
	return false, nil
}
