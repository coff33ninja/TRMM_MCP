package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/coff33ninja/trmm-mcp/client-installer/internal/clients"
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

func usage() {
	fmt.Print(strings.TrimSpace(`trmm-mcp-setup - optional AI-client registration helper

Usage:
  trmm-mcp-setup detect [--json]
  trmm-mcp-setup plan --binary <absolute-path> [--client ID|all] [--mode standalone|integrated] [--config PATH] [--json]
  trmm-mcp-setup version
  trmm-mcp-setup help

detect and plan are read-only. They do not launch AI clients or edit files.
Registration and removal are not implemented in this preview.
`) + "\n")
}
