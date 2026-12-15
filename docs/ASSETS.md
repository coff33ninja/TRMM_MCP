# Application icon assets

The canonical artwork lives in `assets/`. `icon.svg` is the vector source;
the PNG ladder, ICO and ICNS are exported platform formats. Keep every export
derived from the same master and update the asset README when the set changes.

## Platform integration

- **Windows:** the Go server executable embeds the multi-resolution ICO as a
  PE group-icon resource. Architecture-suffixed `.syso` files live beside
  `cmd/trmm-mcp/main.go` so ordinary Go builds and GoReleaser cross-builds
  include the resource without runtime dependencies.
- **Linux DEB/RPM:** install PNGs into the standard hicolor icon theme and the
  SVG into its scalable directory. Install the AppStream metainfo record so
  software centers can identify this console application and its icon.
- **Flatpak:** include the same hicolor icon set and AppStream metainfo inside
  the sandbox export. This remains a CLI application; no fake desktop launcher
  or GUI entry point is created.
- **macOS PKG:** the package installs a command-line tool, not a Finder
  application bundle. The ICNS master is retained for a future signed/notarized
  `.app` wrapper; it is not installed into an arbitrary system directory.
- **AI-client installer:** this is also a console utility. It does not create
  shortcuts or desktop entries.

## Regenerating Windows resources

The resource objects are checked in so ordinary builds do not need to download
or execute a resource compiler. When `icon.ico` changes, regenerate both
architectures for the server and the optional client installer:

```powershell
go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64,arm64 --out cmd/trmm-mcp/rsrc --icon assets/icon.ico --product-name trmm-mcp --file-description "Independent, permission-conscious MCP bridge for AI agents" --manifest cli
go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64,arm64 --out client-installer/cmd/trmm-mcp-setup/rsrc --icon assets/icon.ico --product-name "trmm-mcp setup" --file-description "AI client registration helper for trmm-mcp" --manifest cli
```

## Validation

CI checks the source asset formats, validates AppStream XML, builds Windows
AMD64/ARM64 server and setup executables with their icon resources, and checks
Linux/Flatpak package payloads for the expected icon sizes and metadata.
Package lifecycle tests remain responsible for install, upgrade and removal
behavior.
