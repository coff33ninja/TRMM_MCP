# trmm-mcp Assets

Canonical application artwork and platform exports for the `trmm-mcp` Go
project and native packages.

| File | Format | Use |
| --- | --- | --- |
| `icon.svg` | SVG (512×512) | Master vector source, Linux scalable icon, docs |
| `icon.png` | PNG (512×512) | General app icon, GitHub / docs |
| `icon-{16,32,48,64,128,256,512}.png` | PNG | Linux hicolor icon theme and Flatpak metadata |
| `icon.ico` | ICO (16–256px) | Source for Windows executable PE icon resources |
| `icon.icns` | ICNS (16–512px) | Reserved for a future macOS application bundle |
| `io.github.coff33ninja.trmm-mcp.metainfo.xml` | AppStream XML | Linux and Flatpak software-center metadata |

Windows COFF resources are generated from `icon.ico` with the pinned
`github.com/tc-hib/go-winres@v0.3.3` tool. The architecture-suffixed
`.syso` files are checked in beside the server's main package so every normal
Go build, cross-build and GoReleaser build carries the icon without requiring
a resource compiler at release time.

See [docs/ASSETS.md](../docs/ASSETS.md) for platform integration and validation.
