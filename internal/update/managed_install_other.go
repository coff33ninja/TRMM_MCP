//go:build !windows

package update

func isMSIManagedInstall(string) (bool, error) {
	return false, nil
}
