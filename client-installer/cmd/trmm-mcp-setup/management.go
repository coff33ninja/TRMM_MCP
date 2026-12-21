package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/coff33ninja/trmm-mcp/client-installer/internal/cliadapter"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/clients"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/configedit"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/jsonc"
	"github.com/pelletier/go-toml/v2"
)

type registrationState struct {
	ClientID         string   `json:"client_id"`
	ClientName       string   `json:"client_name"`
	Detected         bool     `json:"detected"`
	ConfigPath       string   `json:"config_path"`
	ServerConfigPath string   `json:"server_config_path,omitempty"`
	ConfigExists     bool     `json:"config_exists"`
	Status           string   `json:"status"`
	Command          string   `json:"command,omitempty"`
	Arguments        []string `json:"arguments,omitempty"`
	EnvironmentKeys  []string `json:"environment_keys,omitempty"`
	WritePermission  string   `json:"write_permission,omitempty"`
	CommandExists    bool     `json:"command_exists,omitempty"`
	Reason           string   `json:"reason,omitempty"`
	Recovery         []string `json:"recovery,omitempty"`
}
type statusReport struct {
	SchemaVersion     int                 `json:"schema_version"`
	ServerName        string              `json:"server_name"`
	Registrations     []registrationState `json:"registrations"`
	RecoveryDirectory string              `json:"recovery_directory"`
	RecoveryBackups   []string            `json:"recovery_backups"`
	Notice            string              `json:"notice"`
}
type diagnostic struct {
	Severity    string `json:"severity"`
	Code        string `json:"code"`
	Target      string `json:"target,omitempty"`
	Message     string `json:"message"`
	Remediation string `json:"remediation,omitempty"`
}
type doctorReport struct {
	SchemaVersion    int          `json:"schema_version"`
	Healthy          bool         `json:"healthy"`
	SetupExecutable  string       `json:"setup_executable"`
	ServerExecutable string       `json:"server_executable,omitempty"`
	Diagnostics      []diagnostic `json:"diagnostics"`
}

func status(args []string) {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	name := fs.String("name", "trmm-mcp", "managed MCP server name")
	clientID := fs.String("client", "all", "client ID or all")
	jsonOutput := fs.Bool("json", false, "write machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "status does not accept positional arguments")
		os.Exit(2)
	}
	report, err := collectStatus(*name, *clientID)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *jsonOutput {
		writeJSON(report)
		return
	}
	fmt.Printf("Registration status for %q", report.ServerName)
	fmt.Println()
	for _, item := range report.Registrations {
		fmt.Println()
		fmt.Printf("%-18s %-18s %s", item.ClientID, item.Status, item.ConfigPath)
		fmt.Println()
		if item.Command != "" {
			fmt.Printf("  command: %s %s", item.Command, strings.Join(item.Arguments, " "))
			fmt.Println()
		}
		if item.WritePermission != "" {
			fmt.Printf("  Tactical permission: %s", item.WritePermission)
			fmt.Println()
		}
		if item.Reason != "" {
			fmt.Printf("  note: %s", item.Reason)
			fmt.Println()
		}
		for _, recovery := range item.Recovery {
			fmt.Printf("  recovery: %s", recovery)
			fmt.Println()
		}
	}
	fmt.Println()
	fmt.Printf("Recovery directory: %s", report.RecoveryDirectory)
	fmt.Println()
	for _, backup := range report.RecoveryBackups {
		fmt.Printf("  backup: %s", backup)
		fmt.Println()
	}
	fmt.Println(report.Notice)
}

func collectStatus(name, clientID string) (statusReport, error) {
	return collectStatusFrom(name, clientID, clients.NewDetector().DetectAll(), recoveryDirectory())
}

