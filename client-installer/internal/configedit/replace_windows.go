//go:build windows

package configedit

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32MoveFileEx      = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")
	advapi32GetFileSecurity = syscall.NewLazyDLL("advapi32.dll").NewProc("GetFileSecurityW")
	advapi32SetFileSecurity = syscall.NewLazyDLL("advapi32.dll").NewProc("SetFileSecurityW")
)

func replaceFile(source, destination string) error {
	if err := preserveFileDACL(source, destination); err != nil {
		return fmt.Errorf("preserve destination DACL: %w", err)
	}
	src, err := syscall.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	dst, err := syscall.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	const moveFileReplaceExisting = 0x1
	const moveFileWriteThrough = 0x8
	result, _, callErr := kernel32MoveFileEx.Call(
		uintptr(unsafe.Pointer(src)),
		uintptr(unsafe.Pointer(dst)),
		moveFileReplaceExisting|moveFileWriteThrough,
	)
	if result == 0 {
		return fmt.Errorf("MoveFileExW failed: %w", callErr)
	}
	return nil
}

// preserveFileDACL copies the existing target's DACL to the replacement before
// the rename. Failure is fatal so a restrictive ACL is never silently widened.
func preserveFileDACL(source, destination string) error {
	if _, err := os.Lstat(destination); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	path, err := syscall.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	const daclSecurityInformation = 0x00000004
	var needed uint32
	result, _, callErr := advapi32GetFileSecurity.Call(
		uintptr(unsafe.Pointer(path)), daclSecurityInformation, 0, 0, uintptr(unsafe.Pointer(&needed)),
	)
	if result == 0 && needed == 0 {
		return fmt.Errorf("GetFileSecurityW size query failed: %w", callErr)
	}
	descriptor := make([]byte, needed)
	result, _, callErr = advapi32GetFileSecurity.Call(
		uintptr(unsafe.Pointer(path)), daclSecurityInformation,
		uintptr(unsafe.Pointer(&descriptor[0])), uintptr(needed), uintptr(unsafe.Pointer(&needed)),
	)
	if result == 0 {
		return fmt.Errorf("GetFileSecurityW failed: %w", callErr)
	}
	target, err := syscall.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	result, _, callErr = advapi32SetFileSecurity.Call(
		uintptr(unsafe.Pointer(target)), daclSecurityInformation, uintptr(unsafe.Pointer(&descriptor[0])),
	)
	if result == 0 {
		return fmt.Errorf("SetFileSecurityW failed: %w", callErr)
	}
	return nil
}

func syncDirectory(string) error { return nil }
