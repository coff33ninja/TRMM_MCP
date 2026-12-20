package configedit

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/coff33ninja/trmm-mcp/client-installer/internal/filelock"
)

type Transaction struct {
	SchemaVersion  int    `json:"schema_version"`
	ConfigPath     string `json:"config_path"`
	BackupPath     string `json:"backup_path"`
	OriginalExists bool   `json:"original_exists"`
	OriginalMode   uint32 `json:"original_mode,omitempty"`
	OriginalBase64 string `json:"original_base64,omitempty"`
	AppliedSHA256  string `json:"applied_sha256"`
	CreatedAt      string `json:"created_at"`
}

type ApplyResult struct {
	ConfigPath string `json:"config_path"`
	BackupPath string `json:"backup_path"`
	SHA256     string `json:"sha256"`
	Status     string `json:"status"`
}

func Apply(path, backupPath, name, command string, args []string) (ApplyResult, error) {
	return ApplyWithEnv(path, backupPath, name, command, args, nil)
}

func ApplyWithEnv(path, backupPath, name, command string, args []string, env map[string]string) (ApplyResult, error) {
	if !filepath.IsAbs(path) || !filepath.IsAbs(backupPath) {
		return ApplyResult{}, fmt.Errorf("configuration and backup paths must be absolute")
	}
	path, backupPath = filepath.Clean(path), filepath.Clean(backupPath)
	if samePath(path, backupPath) {
		return ApplyResult{}, fmt.Errorf("backup path must differ from configuration path")
	}
	if name == "" || len(name) > 64 {
		return ApplyResult{}, fmt.Errorf("server name must contain 1-64 characters")
	}
	for _, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return ApplyResult{}, fmt.Errorf("server name contains an unsupported character")
		}
	}
	if !filepath.IsAbs(command) {
		return ApplyResult{}, fmt.Errorf("server executable path must be absolute")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return ApplyResult{}, fmt.Errorf("create client configuration directory: %w", err)
	}
	release, err := filelock.Acquire(path)
	if err != nil {
		return ApplyResult{}, err
	}
	defer func() { _ = release() }()
	inspection := InspectWithEnv(path, name, command, args, env)
	if inspection.Status == "already-managed" {
		return ApplyResult{ConfigPath: filepath.Clean(path), Status: "already-managed"}, nil
	}
	if inspection.Status != "not-present" {
		return ApplyResult{}, fmt.Errorf("existing registration is not safe to modify: %s", inspection.Reason)
	}
	binaryInfo, err := os.Stat(command)
	if err != nil || binaryInfo.IsDir() {
		return ApplyResult{}, fmt.Errorf("server executable is missing or not a regular file")
	}
	if _, err := os.Lstat(path); err == nil {
		info, statErr := os.Lstat(path)
		if statErr != nil {
			return ApplyResult{}, statErr
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return ApplyResult{}, fmt.Errorf("configuration target must be a regular non-symlink file")
		}
	} else if !os.IsNotExist(err) {
		return ApplyResult{}, err
	}

	original, readErr := os.ReadFile(path)
	exists := readErr == nil
	if readErr != nil && !os.IsNotExist(readErr) {
		return ApplyResult{}, readErr
	}
	parseOriginal := trimUTF8BOM(original)
	mode := os.FileMode(0o600)
	if exists {
		info, err := os.Stat(path)
		if err != nil {
			return ApplyResult{}, err
		}
		mode = info.Mode().Perm()
		if err := rejectDuplicateKeys(parseOriginal); err != nil {
			return ApplyResult{}, err
		}
	}
	root := map[string]json.RawMessage{}
	if exists {
		if err := json.Unmarshal(parseOriginal, &root); err != nil || root == nil {
			if err == nil {
				err = fmt.Errorf("top-level JSON value must be an object")
			}
			return ApplyResult{}, fmt.Errorf("refusing invalid configuration: %w", err)
		}
	}
	servers := map[string]json.RawMessage{}
	if raw, ok := root["mcpServers"]; ok {
		if err := json.Unmarshal(raw, &servers); err != nil || servers == nil {
			return ApplyResult{}, fmt.Errorf("mcpServers must be a JSON object")
		}
	}
	if raw, exists := servers[name]; exists {
		var current Registration
		if err := json.Unmarshal(raw, &current); err == nil && current.Command == command && equalStrings(current.Args, args) && equalEnv(current.Env, env) {
			return ApplyResult{ConfigPath: path, Status: "already-managed"}, nil
		}
		return ApplyResult{}, fmt.Errorf("server name %q already exists with a different registration; refusing to overwrite", name)
	}
	entry, err := json.Marshal(Registration{Command: command, Args: args, Env: env})
	if err != nil {
		return ApplyResult{}, err
	}
	servers[name] = entry
	serversJSON, err := json.Marshal(servers)
	if err != nil {
		return ApplyResult{}, err
	}
	root["mcpServers"] = serversJSON
	updated, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return ApplyResult{}, err
	}
	updated = append(updated, '\n')
	if exists && bytes.HasPrefix(original, []byte{0xef, 0xbb, 0xbf}) {
		updated = append([]byte{0xef, 0xbb, 0xbf}, updated...)
	}
	sum := sha256.Sum256(updated)
	tx := Transaction{
		SchemaVersion: 1, ConfigPath: path, BackupPath: backupPath,
		OriginalExists: exists, OriginalMode: uint32(mode.Perm()),
		OriginalBase64: base64.StdEncoding.EncodeToString(original),
		AppliedSHA256:  hex.EncodeToString(sum[:]), CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	backup, err := json.MarshalIndent(tx, "", "  ")
	if err != nil {
		return ApplyResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(backupPath), 0o700); err != nil {
		return ApplyResult{}, fmt.Errorf("create transaction backup directory: %w", err)
	}
	if err := writeExclusive(backupPath, append(backup, '\n'), 0o600); err != nil {
		return ApplyResult{}, fmt.Errorf("create transaction backup: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		_ = os.Remove(backupPath)
		return ApplyResult{}, fmt.Errorf("create client configuration directory: %w", err)
	}
	if err := verifyUnchanged(path, exists, original); err != nil {
		_ = os.Remove(backupPath)
		return ApplyResult{}, fmt.Errorf("configuration changed during apply: %w", err)
	}
	if err := atomicReplaceSnapshot(path, updated, mode, exists, original); err != nil {
		return ApplyResult{}, fmt.Errorf("write client configuration with displaced-version verification: %w", err)
	}
	return ApplyResult{ConfigPath: path, BackupPath: backupPath, SHA256: tx.AppliedSHA256, Status: "applied"}, nil
}

func Undo(backupPath string) (ApplyResult, error) {
	data, err := os.ReadFile(backupPath)
	if err != nil {
		return ApplyResult{}, err
	}
	var tx Transaction
	if err := json.Unmarshal(data, &tx); err != nil {
		return ApplyResult{}, fmt.Errorf("invalid transaction backup: %w", err)
	}
	if tx.SchemaVersion != 1 || !filepath.IsAbs(tx.ConfigPath) || !samePath(tx.BackupPath, backupPath) || len(tx.AppliedSHA256) != 64 {
		return ApplyResult{}, fmt.Errorf("unsupported or invalid transaction backup")
	}
	release, err := filelock.Acquire(tx.ConfigPath)
	if err != nil {
		return ApplyResult{}, err
	}
	defer func() { _ = release() }()
	current, err := os.ReadFile(tx.ConfigPath)
	if err != nil {
		return ApplyResult{}, fmt.Errorf("read current config before undo: %w", err)
	}
	sum := sha256.Sum256(current)
	if hex.EncodeToString(sum[:]) != tx.AppliedSHA256 {
		return ApplyResult{}, fmt.Errorf("configuration changed after apply; refusing to overwrite user changes")
	}
	if tx.OriginalExists {
		original, err := base64.StdEncoding.DecodeString(tx.OriginalBase64)
		if err != nil {
			return ApplyResult{}, fmt.Errorf("invalid original backup data: %w", err)
		}
		mode := os.FileMode(tx.OriginalMode).Perm()
		if mode == 0 {
			mode = 0o600
		}
		if err := atomicReplaceSnapshot(tx.ConfigPath, original, mode, true, current); err != nil {
			return ApplyResult{}, err
		}
	} else {
		if err := verifyUnchanged(tx.ConfigPath, true, current); err != nil {
			return ApplyResult{}, fmt.Errorf("configuration changed immediately before undo: %w", err)
		}
		if err := os.Remove(tx.ConfigPath); err != nil {
			return ApplyResult{}, err
		}
		if err := syncDirectory(filepath.Dir(tx.ConfigPath)); err != nil {
			return ApplyResult{}, fmt.Errorf("sync configuration directory after undo: %w", err)
		}
	}
	return ApplyResult{ConfigPath: tx.ConfigPath, BackupPath: filepath.Clean(backupPath), SHA256: tx.AppliedSHA256, Status: "undone"}, nil
}

func writeExclusive(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

func readDisplacedRegular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("displaced configuration is not a regular non-symlink file")
	}
	return os.ReadFile(path)
}

