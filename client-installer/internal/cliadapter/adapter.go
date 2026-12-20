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

type EnvironmentRunner interface {
	RunWithEnv(ctx context.Context, executable string, environment map[string]string, args ...string) ([]byte, []byte, error)
}

func (r ExecRunner) Run(ctx context.Context, executable string, args ...string) ([]byte, []byte, error) {
	return r.RunWithEnv(ctx, executable, nil, args...)
}

func (ExecRunner) RunWithEnv(ctx context.Context, executable string, environment map[string]string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, executable, args...)
	if len(environment) > 0 {
		merged := make(map[string]string)
		for _, item := range os.Environ() {
			key, value, ok := strings.Cut(item, "=")
			if ok {
				merged[key] = value
			}
		}
		for key, value := range environment {
			merged[key] = value
		}
		cmd.Env = make([]string, 0, len(merged))
		for key, value := range merged {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
		sort.Strings(cmd.Env)
	}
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
	definition, ok := Lookup(id)
	return ok && definition.ApplyEnabled
}

func BuildAddArgs(id, name, binary string, serverArgs []string) ([]string, error) {
	return BuildAddArgsWithEnv(id, name, binary, serverArgs, nil)
}

func buildAddArgsForClient(id, name, binary string, serverArgs []string, env map[string]string) ([]string, error) {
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
	case "gemini-cli":
		for _, key := range keys {
			args = append(args, "--env", key+"="+env[key])
		}
		args = append(args, "--scope", "user", "--transport", "stdio", name, binary)
		if len(serverArgs) > 0 {
			args = append(args, "--")
		}
		return append(args, serverArgs...), nil
	case "opencode":
		for _, key := range keys {
			args = append(args, "--env", key+"="+env[key])
		}
		args = append(args, name, "--global", "--", binary)
		return append(args, serverArgs...), nil
	default:
		return nil, fmt.Errorf("CLI registration is not supported for client %q", id)
	}
	args = append(args, "--", binary)
	return append(args, serverArgs...), nil
}

func BuildAddArgsWithEnv(id, name, binary string, serverArgs []string, env map[string]string) ([]string, error) {
	adapter, ok := AdapterFor(id)
	if !ok {
		return nil, fmt.Errorf("CLI registration is not supported for client %q", id)
	}
	return adapter.BuildAddArgs(name, binary, serverArgs, env)
}

// resolveCLIInvocation converts package-manager command shims into direct
// executable invocations without passing arguments through a shell. Gemini CLI
// on Windows is distributed as a .cmd shim around node.exe and gemini.js.
func resolveCLIInvocation(id, cliPath string) (string, []string, error) {
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(cliPath), ".cmd") {
		base := filepath.Dir(cliPath)
		switch id {
		case "gemini-cli":
			entrypoint := filepath.Join(base, "node_modules", "@google", "gemini-cli", "bundle", "gemini.js")
			if err := regularFile(entrypoint); err != nil {
				return "", nil, fmt.Errorf("Gemini CLI entrypoint is unavailable beside its command shim: %w", err)
			}
			nodePath, err := exec.LookPath("node")
			if err != nil {
				return "", nil, fmt.Errorf("Node.js runtime required by Gemini CLI was not found: %w", err)
			}
			return nodePath, []string{entrypoint}, nil
		case "opencode":
			entrypoint := filepath.Join(base, "node_modules", "@opencode", "cli", "bin", "opencode.exe")
			if err := regularFile(entrypoint); err != nil {
				return "", nil, fmt.Errorf("OpenCode executable is unavailable beside its command shim: %w", err)
			}
			return entrypoint, nil, nil
		default:
			return "", nil, fmt.Errorf("refusing shell-based CLI shim %q; only verified direct invocations are supported", filepath.Ext(cliPath))
		}
	}
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(cliPath), ".bat") {
		return "", nil, fmt.Errorf("refusing shell-based CLI shim %q", filepath.Ext(cliPath))
	}
	return cliPath, nil, nil
}

