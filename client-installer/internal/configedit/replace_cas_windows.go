//go:build windows

package configedit

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var kernel32ReplaceFile = syscall.NewLazyDLL("kernel32.dll").NewProc("ReplaceFileW")

// replaceFileCAS uses ReplaceFileW's atomic displaced-file backup. The file
// found at the destination at the instant of replacement is retained until its
// exact bytes have been checked against the caller's snapshot.
func replaceFileCAS(source, destination string, expectedExists bool, expected []byte) (string, error) {
	src, err := syscall.UTF16PtrFromString(source)
	if err != nil {
		return "", err
	}
	dst, err := syscall.UTF16PtrFromString(destination)
	if err != nil {
		return "", err
	}

	const writeThrough = 0x8
	if !expectedExists {
		// No REPLACE_EXISTING flag: a file created by another process after the
		// snapshot causes this operation to fail rather than be overwritten.
		result, _, callErr := kernel32MoveFileEx.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(dst)), writeThrough)
		if result == 0 {
			return "", fmt.Errorf("MoveFileExW no-replace failed: %w", callErr)
		}
		return "", nil
	}

	placeholder, err := os.CreateTemp(filepath.Dir(destination), ".trmm-mcp-displaced-*.tmp")
	if err != nil {
		return "", err
	}
	displaced := placeholder.Name()
	if err := placeholder.Close(); err != nil {
		_ = os.Remove(displaced)
		return "", err
	}
	if err := os.Remove(displaced); err != nil {
		return "", err
	}

	displacedPtr, err := syscall.UTF16PtrFromString(displaced)
	if err != nil {
		return "", err
	}
	result, _, callErr := kernel32ReplaceFile.Call(
		uintptr(unsafe.Pointer(dst)), uintptr(unsafe.Pointer(src)),
		uintptr(unsafe.Pointer(displacedPtr)), 0, 0, 0,
	)
	if result == 0 {
		return "", fmt.Errorf("ReplaceFileW failed: %w", callErr)
	}

	actual, err := readDisplacedRegular(displaced)
	if err != nil {
		return displaced, fmt.Errorf("replacement completed but displaced configuration could not be verified; preserve %s: %w", displaced, err)
	}
	if !bytes.Equal(actual, expected) {
		return displaced, fmt.Errorf("concurrent configuration change detected at replacement; displaced version preserved at %s", displaced)
	}
	if err := os.Remove(displaced); err != nil {
		return displaced, fmt.Errorf("replacement succeeded but verified displaced file could not be removed (%s): %w", displaced, err)
	}
	return "", nil
}
