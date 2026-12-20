package cliadapter

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/coff33ninja/trmm-mcp/client-installer/internal/clients"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/configedit"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/filelock"
	"github.com/pelletier/go-toml/v2"
)

type Runner interface {
	Run(ctx context.Context, executable string, args ...string) ([]byte, []byte, error)
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, executable string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, executable, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

type Transaction struct {
	SchemaVersion  int    `json:"schema_version"`
	ClientID       string `json:"client_id"`
	ConfigPath     string `json:"config_path"`
	BackupPath     string `json:"backup_path"`
	OriginalExists bool   `json:"original_exists"`
	OriginalMode   uint32 `json:"original_mode,omitempty"`
	OriginalBase64 string `json:"original_base64,omitempty"`
	AppliedSHA256  string `json:"applied_sha256"`
	ServerName     string `json:"server_name"`
	CreatedAt      string `json:"created_at"`
	Status         string `json:"status"`
}

type Result struct {
	ClientID   string `json:"client_id"`
	ConfigPath string `json:"config_path"`
	BackupPath string `json:"backup_path,omitempty"`
	Status     string `json:"status"`
	SHA256     string `json:"sha256,omitempty"`
}

func Supported(id string) bool {
	return id == "claude-code" || id == "codex-cli"
}

func BuildAddArgs(id, name, binary string, serverArgs []string) ([]string, error) {
	return BuildAddArgsWithEnv(id, name, binary, serverArgs, nil)
}

func BuildAddArgsWithEnv(id, name, binary string, serverArgs []string, env map[string]string) ([]string, error) {
	if !validName(name) || !filepath.IsAbs(binary) {
		return nil, fmt.Errorf("server name and absolute binary path are required")
	}
	args := []string{"mcp", "add"}
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	switch id {
	case "claude-code":
		for _, key := range keys {
			args = append(args, "--env", key+"="+env[key])
		}
		args = append(args, "--transport", "stdio", "--scope", "user", name)
	case "codex-cli":
		args = append(args, name)
		for _, key := range keys {
			args = append(args, "--env", key+"="+env[key])
		}
	default:
		return nil, fmt.Errorf("CLI registration is not supported for client %q", id)
	}
	args = append(args, "--", binary)
	return append(args, serverArgs...), nil
}

func Apply(ctx context.Context, runner Runner, id, cliPath, configPath, backupPath, name, binary string, serverArgs []string) (Result, error) {
	return ApplyWithEnv(ctx, runner, id, cliPath, configPath, backupPath, name, binary, serverArgs, nil)
}

func ApplyWithEnv(ctx context.Context, runner Runner, id, cliPath, configPath, backupPath, name, binary string, serverArgs []string, env map[string]string) (Result, error) {
	if runner == nil {
		return Result{}, fmt.Errorf("CLI runner is required")
	}
	if !Supported(id) {
		return Result{}, fmt.Errorf("CLI registration is not supported for client %q", id)
	}
	args, err := BuildAddArgsWithEnv(id, name, binary, serverArgs, env)
	if err != nil {
		return Result{}, err
	}
	if !filepath.IsAbs(cliPath) || !filepath.IsAbs(configPath) || !filepath.IsAbs(backupPath) {
		return Result{}, fmt.Errorf("CLI, config and backup paths must be absolute")
	}
	cliPath, configPath, backupPath = filepath.Clean(cliPath), filepath.Clean(configPath), filepath.Clean(backupPath)
	if samePath(configPath, backupPath) {
		return Result{}, fmt.Errorf("backup path must differ from client configuration")
	}
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(cliPath))
		if ext == ".cmd" || ext == ".bat" {
			return Result{}, fmt.Errorf("refusing shell-based CLI shim %q; a native executable is required", ext)
		}
	}
	if err := regularFile(cliPath); err != nil {
		return Result{}, fmt.Errorf("client CLI: %w", err)
	}
	if err := regularFile(binary); err != nil {
		return Result{}, fmt.Errorf("server binary: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		return Result{}, fmt.Errorf("create client configuration directory: %w", err)
	}
	release, err := filelock.Acquire(configPath)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = release() }()
	original, existed, mode, err := snapshot(configPath)
	if err != nil {
		return Result{}, err
	}
	inspection, reason, err := InspectWithEnv(id, configPath, name, binary, serverArgs, env)
	if err != nil {
		return Result{}, fmt.Errorf("cannot safely inspect existing registration: %w", err)
	}
	if inspection == "already-managed" {
		return Result{ClientID: id, ConfigPath: configPath, Status: "already-managed"}, nil
	}
	if inspection == "conflict" {
		return Result{}, fmt.Errorf("%s", reason)
	}
	versionCtx, versionCancel := context.WithTimeout(ctx, 5*time.Second)
	versionOutput, versionStderr, versionErr := runner.Run(versionCtx, cliPath, "--version")
	versionCancel()
	if versionErr != nil {
		message := strings.TrimSpace(string(versionStderr))
		if message == "" {
			message = versionErr.Error()
		}
		return Result{}, fmt.Errorf("cannot verify %s CLI version: %s", id, message)
	}
	version, err := clients.ParseVersionOutput(id, versionOutput)
	if err != nil {
		return Result{}, err
	}
	if !clients.IsSupportedVersion(id, version) {
		minimum, maximum, _ := clients.SupportedVersionRange(id)
		return Result{}, fmt.Errorf("%s CLI version %s is outside the tested compatibility range %s..%s; refusing to modify client configuration", id, version, minimum, maximum)
	}
	tx := Transaction{
		SchemaVersion: 1, ClientID: id, ConfigPath: configPath, BackupPath: backupPath,
		OriginalExists: existed, OriginalMode: uint32(mode.Perm()),
		OriginalBase64: base64.StdEncoding.EncodeToString(original),
		ServerName:     name, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), Status: "prepared",
	}
	if err := writeTransaction(tx, true); err != nil {
		return Result{}, fmt.Errorf("create protected transaction backup: %w", err)
	}
	if err := verifySnapshot(configPath, existed, original); err != nil {
		_ = os.Remove(backupPath)
		return Result{}, fmt.Errorf("client configuration changed during preflight: %w", err)
	}
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, stderr, runErr := runner.Run(runCtx, cliPath, args...)
	current, currentExists, _, snapErr := snapshot(configPath)
	if snapErr != nil {
		return Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: "recovery-required"}, fmt.Errorf("CLI returned; could not inspect resulting config (backup retained): %w", snapErr)
	}
	if currentExists == existed && bytes.Equal(current, original) && runErr == nil {
		tx.AppliedSHA256 = hashBytes(current)
		tx.Status = "cli-no-change"
		if err := writeTransaction(tx, false); err != nil {
			return Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: "recovery-required"}, fmt.Errorf("CLI made no detectable config change and transaction could not be finalized: %w", err)
		}
		return Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: tx.Status, SHA256: tx.AppliedSHA256}, fmt.Errorf("client CLI reported success but did not change the expected config file; verify its configuration path (backup: %s)", backupPath)
	}
	if runErr != nil && (currentExists != existed || !bytes.Equal(current, original)) {
		tx.AppliedSHA256 = hashBytes(current)
		tx.Status = "recovery-required"
		if writeErr := writeTransaction(tx, false); writeErr != nil {
			return Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: tx.Status}, fmt.Errorf("CLI failed after changing the config and transaction finalization failed; preserve backup %s: %v", backupPath, writeErr)
		}
		return Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: tx.Status, SHA256: tx.AppliedSHA256}, fmt.Errorf("CLI failed after the config changed; automatic undo is disabled to protect possible concurrent edits (backup: %s)", backupPath)
	}
	if runErr == nil {
		if err := verifyOnlyRegistrationChanged(id, original, existed, current, currentExists, name); err != nil {
			tx.AppliedSHA256 = hashBytes(current)
			tx.Status = "recovery-required"
			if writeErr := writeTransaction(tx, false); writeErr != nil {
				return Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: tx.Status}, fmt.Errorf("CLI changed unrelated configuration and transaction finalization failed; preserve recovery backup %s: %v", backupPath, writeErr)
			}
			return Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: tx.Status, SHA256: tx.AppliedSHA256}, fmt.Errorf("client CLI changed unrelated configuration during apply; refusing to claim a clean transaction and retaining backup %s: %w", backupPath, err)
		}
	}
	sum := sha256.Sum256(current)
	tx.AppliedSHA256 = hex.EncodeToString(sum[:])
	tx.Status = "applied"
	if runErr != nil {
		tx.Status = "cli-error"
	}
	if err := writeTransaction(tx, false); err != nil {
		return Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: "recovery-required"}, fmt.Errorf("could not finalize transaction backup; original snapshot retained at %s: %w", backupPath, err)
	}
	result := Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: tx.Status, SHA256: tx.AppliedSHA256}
	if runErr != nil {
		message := strings.TrimSpace(string(stderr))
		if message == "" {
			message = runErr.Error()
		}
		return result, fmt.Errorf("client CLI rejected registration: %s (recovery backup: %s)", message, backupPath)
	}
	if !currentExists {
		return result, fmt.Errorf("client CLI reported success but the expected configuration file was not created (backup: %s)", backupPath)
	}
	return result, nil
}

