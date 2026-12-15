package main

import (
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
)

func require(err error, message string) {
	if err != nil {
		fmt.Fprintln(os.Stderr, message+":", err)
		os.Exit(1)
	}
}

func main() {
	root, err := filepath.Abs(".")
	require(err, "resolve repository root")
	assets := filepath.Join(root, "assets")
	expected := []int{16, 32, 48, 64, 128, 256, 512}
	for _, size := range expected {
		path := filepath.Join(assets, fmt.Sprintf("icon-%d.png", size))
		file, err := os.Open(path)
		require(err, "open "+path)
		cfg, err := png.DecodeConfig(file)
		file.Close()
		require(err, "decode "+path)
		if cfg.Width != size || cfg.Height != size {
			fmt.Fprintf(os.Stderr, "%s: got %dx%d, want %dx%d\n", path, cfg.Width, cfg.Height, size, size)
			os.Exit(1)
		}
	}
	cfgFile, err := os.Open(filepath.Join(assets, "icon.png"))
	require(err, "open icon.png")
	cfg, err := png.DecodeConfig(cfgFile)
	cfgFile.Close()
	require(err, "decode icon.png")
	if cfg.Width != 512 || cfg.Height != 512 {
		fmt.Fprintln(os.Stderr, "icon.png must be 512x512")
		os.Exit(1)
	}

	ico, err := os.ReadFile(filepath.Join(assets, "icon.ico"))
	require(err, "read icon.ico")
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[0:2]) != 0 || binary.LittleEndian.Uint16(ico[2:4]) != 1 {
		fmt.Fprintln(os.Stderr, "invalid ICO header")
		os.Exit(1)
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if count < 6 || len(ico) < 6+count*16 {
		fmt.Fprintln(os.Stderr, "ICO directory is incomplete")
		os.Exit(1)
	}
	found := map[int]bool{}
	for i := 0; i < count; i++ {
		entry := ico[6+i*16:]
		width := int(entry[0])
		if width == 0 {
			width = 256
		}
		found[width] = true
	}
	for _, size := range expected[:6] {
		if !found[size] {
			fmt.Fprintf(os.Stderr, "ICO missing %dpx image\n", size)
			os.Exit(1)
		}
	}

	icns, err := os.ReadFile(filepath.Join(assets, "icon.icns"))
	require(err, "read icon.icns")
	if len(icns) < 8 || string(icns[:4]) != "icns" || int(binary.BigEndian.Uint32(icns[4:8])) != len(icns) {
		fmt.Fprintln(os.Stderr, "invalid ICNS container")
		os.Exit(1)
	}

	var meta struct {
		XMLName xml.Name
		Type    string `xml:"type,attr"`
		ID      string `xml:"id"`
	}
	metaBytes, err := os.ReadFile(filepath.Join(assets, "io.github.coff33ninja.trmm-mcp.metainfo.xml"))
	require(err, "read AppStream metadata")
	require(xml.Unmarshal(metaBytes, &meta), "parse AppStream metadata")
	if meta.Type != "console-application" || meta.ID != "io.github.coff33ninja.trmm-mcp" {
		fmt.Fprintln(os.Stderr, "AppStream metadata identity/type mismatch")
		os.Exit(1)
	}
	svgBytes, err := os.ReadFile(filepath.Join(assets, "icon.svg"))
	require(err, "read SVG")
	var svg struct{ XMLName xml.Name }
	require(xml.Unmarshal(svgBytes, &svg), "parse SVG")

	for _, target := range []struct{ dir, name string }{
		{"cmd/trmm-mcp", "server"},
		{"client-installer/cmd/trmm-mcp-setup", "setup"},
	} {
		for _, arch := range []string{"amd64", "arm64"} {
			path := filepath.Join(root, target.dir, "rsrc_windows_"+arch+".syso")
			info, err := os.Stat(path)
			require(err, "stat "+path)
			if info.Size() < 1024 {
				fmt.Fprintf(os.Stderr, "%s Windows resource object is unexpectedly small: %s\n", target.name, path)
				os.Exit(1)
			}
		}
	}
	fmt.Println("Icon assets validated: SVG, PNG ladder, ICO, ICNS, AppStream and Windows AMD64/ARM64 resources.")
}
