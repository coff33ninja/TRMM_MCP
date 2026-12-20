//go:build linux

package configedit

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func replaceFileCAS(source, destination string, expectedExists bool, expected []byte) (string, error) {
	flag := uint(unix.RENAME_NOREPLACE)
	if expectedExists {
		flag = unix.RENAME_EXCHANGE
	}
	if err := unix.Renameat2(unix.AT_FDCWD, source, unix.AT_FDCWD, destination, flag); err != nil {
		return "", fmt.Errorf("renameat2 compare-and-swap replacement failed (filesystem must support RENAME_EXCHANGE/RENAME_NOREPLACE): %w", err)
	}
	if !expectedExists {
		return "", nil
	}

	// RENAME_EXCHANGE leaves the exact displaced inode at source. Never delete
	// it until its bytes have been checked against the original snapshot.
	actual, err := readDisplacedRegular(source)
	if err != nil {
		return source, fmt.Errorf("replacement completed but displaced configuration could not be verified; preserve %s: %w", source, err)
	}
	if !bytes.Equal(actual, expected) {
		conflict := filepath.Join(filepath.Dir(destination), ".trmm-mcp-concurrent-"+filepath.Base(source))
		if renameErr := os.Rename(source, conflict); renameErr != nil {
			return source, fmt.Errorf("concurrent configuration change detected; displaced version remains at %s (could not rename to conflict file: %v)", source, renameErr)
		}
		return conflict, fmt.Errorf("concurrent configuration change detected at replacement; displaced version preserved at %s", conflict)
	}
	if err := os.Remove(source); err != nil {
		return source, fmt.Errorf("replacement succeeded but verified displaced file could not be removed (%s): %w", source, err)
	}
	return "", nil
}
