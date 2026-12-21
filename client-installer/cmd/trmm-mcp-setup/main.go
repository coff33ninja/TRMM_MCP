package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/coff33ninja/trmm-mcp/client-installer/internal/cliadapter"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/clients"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/configedit"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/plan"
	"golang.org/x/term"
)

var version = "dev"

type detectionReport struct {
	SchemaVersion int              `json:"schema_version"`
	Mode          string           `json:"mode"`
	Clients       []clients.Client `json:"clients"`
	Notice        string           `json:"notice"`
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "detect":
		detect(os.Args[2:])
	case "plan":
		makePlan(os.Args[2:])
	case "apply":
		applyRegistration(os.Args[2:])
	case "undo":
		undoRegistration(os.Args[2:])
	case "status":
		status(os.Args[2:])
	case "doctor":
		doctor(os.Args[2:])
	case "menu":
		if len(os.Args) != 2 {
			fmt.Fprintln(os.Stderr, "menu does not accept arguments")
			os.Exit(2)
		}
		showMenu()
	case "version":
		fmt.Printf("trmm-mcp-setup %s\n", version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func detect(args []string) {
	fs := flag.NewFlagSet("detect", flag.ContinueOnError)
	jsonOutput := fs.Bool("json", false, "write machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "detect does not accept positional arguments")
		os.Exit(2)
	}

	report := detectionReport{
		SchemaVersion: 1,
		Mode:          "read-only",
		Clients:       clients.NewDetector().DetectAll(),
		Notice:        "Detection is read-only. Claude Code and Codex are queried only with --version; no client UI is opened and no configuration is changed.",
	}
	if *jsonOutput {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	fmt.Printf("%-18s %-32s %-14s %s\n", "CLIENT", "NAME", "STATUS", "SUPPORT")
	for _, client := range report.Clients {
		status := "not found"
		if client.Detected {
			status = "detected"
		}
		fmt.Printf("%-18s %-32s %-14s %s\n", client.ID, client.Name, status, client.SupportLevel)
		for _, path := range client.ExistingConfigPaths {
			fmt.Printf("  config: %s\n", path)
		}
		if client.Executable != "" {
			fmt.Printf("  executable: %s\n", client.Executable)
		}
		if client.Version != "" {
			fmt.Printf("  version: %s (%s)\n", client.Version, client.VersionStatus)
		} else if client.VersionStatus != "" {
			fmt.Printf("  version: %s\n", client.VersionStatus)
		}
		for _, note := range client.Notes {
			fmt.Printf("  note: %s\n", note)
		}
	}
	fmt.Println(report.Notice)
}

func makePlan(args []string) {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	binary := fs.String("binary", "", "absolute path to the trmm-mcp executable")
	clientID := fs.String("client", "all", "client ID or all")
	mode := fs.String("mode", "standalone", "standalone or integrated")
	permission := fs.String("permission", "", "integrated mode permission: read-only or write-enabled (preview defaults to read-only)")
	configPath := fs.String("config", "", "absolute core config path for integrated mode")
	serverName := fs.String("name", "trmm-mcp", "MCP server name to register")
	jsonOutput := fs.Bool("json", false, "write machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "plan does not accept positional arguments")
		os.Exit(2)
	}

	detected := clients.NewDetector().DetectAll()
	selected := detected
	if *clientID != "all" {
		selected = nil
		for _, client := range detected {
			if client.ID == *clientID {
				selected = append(selected, client)
				break
			}
		}
		if len(selected) == 0 {
			fmt.Fprintf(os.Stderr, "unknown client ID %q\n", *clientID)
			os.Exit(2)
		}
	}

	report, err := plan.Build(plan.Request{
		BinaryPath: *binary,
		ConfigPath: *configPath,
		Mode:       *mode,
		Permission: *permission,
		ServerName: *serverName,
		Clients:    selected,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if *jsonOutput {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	fmt.Printf("Read-only registration plan for %s (%s mode, %s permission)\n", report.BinaryPath, *mode, report.PermissionMode)
	for _, item := range report.Plans {
		fmt.Printf("\n%s [%s] %s via %s\n", item.ClientName, item.ClientID, item.Action, item.Method)
		if item.Executable != "" {
			encoded, _ := json.Marshal(item.Arguments)
			fmt.Printf("  command: %s %s\n", item.Executable, encoded)
		}
		if item.ConfigPath != "" {
			fmt.Printf("  config: %s\n", item.ConfigPath)
		}
		for key, value := range item.Environment {
			fmt.Printf("  environment: %s=%s\n", key, value)
		}
		if item.Inspection != nil {
			fmt.Printf("  existing entry: %s (%s)\n", item.Inspection.Status, item.Inspection.Reason)
		} else if item.ConflictCheck == "not-supported" {
			fmt.Println("  existing entry: not inspected by this client adapter")
		}
		if item.ConfigSnippet != nil {
			encoded, _ := json.MarshalIndent(item.ConfigSnippet, "  ", "  ")
			fmt.Printf("  snippet: %s\n", encoded)
		}
		for _, note := range item.Notes {
			fmt.Printf("  note: %s\n", note)
		}
	}
	fmt.Println(report.Notice)
}

func applyRegistration(args []string) {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	clientID := fs.String("client", "", "client ID: claude-code, codex-cli, claude-desktop, cursor or windsurf")
	binary := fs.String("binary", "", "absolute path to trmm-mcp executable")
	backup := fs.String("backup", "", "absolute path for the transaction backup")
	configPathOverride := fs.String("config-path", "", "optional absolute client configuration path override (useful for named profiles and testing)")
	name := fs.String("name", "trmm-mcp", "MCP server name")
	mode := fs.String("mode", "standalone", "standalone or integrated")
	permission := fs.String("permission", "", "integrated mode permission: read-only or write-enabled; prompts if omitted")
	config := fs.String("config", "", "absolute core config path for integrated mode")
	confirm := fs.Bool("yes", false, "confirm modifying the selected client configuration")
	acceptLicense := fs.Bool("accept-license", false, "confirm review and acceptance of the MIT License")
	acknowledgeNotice := fs.Bool("acknowledge-notice", false, "confirm review of the project and installer notice")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 0 || !*confirm {
		fmt.Fprintln(os.Stderr, "apply requires --yes and does not accept positional arguments")
		os.Exit(2)
	}
	if !cliadapter.Supported(*clientID) && *clientID != "claude-desktop" && *clientID != "cursor" && *clientID != "windsurf" && *clientID != "antigravity" && *clientID != "vscode-copilot" {
		fmt.Fprintln(os.Stderr, "apply supports Claude Code, Codex CLI, Gemini CLI, OpenCode, VS Code, Claude Desktop, Cursor, Windsurf and Google Antigravity")
		os.Exit(2)
	}
	interactive := term.IsTerminal(int(os.Stdin.Fd()))
	if err := requireInstallerAcknowledgements(*acceptLicense, *acknowledgeNotice, interactive, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	detected := clients.NewDetector().DetectAll()
	var selected *clients.Client
	for i := range detected {
		if detected[i].ID == *clientID {
			selected = &detected[i]
			break
		}
	}
	if selected == nil || ((!selected.Detected || len(selected.ConfigPaths) == 0) && *configPathOverride == "") {
		fmt.Fprintln(os.Stderr, "selected client was not detected; use an explicit --config-path for a known custom profile")
		os.Exit(2)
	}
	if *mode != "standalone" && *mode != "integrated" {
		fmt.Fprintln(os.Stderr, "mode must be standalone or integrated")
		os.Exit(2)
	}
	if *configPathOverride != "" && !filepath.IsAbs(*configPathOverride) {
		fmt.Fprintln(os.Stderr, "--config-path must be absolute")
		os.Exit(2)
	}
	if *mode == "integrated" && (*config == "" || !filepath.IsAbs(*config)) {
		fmt.Fprintln(os.Stderr, "integrated mode requires an absolute --config path")
		os.Exit(2)
	}
	selectedPermission, err := selectPermission(*mode, *permission)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	environment := map[string]string(nil)
	if *mode == "integrated" {
		writeValue := "false"
		if selectedPermission == "write-enabled" {
			writeValue = "true"
		}
		environment = map[string]string{"TRMM_ALLOW_WRITE": writeValue}
	}
	serverArgs := []string{"-standalone"}
	if *mode == "integrated" {
		serverArgs = []string{"-config", filepath.Clean(*config)}
	}
	var result any
	configPath := preferredClientConfigPath(*selected)
	if *configPathOverride != "" {
		configPath = filepath.Clean(*configPathOverride)
	}
	switch {
	case *clientID == "vscode-copilot":
		result, err = configedit.ApplyJSONC(configPath, *backup, *name, *binary, serverArgs, environment, "vscode")
	case *clientID == "opencode" && strings.EqualFold(filepath.Ext(configPath), ".jsonc"):
		result, err = configedit.ApplyJSONC(configPath, *backup, *name, *binary, serverArgs, environment, "opencode")
	case cliadapter.Supported(*clientID):
		if selected.Executable == "" || len(selected.ConfigPaths) == 0 {
			fmt.Fprintln(os.Stderr, "selected client CLI or configuration path was not detected")
			os.Exit(2)
		}
		result, err = cliadapter.ApplyWithEnv(context.Background(), cliadapter.ExecRunner{}, *clientID, selected.Executable, configPath, *backup, *name, *binary, serverArgs, environment)
	default:
		result, err = configedit.ApplyWithEnv(configPath, *backup, *name, *binary, serverArgs, environment)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := recordRecovery(*clientID, *name, result); err != nil {
		fmt.Fprintf(os.Stderr, "warning: registration applied, but recovery index could not be saved: %v\n", err)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func preferredClientConfigPath(client clients.Client) string {
	if len(client.ExistingConfigPaths) > 0 {
		return client.ExistingConfigPaths[0]
	}
	if len(client.ConfigPaths) > 0 {
		return client.ConfigPaths[0]
	}
	return ""
}

func selectPermission(mode, requested string) (string, error) {
	return selectPermissionWithIO(mode, requested, term.IsTerminal(int(os.Stdin.Fd())), os.Stdin, os.Stdout)
}

func selectPermissionWithIO(mode, requested string, interactive bool, input io.Reader, output io.Writer) (string, error) {
	if mode != "integrated" {
		if requested != "" {
			return "", fmt.Errorf("--permission is only valid with --mode integrated")
		}
		if mode != "standalone" {
			return "", fmt.Errorf("mode must be standalone or integrated")
		}
		return "not-applicable", nil
	}
	if requested != "" {
		if requested != "read-only" && requested != "write-enabled" {
			return "", fmt.Errorf("--permission must be read-only or write-enabled")
		}
		return requested, nil
	}
	if !interactive {
		return "", fmt.Errorf("integrated mode requires an explicit --permission in non-interactive use")
	}
	fmt.Fprintln(output, "Tactical RMM permissions:")
	fmt.Fprintln(output, "  read-only: inspect and report; state-changing tools remain disabled")
	fmt.Fprintln(output, "  write-enabled: exposes management tools; consequential actions still require approval")
	fmt.Fprint(output, "Choose [R]ead-only or [W]rite-enabled (default: read-only): ")
	line, readErr := bufio.NewReader(input).ReadString('\n')
	if readErr != nil && readErr != io.EOF {
		return "", readErr
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "r", "read-only":
		return "read-only", nil
	case "w", "write", "write-enabled":
		return "write-enabled", nil
	default:
		return "", fmt.Errorf("unrecognized permission choice %q; no registration was changed", strings.TrimSpace(line))
	}
}

func undoRegistration(args []string) {
	fs := flag.NewFlagSet("undo", flag.ContinueOnError)
	backup := fs.String("backup", "", "absolute path to the transaction backup created by apply")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 0 || *backup == "" {
		fmt.Fprintln(os.Stderr, "undo requires --backup and does not accept positional arguments")
		os.Exit(2)
	}
	backupData, err := os.ReadFile(*backup)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var cliMarker struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(backupData, &cliMarker); err != nil {
		fmt.Fprintf(os.Stderr, "invalid transaction backup: %v\n", err)
		os.Exit(1)
	}
	var result any
	if cliMarker.ClientID != "" {
		result, err = cliadapter.Undo(*backup)
	} else {
		result, err = configedit.Undo(*backup)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	removeRecoveryIndex(*backup)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(strings.TrimSpace(`trmm-mcp-setup - optional AI-client registration helper

Usage:
  trmm-mcp-setup detect [--json]
  trmm-mcp-setup plan --binary <absolute-path> [--client ID|all] [--mode standalone|integrated] [--permission read-only|write-enabled] [--config PATH] [--json]
  trmm-mcp-setup apply --client <claude-code|codex-cli|gemini-cli|opencode|vscode-copilot|claude-desktop|cursor|windsurf|antigravity> --binary PATH --backup PATH --yes [--config-path PATH] [--mode standalone|integrated] [--config PATH] [--permission read-only|write-enabled] [--name NAME] [--accept-license] [--acknowledge-notice]
  trmm-mcp-setup undo --backup PATH
  trmm-mcp-setup status [--client ID|all] [--name NAME] [--json]
  trmm-mcp-setup doctor [--binary PATH] [--name NAME] [--json]
  trmm-mcp-setup menu
  trmm-mcp-setup version
  trmm-mcp-setup help

menu opens the interactive documentation and setup information menu. detect and plan are read-only. Integrated plan previews default to read-only unless --permission is supplied. Integrated apply asks for read-only or write-enabled permission unless --permission is supplied; non-interactive runs must pass it explicitly. apply also requires --yes and a separate backup path. Interactive apply displays the MIT License and project notice and asks for separate acknowledgements; non-interactive apply requires --accept-license and --acknowledge-notice.
undo restores only when the configuration has not changed since apply.
Apply/undo support Claude Code, Codex CLI, Gemini CLI and strict-JSON OpenCode through staged official CLIs; OpenCode JSONC and VS Code user settings use comment-preserving JSONC transactions; Claude Desktop, Cursor, Windsurf and Google Antigravity use guarded JSON transactions. CLI transactions use exact config snapshots and refuse rollback after subsequent edits. Gemini and OpenCode npm command shims are resolved to direct executable invocations; arbitrary shell shims are refused.
`) + "\n")
}