// ReplaceSnapshot atomically replaces path only when its current existence and bytes
// still match the supplied snapshot. It is intended for adapters that build a
// validated merged document outside this package.
func ReplaceSnapshot(path string, data []byte, mode os.FileMode, expectedExists bool, expected []byte) error {
	return atomicReplaceSnapshot(path, data, mode, expectedExists, expected)
}

func atomicReplaceSnapshot(path string, data []byte, mode os.FileMode, expectedExists bool, expected []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".trmm-mcp-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	preserveTemp := false
	defer func() {
		if !preserveTemp {
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(mode.Perm()); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	conflictPath, err := replaceFileCAS(tmp, path, expectedExists, expected)
	if conflictPath == tmp {
		preserveTemp = true
	}
	if err != nil {
		if syncErr := syncDirectory(dir); syncErr != nil {
			return fmt.Errorf("%w; additionally failed to sync the configuration directory: %v", err, syncErr)
		}
		return err
	}
	return syncDirectory(dir)
}

func atomicReplace(path string, data []byte, mode os.FileMode) error {
	return atomicReplaceChecked(path, data, mode, nil)
}

func atomicReplaceChecked(path string, data []byte, mode os.FileMode, verify func() error) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".trmm-mcp-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(mode.Perm()); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if verify != nil {
		if err := verify(); err != nil {
			return fmt.Errorf("target changed before atomic replacement: %w", err)
		}
	}
	if err := replaceFile(tmp, path); err != nil {
		return err
	}
	return syncDirectory(dir)
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func verifyUnchanged(path string, existed bool, original []byte) error {
	info, err := os.Lstat(path)
	if !existed {
		if err == nil {
			return fmt.Errorf("configuration appeared during apply")
		}
		if !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("configuration target is no longer a regular non-symlink file")
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, original) {
		return fmt.Errorf("configuration contents changed after inspection")
	}
	return nil
}
