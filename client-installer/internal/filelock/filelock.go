package filelock

import (
	"fmt"
	"os"
	"path/filepath"
)

// Acquire serializes cooperating installer transactions targeting the same file.
// The lock file is intentionally persistent: deleting it can split waiters across
// different inodes and defeat mutual exclusion.
func Acquire(target string) (func() error, error) {
	if !filepath.IsAbs(target) {
		return nil, fmt.Errorf("lock target must be an absolute path")
	}
	lockPath := filepath.Clean(target) + ".trmm-mcp.lock"
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open transaction lock: %w", err)
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("acquire transaction lock: %w", err)
	}
	return func() error {
		unlockErr := unlockFile(f)
		closeErr := f.Close()
		if unlockErr != nil {
			return unlockErr
		}
		return closeErr
	}, nil
}