// collectStatusFrom keeps status aggregation independent of host-specific
// discovery and user-directory rules. This also lets tests exercise recovery
// association with an explicit client inventory and recovery directory.
func collectStatusFrom(name, clientID string, detected []clients.Client, recoveryDir string) (statusReport, error) {
	report := statusReport{SchemaVersion: 1, ServerName: name, Registrations: []registrationState{}, RecoveryBackups: []string{}, RecoveryDirectory: recoveryDir, Notice: "Status is read-only. Environment values are redacted; only key names and the TRMM_ALLOW_WRITE boolean are shown. Undo requires the exact backup path created by apply."}
	known := false
	for _, client := range detected {
		if clientID != "all" && client.ID != clientID {
			continue
		}
		known = true
		for _, path := range client.ConfigPaths {
			if path == "" {
				continue
			}
			state := inspectRegistration(client, path, name)
			state.Detected = client.Detected
			if state.ConfigExists || state.Status == "invalid-config" || state.Status == "unreadable" || client.Detected {
				report.Registrations = append(report.Registrations, state)
			}
		}
	}
	if !known {
		return report, fmt.Errorf("unknown client ID %q", clientID)
	}
	if entries, err := os.ReadDir(report.RecoveryDirectory); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".recovery.json") {
				continue
			}
			indexPath := filepath.Join(report.RecoveryDirectory, entry.Name())
			data, readErr := os.ReadFile(indexPath)
			if readErr != nil {
				continue
			}
			var record recoveryIndex
			if json.Unmarshal(data, &record) != nil || record.SchemaVersion != 1 || record.ServerName != name || record.BackupPath == "" {
				continue
			}
			if clientID != "all" && record.ClientID != clientID {
				continue
			}
			backupInfo, backupErr := os.Stat(record.BackupPath)
			backupAvailable := backupErr == nil && !backupInfo.IsDir()
			if backupAvailable {
				report.RecoveryBackups = append(report.RecoveryBackups, record.BackupPath)
			}
			for i := range report.Registrations {
				if report.Registrations[i].ClientID == record.ClientID && filepath.Clean(report.Registrations[i].ConfigPath) == filepath.Clean(record.ConfigPath) {
					if backupAvailable {
						report.Registrations[i].Recovery = append(report.Registrations[i].Recovery, "backup: "+record.BackupPath+" (undo with trmm-mcp-setup undo --backup <path>)")
					} else {
						report.Registrations[i].Recovery = append(report.Registrations[i].Recovery, "indexed backup is missing: "+record.BackupPath)
					}
				}
			}
		}
		sort.Strings(report.RecoveryBackups)
	}
	return report, nil
}