func Apply(ctx context.Context, runner Runner, id, cliPath, configPath, backupPath, name, binary string, serverArgs []string) (Result, error) {
	return ApplyWithEnv(ctx, runner, id, cliPath, configPath, backupPath, name, binary, serverArgs, nil)
}

func ApplyWithEnv(ctx context.Context, runner Runner, id, cliPath, configPath, backupPath, name, binary string, serverArgs []string, env map[string]string) (Result, error) {
	if runner == nil {
		return Result{}, fmt.Errorf("CLI runner is required")
	}
	adapter, supported := AdapterFor(id)
	if !supported {
		return Result{}, fmt.Errorf("CLI registration is not supported for client %q", id)
	}
	definition := adapter.Definition()
	args, err := adapter.BuildAddArgs(name, binary, serverArgs, env)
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
	if err := regularFile(cliPath); err != nil {
		return Result{}, fmt.Errorf("client CLI: %w", err)
	}
	executablePath, commandPrefix, err := resolveCLIInvocation(id, cliPath)
	if err != nil {
		return Result{}, fmt.Errorf("client CLI invocation: %w", err)
	}
	if err := regularFile(executablePath); err != nil {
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
	original, existed, originalMode, err := snapshot(configPath)
	if err != nil {
		return Result{}, err
	}
	inspection, reason, err := adapter.Inspect(configPath, name, binary, serverArgs, env)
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
	versionArgs := append(append([]string(nil), commandPrefix...), "--version")
	versionOutput, versionStderr, versionErr := runner.Run(versionCtx, executablePath, versionArgs...)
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
	minimum, maximum, rangeKnown := clients.SupportedVersionRange(id)
	if !rangeKnown || definition.MinimumVersion == "" || definition.MaximumVersion == "" ||
		minimum != definition.MinimumVersion || maximum != definition.MaximumVersion || !clients.IsSupportedVersion(id, version) {
		return Result{}, fmt.Errorf("%s CLI version %s is outside the tested compatibility range or inconsistent with the adapter registry %s..%s; refusing to modify client configuration", id, version, definition.MinimumVersion, definition.MaximumVersion)
	}

	envRunner, ok := runner.(EnvironmentRunner)
	if !ok {
		return Result{}, fmt.Errorf("runner does not support isolated environment overrides; refusing live-profile CLI execution")
	}
	stageRoot, err := os.MkdirTemp("", "trmm-mcp-stage-")
	if err != nil {
		return Result{}, fmt.Errorf("create isolated client profile: %w", err)
	}
	defer os.RemoveAll(stageRoot)
	stageConfig := filepath.Join(stageRoot, definition.StageConfigName)
	stageEnv := map[string]string{definition.StageEnvironment: stageRoot}
	if err := os.MkdirAll(filepath.Dir(stageConfig), 0o700); err != nil {
		return Result{}, fmt.Errorf("prepare isolated client profile: %w", err)
	}
	if existed {
		if err := os.WriteFile(stageConfig, original, originalMode.Perm()); err != nil {
			return Result{}, fmt.Errorf("seed isolated client profile: %w", err)
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	stagedArgs := append(append([]string(nil), commandPrefix...), args...)
	_, stderr, runErr := envRunner.RunWithEnv(runCtx, executablePath, stageEnv, stagedArgs...)
	cancel()
	if runErr != nil {
		message := strings.TrimSpace(string(stderr))
		if message == "" {
			message = runErr.Error()
		}
		return Result{}, fmt.Errorf("client CLI rejected staged registration; live configuration was not changed: %s", message)
	}
	staged, stagedExists, _, err := snapshot(stageConfig)
	if err != nil {
		return Result{}, fmt.Errorf("inspect isolated client profile: %w", err)
	}
	if !stagedExists {
		return Result{}, fmt.Errorf("client CLI reported success but did not create the isolated configuration; live configuration was not changed")
	}
	if err := adapter.VerifyStaged(original, existed, staged, stagedExists, name); err != nil {
		return Result{}, fmt.Errorf("staged CLI configuration changed unrelated settings; live configuration was not changed: %w", err)
	}
	stagedStatus, stagedReason, err := adapter.Inspect(stageConfig, name, binary, serverArgs, env)
	if err != nil || stagedStatus != "already-managed" {
		if err != nil {
			return Result{}, fmt.Errorf("staged registration validation failed: %w", err)
		}
		return Result{}, fmt.Errorf("staged registration did not match the requested server: %s (%s)", stagedStatus, stagedReason)
	}

	// Merge the one validated registration into the latest live document. This
	// preserves unrelated edits made while the isolated CLI was running.
	latest, latestExists, latestMode, err := snapshot(configPath)
	if err != nil {
		return Result{}, fmt.Errorf("re-read live client configuration before merge: %w", err)
	}
	merged, alreadyManaged, err := adapter.Merge(latest, latestExists, staged, name, binary, serverArgs, env)
	if err != nil {
		return Result{}, fmt.Errorf("cannot safely merge staged registration: %w", err)
	}
	if alreadyManaged {
		return Result{ClientID: id, ConfigPath: configPath, Status: "already-managed"}, nil
	}
	mode := latestMode
	if !latestExists {
		mode = 0o600
	}
	tx := Transaction{
		SchemaVersion: 1, ClientID: id, ConfigPath: configPath, BackupPath: backupPath,
		OriginalExists: latestExists, OriginalMode: uint32(mode.Perm()),
		OriginalBase64: base64.StdEncoding.EncodeToString(latest),
		ServerName:     name, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), Status: "prepared",
	}
	if err := writeTransaction(tx, true); err != nil {
		return Result{}, fmt.Errorf("create protected transaction backup: %w", err)
	}
	if err := configedit.ReplaceSnapshot(configPath, merged, mode, latestExists, latest); err != nil {
		tx.Status = "recovery-required"
		_ = writeTransaction(tx, false)
		return Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: tx.Status}, fmt.Errorf("atomic merge failed; preserve transaction backup %s: %w", backupPath, err)
	}
	tx.AppliedSHA256 = hashBytes(merged)
	tx.Status = "applied"
	if err := writeTransaction(tx, false); err != nil {
		return Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: "recovery-required", SHA256: tx.AppliedSHA256}, fmt.Errorf("registration applied but transaction finalization failed; preserve backup %s: %w", backupPath, err)
	}
	return Result{ClientID: id, ConfigPath: configPath, BackupPath: backupPath, Status: tx.Status, SHA256: tx.AppliedSHA256}, nil
}