func Undo(backupPath string) (Result, error) {
	if !filepath.IsAbs(backupPath) {
		return Result{}, fmt.Errorf("backup path must be absolute")
	}
	backupPath = filepath.Clean(backupPath)
	backupInfo, err := os.Lstat(backupPath)
	if err != nil {
		return Result{}, err
	}
	if backupInfo.Mode()&os.ModeSymlink != 0 || !backupInfo.Mode().IsRegular() {
		return Result{}, fmt.Errorf("transaction backup must be a regular non-symlink file")
	}
	data, err := os.ReadFile(backupPath)
	if err != nil {
		return Result{}, err
	}
	var tx Transaction
	if err := json.Unmarshal(data, &tx); err != nil {
		return Result{}, fmt.Errorf("invalid CLI transaction backup: %w", err)
	}
	if tx.SchemaVersion != 1 || !Supported(tx.ClientID) || !filepath.IsAbs(tx.ConfigPath) ||
		!samePath(tx.BackupPath, backupPath) || len(tx.AppliedSHA256) != 64 || tx.Status == "prepared" || tx.Status == "recovery-required" {
		return Result{}, fmt.Errorf("unsupported, incomplete or invalid CLI transaction backup")
	}
	release, err := filelock.Acquire(tx.ConfigPath)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = release() }()
	current, exists, _, err := snapshot(tx.ConfigPath)
	if err != nil {
		return Result{}, err
	}
	if !exists {
		if tx.OriginalExists || hashBytes(nil) != tx.AppliedSHA256 {
			return Result{}, fmt.Errorf("client configuration is missing or changed; refusing to assume it is unchanged")
		}
		return Result{ClientID: tx.ClientID, ConfigPath: tx.ConfigPath, BackupPath: backupPath, Status: "undone", SHA256: tx.AppliedSHA256}, nil
	}
	if hashBytes(current) != tx.AppliedSHA256 {
		return Result{}, fmt.Errorf("client configuration changed after apply; refusing to overwrite user changes")
	}
	if tx.OriginalExists {
		original, err := base64.StdEncoding.DecodeString(tx.OriginalBase64)
		if err != nil {
			return Result{}, fmt.Errorf("invalid original config snapshot: %w", err)
		}
		mode := os.FileMode(tx.OriginalMode).Perm()
		if mode == 0 {
			mode = 0o600
		}
		if err := atomicReplaceChecked(tx.ConfigPath, original, mode, func() error {
			latest, exists, _, err := snapshot(tx.ConfigPath)
			if err != nil {
				return err
			}
			if !exists || !bytes.Equal(latest, current) {
				return fmt.Errorf("configuration changed immediately before rollback")
			}
			return nil
		}); err != nil {
			return Result{}, err
		}
	} else if err := removeIfUnchanged(tx.ConfigPath, current); err != nil {
		return Result{}, err
	} else if err := syncDirectory(filepath.Dir(tx.ConfigPath)); err != nil {
		return Result{}, fmt.Errorf("sync configuration directory after undo: %w", err)
	}
	return Result{ClientID: tx.ClientID, ConfigPath: tx.ConfigPath, BackupPath: backupPath, Status: "undone", SHA256: tx.AppliedSHA256}, nil
}