func inspectRegistration(client clients.Client, path, name string) registrationState {
	s := registrationState{ClientID: client.ID, ClientName: client.Name, ConfigPath: path, Status: "not-registered"}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		s.Reason = "configuration file does not exist"
		return s
	}
	if err != nil {
		s.Status = "unreadable"
		s.Reason = err.Error()
		return s
	}
	s.ConfigExists = true
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		s.Status = "unsafe-target"
		s.Reason = "configuration target is not a regular non-symlink file"
		return s
	}
	data, err := os.ReadFile(path)
	if err != nil {
		s.Status = "unreadable"
		s.Reason = err.Error()
		return s
	}
	var command string
	var argv []string
	var env map[string]string
	var found bool
	if client.ID == "codex-cli" {
		var root map[string]any
		if err := toml.Unmarshal(data, &root); err != nil {
			s.Status = "invalid-config"
			s.Reason = "invalid TOML: " + err.Error()
			return s
		}
		servers, _ := root["mcp_servers"].(map[string]any)
		entry, _ := servers[name].(map[string]any)
		if entry != nil {
			found = true
			command, _ = entry["command"].(string)
			if values, ok := entry["args"].([]any); ok {
				for _, value := range values {
					if arg, ok := value.(string); ok {
						argv = append(argv, arg)
					}
				}
			}
			env = stringMap(entry["env"])
		}
	} else {
		var root map[string]json.RawMessage
		if err := jsonc.Decode(data, &root); err != nil {
			s.Status = "invalid-config"
			s.Reason = "invalid JSON/JSONC: " + err.Error()
			return s
		}
		var raw json.RawMessage
		if client.ID == "opencode" || client.ID == "vscode-copilot" {
			var mcp map[string]json.RawMessage
			if len(root["mcp"]) > 0 {
				if err := jsonc.Decode(root["mcp"], &mcp); err != nil {
					s.Status = "invalid-config"
					s.Reason = "mcp object: " + err.Error()
					return s
				}
			}
			var servers map[string]json.RawMessage
			if len(mcp["servers"]) > 0 {
				if err := jsonc.Decode(mcp["servers"], &servers); err != nil {
					s.Status = "invalid-config"
					s.Reason = "mcp.servers: " + err.Error()
					return s
				}
			}
			raw = servers[name]
		} else {
			var servers map[string]json.RawMessage
			if len(root["mcpServers"]) > 0 {
				if err := jsonc.Decode(root["mcpServers"], &servers); err != nil {
					s.Status = "invalid-config"
					s.Reason = "mcpServers: " + err.Error()
					return s
				}
			}
			raw = servers[name]
		}
		if len(raw) > 0 {
			var entry map[string]json.RawMessage
			if err := jsonc.Decode(raw, &entry); err != nil {
				s.Status = "invalid-config"
				s.Reason = "registration entry: " + err.Error()
				return s
			}
			found = true
			if client.ID == "opencode" {
				var parts []string
				_ = jsonc.Decode(entry["command"], &parts)
				if len(parts) > 0 {
					command = parts[0]
					argv = append(argv, parts[1:]...)
				}
				env = decodeStringMap(entry["environment"])
			} else {
				_ = jsonc.Decode(entry["command"], &command)
				_ = jsonc.Decode(entry["args"], &argv)
				env = decodeStringMap(entry["env"])
			}
		}
	}
	if !found {
		return s
	}
	s.Command, s.Arguments = command, argv
	for key := range env {
		s.EnvironmentKeys = append(s.EnvironmentKeys, key)
	}
	sort.Strings(s.EnvironmentKeys)
	if value, ok := env["TRMM_ALLOW_WRITE"]; ok {
		switch value {
		case "true":
			s.WritePermission = "write-enabled"
		case "false":
			s.WritePermission = "read-only"
		default:
			s.WritePermission = "invalid-value"
		}
	}
	if command == "" {
		s.Status = "invalid-registration"
		s.Reason = "registration has no command"
		return s
	}
	if !isTRMMCommand(command) {
		s.Status = "name-conflict"
		s.Reason = "the selected name exists, but its command does not identify trmm-mcp"
		return s
	}
	s.CommandExists = commandReachable(command)
	if !s.CommandExists {
		s.Status = "broken-command"
		s.Reason = "registered executable is not currently reachable"
		return s
	}
	if !validServerArguments(argv) {
		s.Status = "invalid-registration"
		s.Reason = "server arguments must be exactly -standalone or -config followed by an absolute path"
		return s
	}
	if len(argv) == 2 && argv[0] == "-config" {
		s.ServerConfigPath = filepath.Clean(argv[1])
		configInfo, configErr := os.Lstat(s.ServerConfigPath)
		if configErr != nil || configInfo.Mode()&os.ModeSymlink != 0 || !configInfo.Mode().IsRegular() {
			s.Status = "broken-config"
			s.Reason = "the registered server config is missing, unreadable or not a regular non-symlink file"
			return s
		}
		configBytes, configErr := os.ReadFile(s.ServerConfigPath)
		if configErr != nil {
			s.Status = "broken-config"
			s.Reason = "the registered server config file cannot be read: " + configErr.Error()
			return s
		}
		var serverConfig map[string]any
		if configErr := toml.Unmarshal(configBytes, &serverConfig); configErr != nil {
			s.Status = "broken-config"
			s.Reason = "the registered server config is invalid TOML: " + configErr.Error()
			return s
		}
	}
	s.Status = "managed"
	s.Recovery = append(s.Recovery, "Use the backup path returned by the original apply operation with: trmm-mcp-setup undo --backup <path>.")
	return s
}

func validServerArguments(args []string) bool {
	if len(args) == 1 && args[0] == "-standalone" {
		return true
	}
	return len(args) == 2 && args[0] == "-config" && filepath.IsAbs(args[1])
}

func isTRMMCommand(command string) bool {
	base := strings.ToLower(filepath.Base(command))
	return base == "trmm-mcp" || base == "trmm-mcp.exe"
}
func commandReachable(command string) bool {
	var path string
	if filepath.IsAbs(command) {
		path = command
	} else {
		resolved, err := exec.LookPath(command)
		if err != nil {
			return false
		}
		path = resolved
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		return false
	}
	return true
}
func stringMap(value any) map[string]string {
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
func decodeStringMap(raw json.RawMessage) map[string]string {
	out := map[string]string{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}
func recoveryDirectory() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "trmm-mcp", "transactions")
}

