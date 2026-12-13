package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/coff33ninja/trmm-mcp/internal/update"
	"github.com/coff33ninja/trmm-mcp/internal/version"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "trmm-mcp-update:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Printf("trmm-mcp-update %s\n", version.Version)
		return nil
	}
	if args[0] == "activate" {
		return runActivate(args[1:])
	}
	if args[0] != "check" && args[0] != "plan" && args[0] != "stage" {
		return usage()
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	channel := fs.String("channel", "stable", "release channel: stable or prerelease")
	goos := fs.String("os", runtime.GOOS, "target operating system")
	goarch := fs.String("arch", runtime.GOARCH, "target architecture")
	dest := fs.String("dest", defaultStagingDirectory(), "absolute staging directory (stage only)")
	yes := fs.Bool("yes", false, "approve downloading and staging a verified binary (stage only)")
	tokenEnv := fs.String("token-env", "TRMM_RELEASE_GITHUB_TOKEN", "environment variable containing a read-only GitHub token")
	timeout := fs.Duration("timeout", 3*time.Minute, "overall operation timeout")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if *channel != "stable" && *channel != "prerelease" {
		return fmt.Errorf("channel must be stable or prerelease")
	}
	if *timeout <= 0 {
		return fmt.Errorf("timeout must be positive")
	}
	if args[0] == "stage" && !*yes {
		return fmt.Errorf("stage writes files and requires explicit --yes approval")
	}
	token := strings.TrimSpace(os.Getenv(*tokenEnv))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("GH_TOKEN"))
	}
	if token == "" {
		token = strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	}
	if token == "" {
		return fmt.Errorf("GitHub token is required for the private repository; set %s (read-only Contents access)", *tokenEnv)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	client := &update.Client{Repository: update.DefaultRepository, Token: token}
	plan, err := client.Plan(ctx, *channel, *goos, *goarch)
	if err != nil {
		return err
	}
	if args[0] == "stage" {
		result, err := client.Stage(ctx, plan, *dest, *yes)
		if err != nil {
			return err
		}
		return printJSON(result)
	}
	return printJSON(plan)
}

func defaultStagingDirectory() string {
	cache, err := os.UserCacheDir()
	if err != nil || cache == "" {
		return filepath.Join(os.TempDir(), "trmm-mcp", "staging")
	}
	return filepath.Join(cache, "trmm-mcp", "staging")
}

func printJSON(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func usage() error {
	return fmt.Errorf("usage: trmm-mcp-update <check|plan|stage|activate|version>; stage requires --yes; activate requires --stage-dir PATH --install PATH --yes (Windows portable EXE only)")
}

func runActivate(args []string) error {
	fs := flag.NewFlagSet("activate", flag.ContinueOnError)
	stageDir := fs.String("stage-dir", "", "verified staging directory created by the stage command")
	installPath := fs.String("install", "", "absolute path to the portable trmm-mcp.exe to replace")
	yes := fs.Bool("yes", false, "approve replacing the installed executable")
	timeout := fs.Duration("timeout", 2*time.Minute, "activation verification timeout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if !*yes {
		return fmt.Errorf("activation replaces an executable and requires explicit --yes approval")
	}
	if strings.TrimSpace(*stageDir) == "" || strings.TrimSpace(*installPath) == "" {
		return fmt.Errorf("activate requires --stage-dir and --install")
	}
	if *timeout <= 0 {
		return fmt.Errorf("timeout must be positive")
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	result, err := update.ActivatePortable(ctx, update.ActivationRequest{
		InstallPath: *installPath,
		StageDir:    *stageDir,
		Approved:    *yes,
		Context:     ctx,
		Verifier:    update.SigstoreVerifier{},
	})
	if err != nil {
		return err
	}
	return printJSON(result)
}
