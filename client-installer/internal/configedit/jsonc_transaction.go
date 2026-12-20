package configedit

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/coff33ninja/trmm-mcp/client-installer/internal/filelock"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/jsonc"
)

func InspectJSONC(path, name, command string, args []string, env map[string]string, format string) Inspection {
	result := Inspection{Path: path, ConflictCheck: "performed", Status: "not-present"}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		result.Reason = "configuration file does not exist"
		return result
	}
	if err != nil {
		result.ConflictCheck = "failed"
		result.Status = "unreadable"
		result.Reason = err.Error()
		return result
	}
	result.Exists = true
	raw, found, err := jsonc.Member(data, []string{"mcp", "servers"}, name)
	if err != nil {
		result.ConflictCheck = "failed"
		result.Status = "invalid-config"
		result.Reason = err.Error()
		return result
	}
	result.ValidJSON = true
	if !found {
		result.Reason = "server name is not present in mcp.servers"
		return result
	}
	state, reason := inspectJSONCEntry(raw, command, args, env, format)
	result.Status, result.Reason = state, reason
	return result
}

func inspectJSONCEntry(raw []byte, command string, args []string, env map[string]string, format string) (string, string) {
	var entry map[string]any
	if err := jsonc.Decode(raw, &entry); err != nil {
		return "conflict", "existing server entry is invalid JSONC"
	}
	if format == "opencode" {
		if entry["type"] != "local" {
			return "conflict", "existing OpenCode entry is not a local stdio server"
		}
		var commandParts []string
		if err := jsonc.Decode(mustJSON(entry["command"]), &commandParts); err != nil {
			return "conflict", "existing OpenCode command is not an argument array"
		}
		want := append([]string{command}, args...)
		if equalJSONCStrings(commandParts, want) && equalJSONCEnv(stringMapAny(entry["environment"]), env) {
			return "already-managed", "an identical OpenCode JSONC registration already exists"
		}
		return "conflict", "the OpenCode server name exists with a different command, arguments or environment"
	}
	if entry["type"] != "stdio" {
		return "conflict", "existing VS Code entry is not a stdio server"
	}
	currentCommand, _ := entry["command"].(string)
	var currentArgs []string
	_ = json.Unmarshal(mustJSON(entry["args"]), &currentArgs)
	if currentCommand == command && equalJSONCStrings(currentArgs, args) && equalJSONCEnv(stringMapAny(entry["env"]), env) {
		return "already-managed", "an identical VS Code JSONC registration already exists"
	}
	return "conflict", "the VS Code server name exists with a different command, arguments or environment"
}

func ApplyJSONC(path, backupPath, name, command string, args []string, env map[string]string, format string) (ApplyResult, error) {
	if format != "opencode" && format != "vscode" {
		return ApplyResult{}, fmt.Errorf("unsupported JSONC registration format %q", format)
	}
	if !filepath.IsAbs(path) || !filepath.IsAbs(backupPath) || !filepath.IsAbs(command) {
		return ApplyResult{}, fmt.Errorf("configuration, backup and executable paths must be absolute")
	}
	path, backupPath = filepath.Clean(path), filepath.Clean(backupPath)
	if samePath(path, backupPath) {
		return ApplyResult{}, fmt.Errorf("backup path must differ from configuration path")
	}
	if name == "" || len(name) > 64 {
		return ApplyResult{}, fmt.Errorf("server name must contain 1-64 characters")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return ApplyResult{}, err
	}
	release, err := filelock.Acquire(path)
	if err != nil {
		return ApplyResult{}, err
	}
	defer func() { _ = release() }()
	inspection := InspectJSONC(path, name, command, args, env, format)
	if inspection.Status == "already-managed" {
		return ApplyResult{ConfigPath: path, Status: "already-managed"}, nil
	}
	if inspection.Status != "not-present" {
		return ApplyResult{}, fmt.Errorf("existing registration is not safe to modify: %s", inspection.Reason)
	}
	binaryInfo, err := os.Stat(command)
	if err != nil || binaryInfo.IsDir() {
		return ApplyResult{}, fmt.Errorf("server executable is missing or not a file")
	}
	info, statErr := os.Lstat(path)
	if statErr == nil && (info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular()) {
		return ApplyResult{}, fmt.Errorf("configuration target must be a regular non-symlink file")
	}
	if statErr != nil && !os.IsNotExist(statErr) {
		return ApplyResult{}, statErr
	}
	original, readErr := os.ReadFile(path)
	exists := readErr == nil
	if readErr != nil && !os.IsNotExist(readErr) {
		return ApplyResult{}, readErr
	}
	mode := os.FileMode(0o600)
	if exists {
		if info, err := os.Stat(path); err == nil {
			mode = info.Mode().Perm()
		}
	}
	var entry any
	if format == "opencode" {
		parts := append([]string{command}, args...)
		entry = map[string]any{"type": "local", "command": parts}
		if len(env) > 0 {
			entry.(map[string]any)["environment"] = env
		}
	} else {
		entry = map[string]any{"type": "stdio", "command": command, "args": args}
		if len(env) > 0 {
			entry.(map[string]any)["env"] = env
		}
	}
	encoded, err := json.Marshal(entry)
	if err != nil {
		return ApplyResult{}, err
	}
	updated, changed, err := jsonc.SetMember(original, []string{"mcp", "servers"}, name, encoded)
	if err != nil {
		return ApplyResult{}, err
	}
	if !changed {
		return ApplyResult{ConfigPath: path, Status: "already-managed"}, nil
	}
	sum := sha256.Sum256(updated)
	tx := Transaction{SchemaVersion: 1, ConfigPath: path, BackupPath: backupPath, OriginalExists: exists, OriginalMode: uint32(mode.Perm()), OriginalBase64: base64.StdEncoding.EncodeToString(original), AppliedSHA256: hex.EncodeToString(sum[:]), CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	backup, err := json.MarshalIndent(tx, "", "  ")
	if err != nil {
		return ApplyResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(backupPath), 0o700); err != nil {
		return ApplyResult{}, err
	}
	if err := writeExclusive(backupPath, append(backup, '\n'), 0o600); err != nil {
		return ApplyResult{}, fmt.Errorf("create transaction backup: %w", err)
	}
	if err := verifyUnchanged(path, exists, original); err != nil {
		_ = os.Remove(backupPath)
		return ApplyResult{}, fmt.Errorf("configuration changed during apply: %w", err)
	}
	if err := atomicReplaceSnapshot(path, updated, mode, exists, original); err != nil {
		return ApplyResult{}, fmt.Errorf("write JSONC with displaced-version verification: %w", err)
	}
	return ApplyResult{ConfigPath: path, BackupPath: backupPath, SHA256: tx.AppliedSHA256, Status: "applied"}, nil
}

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		return []byte("null")
	}
	return data
}
func stringMapAny(value any) map[string]string {
	out := map[string]string{}
	raw, ok := value.(map[string]any)
	if !ok {
		return out
	}
	for key, value := range raw {
		if text, ok := value.(string); ok {
			out[key] = text
		}
	}
	return out
}
func equalJSONCStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
func equalJSONCEnv(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}
