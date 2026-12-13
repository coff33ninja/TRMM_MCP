//go:build !windows

package cliadapter

import "os"

func replaceFile(source, destination string) error {
	return os.Rename(source, destination)
}
