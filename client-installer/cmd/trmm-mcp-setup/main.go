package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/coff33ninja/trmm-mcp/client-installer/internal/cliadapter"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/clients"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/configedit"
	"github.com/coff33ninja/trmm-mcp/client-installer/internal/plan"
)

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
	case "version":
		fmt.Println("trmm-mcp-setup dev (development build)")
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
		Notice:        "Detection is read-only. No client was launched and no configuration was changed.",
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

	fmt.Printf("Read-only registration plan for %s (%s mode)\n", report.BinaryPath, *mode)
	for _, item := range report.Plans {
		fmt.Printf("\n%s [%s] %s via %s\n", item.ClientName, item.ClientID, item.Action, item.Method)
		if item.Executable != "" {
			encoded, _ := json.Marshal(item.Arguments)
			fmt.Printf("  command: %s %s\n", item.Executable, encoded)
		}
		if item.ConfigPath != "" {
			fmt.Printf("  config: %s\n", item.ConfigPath)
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
	name := fs.String("name", "trmm-mcp", "MCP server name")
	mode := fs.String("mode", "standalone", "standalone or integrated")
	config := fs.String("config", "", "absolute core config path for integrated mode")
	confirm := fs.Bool("yes", false, "confirm modifying the selected client configuration")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 0 || !*confirm {
		fmt.Fprintln(os.Stderr, "apply requires --yes and does not accept positional arguments")
		os.Exit(2)
	}
	if !cliadapter.Supported(*clientID) && *clientID != "claude-desktop" && *clientID != "cursor" && *clientID != "windsurf" {
		fmt.Fprintln(os.Stderr, "apply supports Claude Code, Codex CLI, Claude Desktop, Cursor and Windsurf")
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
	if selected == nil || !selected.Detected || len(selected.ConfigPaths) == 0 {
		fmt.Fprintln(os.Stderr, "selected client or its known configuration target was not detected")
		os.Exit(2)
	}
	serverArgs := []string{"-standalone"}
	if *mode == "integrated" {
		if *config == "" || !filepath.IsAbs(*config) {
			fmt.Fprintln(os.Stderr, "integrated mode requires an absolute --config path")
			os.Exit(2)
		}
		serverArgs = []string{"-config", filepath.Clean(*config)}
	} else if *mode != "standalone" {
		fmt.Fprintln(os.Stderr, "mode must be standalone or integrated")
		os.Exit(2)
	}
	var result any
	var err error
	if cliadapter.Supported(*clientID) {
		if selected.Executable == "" || len(selected.ConfigPaths) == 0 {
			fmt.Fprintln(os.Stderr, "selected client CLI or configuration path was not detected")
			os.Exit(2)
		}
		result, err = cliadapter.Apply(context.Background(), cliadapter.ExecRunner{}, *clientID, selected.Executable, selected.ConfigPaths[0], *backup, *name, *binary, serverArgs)
	} else {
		result, err = configedit.Apply(selected.ConfigPaths[0], *backup, *name, *binary, serverArgs)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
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
  trmm-mcp-setup plan --binary <absolute-path> [--client ID|all] [--mode standalone|integrated] [--config PATH] [--json]
  trmm-mcp-setup apply --client <claude-code|codex-cli|claude-desktop|cursor|windsurf> --binary PATH --backup PATH --yes [--name NAME]
  trmm-mcp-setup undo --backup PATH
  trmm-mcp-setup version
  trmm-mcp-setup help

detect and plan are read-only. apply requires explicit --yes and a separate backup path.
undo restores only when the configuration has not changed since apply.
Apply/undo support Claude Code and Codex CLI through their official CLIs, plus Claude Desktop, Cursor and Windsurf JSON configs. CLI transactions use exact config snapshots and refuse rollback after subsequent edits.
`) + "\n")
}
