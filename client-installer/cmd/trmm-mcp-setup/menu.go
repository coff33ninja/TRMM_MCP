package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

func showMenu() {
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		fmt.Fprintln(os.Stderr, "menu requires an interactive terminal; use help, detect, status, doctor or the documentation files directly")
		os.Exit(2)
	}
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Println()
		fmt.Printf("trmm-mcp setup and information menu (%s)\n", version)
		fmt.Println("  1. MIT License")
		fmt.Println("  2. Project and installer notice")
		fmt.Println("  3. Current release notes")
		fmt.Println("  4. Project overview")
		fmt.Println("  5. Windows installation guide")
		fmt.Println("  6. AI-client installer guide")
		fmt.Println("  7. Security audit and known limitations")
		fmt.Println("  8. Setup command reference")
		fmt.Println("  0. Exit")
		fmt.Print("Select an item: ")
		choice, readErr := reader.ReadString('\n')
		if readErr != nil && readErr != io.EOF {
			fmt.Fprintln(os.Stderr, readErr)
			return
		}
		switch strings.TrimSpace(choice) {
		case "0", "q", "Q":
			return
		case "1", "2", "3", "4", "5", "6", "7":
			index := map[string]int{"1": 0, "2": 1, "3": 2, "4": 3, "5": 4, "6": 5, "7": 6}[strings.TrimSpace(choice)]
			document := installerDocuments[index]
			content, err := readInstallerDocument(document.path)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s: %v\n", document.title, err)
			} else {
				fmt.Printf("\n===== %s =====\n%s\n", document.title, content)
			}
		case "8":
			fmt.Println()
			fmt.Println("Read-only:")
			fmt.Println("  trmm-mcp-setup detect")
			fmt.Println("  trmm-mcp-setup plan --binary <absolute-path> [--client ID|all]")
			fmt.Println("  trmm-mcp-setup status")
			fmt.Println("  trmm-mcp-setup doctor --binary <absolute-path>")
			fmt.Println()
			fmt.Println("Registration changes require --yes plus both --accept-license and --acknowledge-notice.")
			fmt.Println("Integrated mode also requires an explicit read-only or write-enabled permission choice.")
			fmt.Println("Review the plan before applying. Use the transaction backup with undo to recover.")
		default:
			fmt.Println("Choose a listed number, or 0 to exit.")
		}
		if readErr != nil {
			return
		}
	}
}