func writeTransaction(tx Transaction, exclusive bool) error {
	data, err := json.MarshalIndent(tx, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(tx.BackupPath), 0o700); err != nil {
		return err
	}
	if exclusive {
		f, err := os.OpenFile(tx.BackupPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		if _, err := f.Write(data); err != nil {
			_ = f.Close()
			_ = os.Remove(tx.BackupPath)
			return err
		}
		if err := f.Sync(); err != nil {
			_ = f.Close()
			_ = os.Remove(tx.BackupPath)
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		return syncDirectory(filepath.Dir(tx.BackupPath))
	}
	return atomicReplace(tx.BackupPath, data, 0o600)
}

func Inspect(id, path, name, binary string, args []string) (string, string, error) {
	return InspectWithEnv(id, path, name, binary, args, nil)
}

func InspectWithEnv(id, path, name, binary string, args []string, env map[string]string) (string, string, error) {
	if !Supported(id) || !filepath.IsAbs(path) {
		return "", "", fmt.Errorf("supported client ID and absolute config path are required")
	}
	if id == "claude-code" {
		result := configedit.InspectWithEnv(path, name, binary, args, env)
		if result.Status == "invalid-config" || result.Status == "unreadable" {
			return "", "", fmt.Errorf("%s: %s", result.Status, result.Reason)
		}
		return result.Status, result.Reason, nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "not-present", "Codex config file does not exist yet", nil
	}
	if err != nil {
		return "", "", err
	}
	var root map[string]any
	if err := toml.Unmarshal(data, &root); err != nil {
		return "", "", fmt.Errorf("invalid Codex TOML configuration: %w", err)
	}
	servers := map[string]any{}
	if raw, exists := root["mcp_servers"]; exists {
		var ok bool
		servers, ok = raw.(map[string]any)
		if !ok {
			return "", "", fmt.Errorf("Codex mcp_servers setting must be a TOML table")
		}
	}
	entry, exists := servers[name]
	if !exists {
		return "not-present", "server name is not present in mcp_servers", nil
	}
	server, ok := entry.(map[string]any)
	if !ok || (len(server) != 2 && len(server) != 3) {
		return "conflict", "existing Codex entry has unsupported fields or is not a stdio registration", nil
	}
	for key := range server {
		if key != "command" && key != "args" && key != "env" {
			return "conflict", "existing Codex entry has unsupported fields", nil
		}
	}
	currentEnv := map[string]string{}
	if rawEnv, exists := server["env"]; exists {
		values, ok := rawEnv.(map[string]any)
		if !ok {
			return "conflict", "existing Codex environment must be a TOML table", nil
		}
		for key, value := range values {
			text, ok := value.(string)
			if !ok {
				return "conflict", "existing Codex environment contains a non-string value", nil
			}
			currentEnv[key] = text
		}
	}
	command, _ := server["command"].(string)
	var currentArgs []string
	if values, ok := server["args"].([]any); ok {
		for _, value := range values {
			text, ok := value.(string)
			if !ok {
				return "conflict", "existing Codex entry contains unsupported arguments", nil
			}
			currentArgs = append(currentArgs, text)
		}
	}
	if command == binary && equalArgs(currentArgs, args) && equalStringMap(currentEnv, env) {
		return "already-managed", "an identical Codex registration already exists", nil
	}
	return "conflict", "server name exists in Codex with a different command, arguments or environment; refusing to overwrite", nil
}

func verifyOnlyRegistrationChanged(id string, before []byte, beforeExists bool, after []byte, afterExists bool, name string) error {
	if !afterExists {
		return fmt.Errorf("expected configuration file is missing after CLI apply")
	}
	strip := func(data []byte, exists bool) (any, error) {
		if !exists {
			if id == "claude-code" {
				return map[string]json.RawMessage{}, nil
			}
			return map[string]any{}, nil
		}
		if id == "claude-code" {
			root := map[string]json.RawMessage{}
			if err := json.Unmarshal(data, &root); err != nil {
				return nil, fmt.Errorf("parse Claude config: %w", err)
			}
			if !beforeExists {
				// Claude Code initializes these profile metadata fields on the first
				// user-scope registration. They are client bootstrap state, not
				// unrelated concurrent edits; the version gate pins this contract.
				for _, key := range []string{"firstStartTime", "firstStartVersion", "machineID", "opusProMigrationComplete", "seenNotifications", "hasResetAutoModeOptInForDefaultOffer", "migrationVersion", "userID"} {
					delete(root, key)
				}
			}
			if raw, ok := root["mcpServers"]; ok {
				servers := map[string]json.RawMessage{}
				if err := json.Unmarshal(raw, &servers); err != nil {
					return nil, fmt.Errorf("parse Claude MCP registrations: %w", err)
				}
				delete(servers, name)
				if len(servers) == 0 {
					delete(root, "mcpServers")
				} else {
					encoded, err := json.Marshal(servers)
					if err != nil {
						return nil, err
					}
					root["mcpServers"] = encoded
				}
			}
			return root, nil
		}
		root := map[string]any{}
		if err := toml.Unmarshal(data, &root); err != nil {
			return nil, fmt.Errorf("parse Codex config: %w", err)
		}
		if raw, ok := root["mcp_servers"]; ok {
			servers, ok := raw.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("Codex mcp_servers is not a TOML table")
			}
			delete(servers, name)
			if len(servers) == 0 {
				delete(root, "mcp_servers")
			}
		}
		return root, nil
	}
	beforeOther, err := strip(before, beforeExists)
	if err != nil {
		return err
	}
	afterOther, err := strip(after, afterExists)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeOther, afterOther) {
		return fmt.Errorf("configuration outside the named MCP registration differs from the pre-apply snapshot")
	}
	return nil
}

