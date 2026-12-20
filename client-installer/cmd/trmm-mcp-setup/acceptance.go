package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var installerDocuments = []struct {
	title string
	path  string
}{
	{title: "MIT License", path: "LICENSE"},
	{title: "Project and installer notice", path: filepath.Join("docs", "INSTALLER_NOTICE.md")},
	{title: "Current release notes", path: "CHANGELOG.md"},
	{title: "Project overview", path: filepath.Join("docs", "PROJECT_VISION.md")},
	{title: "Windows guide", path: filepath.Join("docs", "WINDOWS.md")},
	{title: "AI-client installer guide", path: filepath.Join("docs", "CLIENT_INSTALLER_SPEC.md")},
	{title: "Security audit", path: filepath.Join("docs", "SECURITY_AUDIT.md")},
}

func installerSearchDirs() []string {
	var dirs []string
	if executable, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(executable))
	}
	if cwd, err := os.Getwd(); err == nil {
		dirs = append(dirs, cwd)
	}
	seen := make(map[string]bool)
	var result []string
	for _, start := range dirs {
		current := filepath.Clean(start)
		for depth := 0; depth < 5; depth++ {
			if current == "." || current == string(filepath.Separator) {
				break
			}
			if !seen[current] {
				seen[current] = true
				result = append(result, current)
			}
			parent := filepath.Dir(current)
			if parent == current {
				break
			}
			current = parent
		}
	}
	return result
}

func readInstallerDocument(relative string) ([]byte, error) {
	allowed := false
	for _, document := range installerDocuments {
		if filepath.Clean(document.path) == filepath.Clean(relative) {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, fmt.Errorf("document %q is not in the installer document catalog", relative)
	}
	for _, dir := range installerSearchDirs() {
		path := filepath.Join(dir, relative)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		data, err := os.ReadFile(path)
		if err == nil {
			return data, nil
		}
	}
	return nil, fmt.Errorf("cannot locate bundled document %q; reinstall the package or run the helper from the project directory", relative)
}

func requireInstallerAcknowledgements(licenseAccepted, noticeAcknowledged, interactive bool, input io.Reader, output io.Writer) error {
	if licenseAccepted && noticeAcknowledged {
		return nil
	}
	if !interactive {
		return fmt.Errorf("registration requires both --accept-license and --acknowledge-notice in non-interactive use")
	}
	reader := bufio.NewReader(input)
	if !licenseAccepted {
		license, err := readInstallerDocument("LICENSE")
		if err != nil {
			return err
		}
		fmt.Fprintln(output, "MIT LICENSE")
		fmt.Fprintln(output, string(license))
		fmt.Fprint(output, "Type ACCEPT to confirm that you have reviewed and accept the MIT License: ")
		answer, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return err
		}
		if strings.TrimSpace(answer) != "ACCEPT" {
			return fmt.Errorf("license was not accepted; no client configuration was changed")
		}
	}
	if !noticeAcknowledged {
		notice, err := readInstallerDocument(filepath.Join("docs", "INSTALLER_NOTICE.md"))
		if err != nil {
			return err
		}
		fmt.Fprintln(output, "PROJECT AND INSTALLER NOTICE")
		fmt.Fprintln(output, string(notice))
		fmt.Fprint(output, "Type ACKNOWLEDGE to confirm that you have reviewed this project notice: ")
		answer, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return err
		}
		if strings.TrimSpace(answer) != "ACKNOWLEDGE" {
			return fmt.Errorf("project notice was not acknowledged; no client configuration was changed")
		}
	}
	return nil
}
