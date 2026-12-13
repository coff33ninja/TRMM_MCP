// Command release-manifest creates the machine-readable manifest for a
// published GitHub release using its exact API metadata and checksums.txt.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/coff33ninja/trmm-mcp/internal/releases"
)

func main() {
	var tag, repository, checksumsPath, outputPath string
	flag.StringVar(&tag, "tag", "", "published Git tag, for example v0.1.0-rc.2")
	flag.StringVar(&repository, "repository", releases.DefaultRepository, "GitHub owner/repository")
	flag.StringVar(&checksumsPath, "checksums", "", "path to the release checksums.txt file")
	flag.StringVar(&outputPath, "output", "release-manifest.json", "output JSON path")
	flag.Parse()

	if err := run(tag, repository, checksumsPath, outputPath); err != nil {
		fmt.Fprintln(os.Stderr, "release-manifest:", err)
		os.Exit(1)
	}
}

func run(tag, repository, checksumsPath, outputPath string) error {
	if strings.TrimSpace(tag) == "" || strings.TrimSpace(checksumsPath) == "" || strings.TrimSpace(outputPath) == "" {
		return fmt.Errorf("-tag, -checksums and -output are required")
	}
	checksumData, err := os.ReadFile(checksumsPath)
	if err != nil {
		return fmt.Errorf("read checksums file: %w", err)
	}

	token := strings.TrimSpace(os.Getenv("GH_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	}
	client := releases.NewClient(repository, token)
	release, err := client.Get(context.Background(), tag)
	if err != nil {
		return err
	}

	commitBytes, err := exec.Command("git", "rev-parse", tag+"^{commit}").Output()
	if err != nil {
		return fmt.Errorf("resolve tagged commit: %w", err)
	}
	commit := strings.TrimSpace(string(commitBytes))
	manifest, err := releases.BuildManifest(repository, release, commit, string(checksumData))
	if err != nil {
		return err
	}

	file, err := os.OpenFile(outputPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("create manifest: %w", err)
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(manifest); err != nil {
		_ = file.Close()
		return fmt.Errorf("write manifest: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close manifest: %w", err)
	}
	fmt.Printf("Generated %s for %s (%d artifacts)\n", outputPath, tag, len(manifest.Assets))
	return nil
}
