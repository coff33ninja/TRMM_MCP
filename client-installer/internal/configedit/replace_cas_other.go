//go:build !windows && !linux

package configedit

import (
	"bytes"
	"fmt"
	"os"
)

func replaceFileCAS(source, destination string, expectedExists bool, expected []byte) (string, error) {
	current, err := os.ReadFile(destination)
	if !expectedExists {
		if err == nil {
			return "", fmt.Errorf("configuration appeared before replacement; refusing to overwrite")
		}
		if !os.IsNotExist(err) {
			return "", err
		}
	} else {
		if err != nil {
			return "", err
		}
		if !bytes.Equal(current, expected) {
			return "", fmt.Errorf("configuration changed before replacement; refusing to overwrite")
		}
	}
	// This fallback is optimistic rather than a filesystem compare-and-swap.
	// The remaining check-to-rename window is documented for non-Linux Unix.
	return "", replaceFile(source, destination)
}