func equalStringMap(a, b map[string]string) bool {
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

func equalArgs(a, b []string) bool {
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

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func snapshot(path string) ([]byte, bool, os.FileMode, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, false, 0o600, nil
	}
	if err != nil {
		return nil, false, 0, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, false, 0, fmt.Errorf("client config must be a regular non-symlink file")
	}
	data, err := os.ReadFile(path)
	return data, err == nil, info.Mode().Perm(), err
}

func verifySnapshot(path string, existed bool, original []byte) error {
	current, exists, _, err := snapshot(path)
	if err != nil {
		return err
	}
	if exists != existed || !bytes.Equal(current, original) {
		return fmt.Errorf("configuration contents changed after snapshot")
	}
	return nil
}

func regularFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("path is not a regular file")
	}
	return nil
}

func atomicReplace(path string, data []byte, mode os.FileMode) error {
	return atomicReplaceChecked(path, data, mode, nil)
}

func atomicReplaceChecked(path string, data []byte, mode os.FileMode, verify func() error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".trmm-mcp-*.tmp")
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
	return syncDirectory(filepath.Dir(path))
}

func removeIfUnchanged(path string, expected []byte) error {
	latest, exists, _, err := snapshot(path)
	if err != nil {
		return err
	}
	if !exists || !bytes.Equal(latest, expected) {
		return fmt.Errorf("configuration changed immediately before rollback")
	}
	return os.Remove(path)
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func validName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func init() { _ = hex.EncodeToString }