func doctor(args []string) {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	binary := fs.String("binary", "", "absolute path to the trmm-mcp server executable")
	name := fs.String("name", "trmm-mcp", "managed MCP server name")
	jsonOutput := fs.Bool("json", false, "write machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "doctor does not accept positional arguments")
		os.Exit(2)
	}
	setupPath, setupErr := os.Executable()
	if setupErr != nil {
		setupPath = ""
	}
	serverPath := *binary
	if serverPath == "" && setupPath != "" {
		candidate := filepath.Join(filepath.Dir(setupPath), "trmm-mcp"+executableSuffix())
		if fileExists(candidate) {
			serverPath = candidate
		}
	}
	report := doctorReport{SchemaVersion: 1, SetupExecutable: setupPath, ServerExecutable: serverPath, Diagnostics: []diagnostic{}}
	add := func(severity, code, target, message, remediation string) {
		report.Diagnostics = append(report.Diagnostics, diagnostic{Severity: severity, Code: code, Target: target, Message: message, Remediation: remediation})
	}
	if setupPath == "" || !fileExists(setupPath) {
		add("error", "setup-executable-missing", setupPath, "The setup helper executable could not be resolved.", "Reinstall the Windows MSI or rebuild trmm-mcp-setup from client-installer/.")
	}
	if serverPath == "" {
		add("warning", "server-executable-not-found", "", "The core server was not found beside the setup helper.", "Pass --binary with the absolute path to trmm-mcp.exe.")
	}
	if serverPath != "" && !filepath.IsAbs(serverPath) {
		add("error", "server-path-not-absolute", serverPath, "The server executable path must be absolute.", "Pass an absolute path with --binary.")
	}
	if serverPath != "" {
		info, err := os.Stat(serverPath)
		if err != nil || info.IsDir() {
			add("error", "server-executable-invalid", serverPath, "The server path is missing or is not a file.", "Reinstall the core server or pass a valid --binary path.")
		} else if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
			add("error", "server-not-executable", serverPath, "The server file has no execute permission.", "Restore execute permission on the server executable.")
		}
	}
	detected := clients.NewDetector().DetectAll()
	for _, client := range detected {
		if client.Executable != "" && client.VersionStatus == "unsupported" {
			add("warning", "client-version-unsupported", client.ID, fmt.Sprintf("%s version %s is outside the tested apply range.", client.Name, client.Version), "Use a tested client version; apply remains disabled until compatibility is validated.")
		}
		if client.Executable != "" && client.VersionStatus == "unavailable" {
			add("warning", "client-version-unavailable", client.ID, client.Name+" was detected but its version could not be verified.", "Check the client CLI installation and runtime dependencies.")
		}
		for _, path := range client.ExistingConfigPaths {
			info, err := os.Lstat(path)
			if err != nil {
				add("error", "config-stat-failed", path, err.Error(), "Check the client profile path and permissions.")
				continue
			}
			if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
				add("error", "config-unsafe-target", path, "Configuration target is not a regular non-symlink file.", "Select a regular user-owned configuration file; symlinks are refused.")
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				add("error", "config-unreadable", path, err.Error(), "Check file and parent-directory read permissions.")
				continue
			}
			if info.Mode().Perm()&0o222 == 0 {
				add("warning", "config-read-only", path, "The configuration file has no write permission bits.", "Review the file's permissions before applying a registration.")
			} else if handle, openErr := os.OpenFile(path, os.O_WRONLY, 0); openErr != nil {
				add("warning", "config-not-writable", path, openErr.Error(), "Check the file ACL, ownership and whether another process is locking the configuration.")
			} else {
				_ = handle.Close()
			}
			switch strings.ToLower(filepath.Ext(path)) {
			case ".json", ".jsonc":
				var value any
				if err := jsonc.Decode(data, &value); err != nil {
					add("error", "config-invalid-jsonc", path, err.Error(), "Repair JSON/JSONC syntax and duplicate keys before applying registrations.")
				}
			case ".toml":
				var value map[string]any
				if err := toml.Unmarshal(data, &value); err != nil {
					add("error", "config-invalid-toml", path, err.Error(), "Repair TOML syntax before applying registrations.")
				}
			}
		}
		if client.Detected && client.Executable == "" && client.SupportLevel == "cli-managed" {
			add("warning", "client-cli-missing", client.ID, client.Name+" was detected but its CLI is not on PATH.", "Install the documented client CLI or add its executable to PATH.")
		}
	}
	if state, err := collectStatus(*name, "all"); err == nil {
		for _, reg := range state.Registrations {
			switch reg.Status {
			case "broken-command":
				add("error", "registration-command-missing", reg.ConfigPath, "An existing registration points to a missing executable.", "Reinstall trmm-mcp or use the transaction backup to recover.")
			case "name-conflict":
				add("warning", "registration-name-conflict", reg.ConfigPath, "The configured server name belongs to a different command.", "Choose a different server name; the installer will not overwrite the existing entry.")
			case "invalid-registration":
				add("error", "registration-invalid", reg.ConfigPath, reg.Reason, "Remove or repair the malformed registration using the client's own settings UI after backing up the file.")
			case "broken-config":
				code := "server-config-invalid"
				if strings.Contains(reg.Reason, "cannot be read") {
					code = "server-config-unavailable"
				}
				add("error", code, reg.ServerConfigPath, reg.Reason, "Restore or repair the server TOML config file, then update the registration to a valid absolute config path if necessary.")
			case "managed":
				if reg.ServerConfigPath != "" && runtime.GOOS != "windows" {
					if info, statErr := os.Stat(reg.ServerConfigPath); statErr == nil && info.Mode().Perm()&0o077 != 0 {
						add("warning", "server-config-permissions-too-open", reg.ServerConfigPath, "The server config is readable by group or other users and may contain an API key.", "Restrict the server config to the owning user (for example, chmod 600).")
					}
				}
			case "invalid-config", "unsafe-target", "unreadable":
				add("error", "registration-config-"+reg.Status, reg.ConfigPath, reg.Reason, "Repair the client configuration or its permissions before applying changes.")
			}
		}
	}
	if len(report.Diagnostics) == 0 {
		add("info", "all-checks-passed", "", "No installation, client configuration or registration problems were detected.", "")
	}
	report.Healthy = true
	for _, item := range report.Diagnostics {
		if item.Severity == "error" {
			report.Healthy = false
		}
	}
	if *jsonOutput {
		writeJSON(report)
		if !report.Healthy {
			os.Exit(1)
		}
		return
	}
	if report.Healthy {
		fmt.Println("Doctor: no blocking errors")
	} else {
		fmt.Println("Doctor: blocking errors found")
	}
	for _, item := range report.Diagnostics {
		fmt.Printf("[%s] %s: %s", strings.ToUpper(item.Severity), item.Code, item.Message)
		fmt.Println()
		if item.Remediation != "" {
			fmt.Printf("  fix: %s", item.Remediation)
			fmt.Println()
		}
	}
	if !report.Healthy {
		os.Exit(1)
	}
}
func executableSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
func fileExists(path string) bool { info, err := os.Stat(path); return err == nil && !info.IsDir() }
func writeJSON(value any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type recoveryIndex struct {
	SchemaVersion int    `json:"schema_version"`
	ClientID      string `json:"client_id"`
	ServerName    string `json:"server_name"`
	ConfigPath    string `json:"config_path"`
	BackupPath    string `json:"backup_path"`
	CreatedAt     string `json:"created_at"`
}

func recordRecovery(clientID, serverName string, result any) error {
	return recordRecoveryAt(recoveryDirectory(), clientID, serverName, result)
}

func recordRecoveryAt(dir, clientID, serverName string, result any) error {
	var configPath, backupPath, state string
	switch value := result.(type) {
	case configedit.ApplyResult:
		configPath, backupPath, state = value.ConfigPath, value.BackupPath, value.Status
	case cliadapter.Result:
		configPath, backupPath, state = value.ConfigPath, value.BackupPath, value.Status
	default:
		return nil
	}
	if state != "applied" || backupPath == "" {
		return nil
	}
	if !filepath.IsAbs(configPath) || !filepath.IsAbs(backupPath) {
		return fmt.Errorf("recovery paths must be absolute")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	record := recoveryIndex{SchemaVersion: 1, ClientID: clientID, ServerName: serverName, ConfigPath: filepath.Clean(configPath), BackupPath: filepath.Clean(backupPath), CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, clientID+"-"+fmt.Sprint(time.Now().UnixNano())+".recovery.json")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err = file.Write(append(data, byte(10))); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return err
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return err
	}
	return file.Close()
}

func removeRecoveryIndex(backupPath string) {
	removeRecoveryIndexAt(recoveryDirectory(), backupPath)
}

func removeRecoveryIndexAt(dir, backupPath string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".recovery.json") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var record recoveryIndex
		if json.Unmarshal(data, &record) == nil && sameRecoveryPath(record.BackupPath, backupPath) {
			_ = os.Remove(path)
		}
	}
}
func sameRecoveryPath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