func mergeStagedRegistration(id string, latest []byte, latestExists bool, staged []byte, name, binary string, args []string, env map[string]string) ([]byte, bool, error) {
	adapter, ok := AdapterFor(id)
	if !ok {
		return nil, false, fmt.Errorf("no apply adapter for client %q", id)
	}
	return adapter.Merge(latest, latestExists, staged, name, binary, args, env)
}

func mergeStagedRegistrationForClient(id string, latest []byte, latestExists bool, staged []byte, name, binary string, args []string, env map[string]string) ([]byte, bool, error) {
	if id == "claude-code" {
		if latestExists {
			if err := configedit.ValidateJSONDocument(latest); err != nil {
				return nil, false, fmt.Errorf("live Claude JSON has duplicate or invalid values: %w", err)
			}
		}
		if err := configedit.ValidateJSONDocument(staged); err != nil {
			return nil, false, fmt.Errorf("staged Claude JSON has duplicate or invalid values: %w", err)
		}
		decode := func(data []byte, exists bool) (map[string]json.RawMessage, error) {
			root := map[string]json.RawMessage{}
			if exists {
				if err := json.Unmarshal(data, &root); err != nil || root == nil {
					if err == nil {
						err = fmt.Errorf("top-level JSON value must be an object")
					}
					return nil, err
				}
			}
			return root, nil
		}
		root, err := decode(latest, latestExists)
		if err != nil {
			return nil, false, err
		}
		stageRoot, err := decode(staged, true)
		if err != nil {
			return nil, false, err
		}
		var stageServers map[string]json.RawMessage
		if err := json.Unmarshal(stageRoot["mcpServers"], &stageServers); err != nil {
			return nil, false, fmt.Errorf("staged Claude mcpServers is invalid: %w", err)
		}
		entry, ok := stageServers[name]
		if !ok {
			return nil, false, fmt.Errorf("staged Claude registration is missing")
		}
		var servers map[string]json.RawMessage
		if raw, exists := root["mcpServers"]; exists {
			if err := json.Unmarshal(raw, &servers); err != nil || servers == nil {
				return nil, false, fmt.Errorf("live Claude mcpServers is invalid")
			}
		}
		if servers == nil {
			servers = map[string]json.RawMessage{}
		}
		if current, exists := servers[name]; exists {
			var fields map[string]json.RawMessage
			if json.Unmarshal(current, &fields) != nil {
				return nil, false, fmt.Errorf("live Claude registration %q is malformed", name)
			}
			if rawType, ok := fields["type"]; ok {
				var transport string
				if json.Unmarshal(rawType, &transport) != nil || transport != "stdio" {
					return nil, false, fmt.Errorf("live Claude registration %q has a non-stdio transport", name)
				}
			}
			var got configedit.Registration
			if json.Unmarshal(current, &got) == nil && got.Command == binary && equalArgs(got.Args, args) && equalStringMap(got.Env, env) {
				return latest, true, nil
			}
			return nil, false, fmt.Errorf("live Claude server name %q was added or changed while staging", name)
		}
		servers[name] = entry
		encoded, err := json.Marshal(servers)
		if err != nil {
			return nil, false, err
		}
		root["mcpServers"] = encoded
		updated, err := json.MarshalIndent(root, "", "  ")
		if err != nil {
			return nil, false, err
		}
		return append(updated, '\n'), false, nil
	}
	if id == "gemini-cli" || id == "opencode" {
		return mergeJSONRegistration(id, latest, latestExists, staged, name, binary, args, env)
	}
	decode := func(data []byte, exists bool) (map[string]any, error) {
		root := map[string]any{}
		if exists {
			if err := toml.Unmarshal(data, &root); err != nil {
				return nil, err
			}
		}
		return root, nil
	}
	root, err := decode(latest, latestExists)
	if err != nil {
		return nil, false, fmt.Errorf("parse live Codex TOML: %w", err)
	}
	stageRoot, err := decode(staged, true)
	if err != nil {
		return nil, false, fmt.Errorf("parse staged Codex TOML: %w", err)
	}
	stageServers, _ := stageRoot["mcp_servers"].(map[string]any)
	if stageServers == nil {
		return nil, false, fmt.Errorf("staged Codex mcp_servers table is missing")
	}
	entry, ok := stageServers[name]
	if !ok {
		return nil, false, fmt.Errorf("staged Codex registration is missing")
	}
	servers, _ := root["mcp_servers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	if current, exists := servers[name]; exists {
		if reflect.DeepEqual(current, entry) {
			return latest, true, nil
		}
		return nil, false, fmt.Errorf("live Codex server name %q was added or changed while staging", name)
	}
	servers[name] = entry
	root["mcp_servers"] = servers
	updated, err := toml.Marshal(root)
	if err != nil {
		return nil, false, err
	}
	return updated, false, nil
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
		if err := configedit.ReplaceSnapshot(tx.ConfigPath, original, mode, true, current); err != nil {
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
	adapter, ok := AdapterFor(id)
	if !ok {
		return "", "", fmt.Errorf("unsupported client ID %q", id)
	}
	return adapter.Inspect(path, name, binary, args, env)
}

func inspectWithEnvForClient(id, path, name, binary string, args []string, env map[string]string) (string, string, error) {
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
	if id == "gemini-cli" || id == "opencode" {
		return inspectJSONRegistration(id, path, name, binary, args, env)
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
	adapter, ok := AdapterFor(id)
	if !ok {
		return fmt.Errorf("unsupported client ID %q", id)
	}
	return adapter.VerifyStaged(before, beforeExists, after, afterExists, name)
}

func verifyOnlyRegistrationChangedForClient(id string, before []byte, beforeExists bool, after []byte, afterExists bool, name string) error {
	if !afterExists {
		return fmt.Errorf("expected configuration file is missing after CLI apply")
	}
	strip := func(data []byte, exists bool) (any, error) {
		if !exists {
			if id == "claude-code" || id == "gemini-cli" || id == "opencode" {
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
		if id == "gemini-cli" || id == "opencode" {
			return stripJSONRegistration(id, data, name)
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

func decodeJSONRoot(data []byte, exists bool) (map[string]json.RawMessage, error) {
	root := map[string]json.RawMessage{}
	if !exists {
		return root, nil
	}
	if err := configedit.ValidateJSONDocument(data); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &root); err != nil || root == nil {
		if err == nil {
			err = fmt.Errorf("top-level JSON value must be an object")
		}
		return nil, err
	}
	return root, nil
}

func jsonServerMap(id string, root map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	if id == "gemini-cli" {
		servers := map[string]json.RawMessage{}
		if raw, ok := root["mcpServers"]; ok {
			if err := json.Unmarshal(raw, &servers); err != nil || servers == nil {
				return nil, fmt.Errorf("Gemini mcpServers must be a JSON object")
			}
		}
		return servers, nil
	}
	var mcp map[string]json.RawMessage
	if raw, ok := root["mcp"]; ok {
		if err := json.Unmarshal(raw, &mcp); err != nil || mcp == nil {
			return nil, fmt.Errorf("OpenCode mcp must be a JSON object")
		}
	}
	servers := map[string]json.RawMessage{}
	if raw, ok := mcp["servers"]; ok {
		if err := json.Unmarshal(raw, &servers); err != nil || servers == nil {
			return nil, fmt.Errorf("OpenCode mcp.servers must be a JSON object")
		}
	}
	return servers, nil
}

func setJSONServerMap(id string, root map[string]json.RawMessage, servers map[string]json.RawMessage) error {
	encoded, err := json.Marshal(servers)
	if err != nil {
		return err
	}
	if id == "gemini-cli" {
		root["mcpServers"] = encoded
		return nil
	}
	var mcp map[string]json.RawMessage
	if raw, ok := root["mcp"]; ok {
		if err := json.Unmarshal(raw, &mcp); err != nil || mcp == nil {
			return fmt.Errorf("OpenCode mcp must be a JSON object")
		}
	}
	if mcp == nil {
		mcp = map[string]json.RawMessage{}
	}
	mcp["servers"] = encoded
	mcpEncoded, err := json.Marshal(mcp)
	if err != nil {
		return err
	}
	root["mcp"] = mcpEncoded
	return nil
}

func jsonRegistrationEntry(id, binary string, args []string, env map[string]string) (map[string]any, error) {
	if id == "gemini-cli" {
		entry := map[string]any{"command": binary, "args": args}
		if len(env) > 0 {
			entry["env"] = env
		}
		return entry, nil
	}
	command := append([]string{binary}, args...)
	entry := map[string]any{"type": "local", "command": command}
	if len(env) > 0 {
		entry["environment"] = env
	}
	return entry, nil
}

func inspectJSONRegistration(id, path, name, binary string, args []string, env map[string]string) (string, string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "not-present", "client config file does not exist yet", nil
	}
	if err != nil {
		return "", "", err
	}
	root, err := decodeJSONRoot(data, true)
	if err != nil {
		return "", "", fmt.Errorf("invalid %s JSON config: %w", id, err)
	}
	servers, err := jsonServerMap(id, root)
	if err != nil {
		return "", "", err
	}
	raw, exists := servers[name]
	if !exists {
		return "not-present", "server name is not present in the client MCP registry", nil
	}
	var current map[string]any
	if err := json.Unmarshal(raw, &current); err != nil || current == nil {
		return "conflict", "existing server entry is not an object", nil
	}
	want, _ := jsonRegistrationEntry(id, binary, args, env)
	if id == "gemini-cli" {
		for key := range current {
			if key != "command" && key != "args" && key != "env" && key != "cwd" && key != "timeout" && key != "trust" && key != "description" && key != "includeTools" && key != "excludeTools" {
				return "conflict", "existing Gemini entry contains unsupported fields", nil
			}
		}
	} else {
		for key := range current {
			if key != "type" && key != "command" && key != "environment" && key != "cwd" && key != "disabled" && key != "timeout" && key != "protocol" && key != "pool" && key != "codemode" {
				return "conflict", "existing OpenCode entry contains unsupported fields", nil
			}
		}
	}
	if reflect.DeepEqual(normalizeJSON(current), normalizeJSON(want)) {
		return "already-managed", "an identical MCP registration already exists", nil
	}
	return "conflict", "server name exists with a different command, arguments or environment; refusing to overwrite", nil
}

func normalizeJSON(value any) any {
	data, _ := json.Marshal(value)
	var normalized any
	_ = json.Unmarshal(data, &normalized)
	return normalized
}

func mergeJSONRegistration(id string, latest []byte, latestExists bool, staged []byte, name, binary string, args []string, env map[string]string) ([]byte, bool, error) {
	liveRoot, err := decodeJSONRoot(latest, latestExists)
	if err != nil {
		return nil, false, fmt.Errorf("parse latest %s JSON: %w", id, err)
	}
	stageRoot, err := decodeJSONRoot(staged, true)
	if err != nil {
		return nil, false, fmt.Errorf("parse staged %s JSON: %w", id, err)
	}
	liveServers, err := jsonServerMap(id, liveRoot)
	if err != nil {
		return nil, false, err
	}
	stageServers, err := jsonServerMap(id, stageRoot)
	if err != nil {
		return nil, false, err
	}
	entry, exists := stageServers[name]
	if !exists {
		return nil, false, fmt.Errorf("staged %s registration is missing", id)
	}
	if current, exists := liveServers[name]; exists {
		if reflect.DeepEqual(normalizeJSON(current), normalizeJSON(entry)) {
			return latest, true, nil
		}
		return nil, false, fmt.Errorf("live %s server name %q was added or changed while staging", id, name)
	}
	liveServers[name] = entry
	if err := setJSONServerMap(id, liveRoot, liveServers); err != nil {
		return nil, false, err
	}
	updated, err := json.MarshalIndent(liveRoot, "", "  ")
	if err != nil {
		return nil, false, err
	}
	return append(updated, '\n'), false, nil
}

func stripJSONRegistration(id string, data []byte, name string) (any, error) {
	root, err := decodeJSONRoot(data, true)
	if err != nil {
		return nil, fmt.Errorf("parse %s config: %w", id, err)
	}
	servers, err := jsonServerMap(id, root)
	if err != nil {
		return nil, err
	}
	delete(servers, name)
	if id == "gemini-cli" && len(servers) == 0 {
		delete(root, "mcpServers")
	} else if id == "opencode" && len(servers) == 0 {
		var mcp map[string]json.RawMessage
		if raw, ok := root["mcp"]; ok {
			_ = json.Unmarshal(raw, &mcp)
		}
		delete(mcp, "servers")
		if len(mcp) == 0 {
			delete(root, "mcp")
		} else {
			encoded, _ := json.Marshal(mcp)
			root["mcp"] = encoded
		}
	} else if len(servers) > 0 {
		if err := setJSONServerMap(id, root, servers); err != nil {
			return nil, err
		}
	}
	return root, nil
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
