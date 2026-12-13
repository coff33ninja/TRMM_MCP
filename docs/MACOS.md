# macOS PKG installer

**Status:** stable-only unsigned installer. The macOS CI runner passed install, upgrade, reinstall/repair and uninstall tests. The PKG is stable-only and will be attached on the next stable release. The package is functional, but it is not signed with an
Apple Developer ID Installer certificate and is not notarized. The signed
release manifest protects the downloaded artifact's identity; it does not
satisfy Gatekeeper.

## Install

Download the package matching the Mac's architecture and install it:

```sh
sudo installer -pkg ./trmm-mcp_VERSION_darwin_arm64.pkg -target /
```

Use the `darwin_amd64` package for Intel Macs. The installer places the single
`trmm-mcp` executable in `/usr/local/bin` and documentation in
`/usr/local/share/doc/trmm-mcp`. It does not create a daemon, service, firewall
rule or AI-client registration. Its postinstall hook also removes the obsolete
standalone updater executable shipped by older releases.

Because the package is unsigned and not notarized, macOS may block an installer
downloaded from the internet. The user must explicitly approve the installer
through macOS Security & Privacy controls. Do not disable Gatekeeper globally.

## Configuration

The Go application uses the macOS user configuration directory. Create the
example configuration at the explicit path:

```sh
trmm-mcp -config "$HOME/Library/Application Support/trmm-mcp/config.toml" -init
```

Edit the file and add the Tactical API URL/key as required. Keep credentials
out of the MCP client's registration file.

## Upgrade

Install the newer stable PKG with the same command. The package identifier is
`io.github.coff33ninja.trmm-mcp`; the installer records the package receipt and
replaces the single `trmm-mcp` executable.

## Uninstall

The PKG has no custom uninstall UI. Remove its installed payload and receipt:

```sh
sudo rm -f /usr/local/bin/trmm-mcp /usr/local/bin/trmm-mcp-update
sudo rm -rf /usr/local/share/doc/trmm-mcp
sudo pkgutil --forget io.github.coff33ninja.trmm-mcp
```

The user's configuration under `~/Library/Application Support/trmm-mcp` is
left intact. Remove it separately only if you also want to delete settings and
credentials.

## Distribution limitations

- Stable-only PKG packages are built for Intel AMD64 and Apple Silicon ARM64.
- Apple Developer ID signing and notarization remain pending because the
  project has no configured signing identity or notarization credentials.
- Homebrew distribution is deferred while the source/release repository is
  private. A formula that points at private release assets would not be a
  reliable public `brew install` experience.

## CI validation coverage

The release workflow builds both AMD64 and ARM64 PKG installers. The current PKG install, upgrade, reinstall and uninstall lifecycle test runs on the native architecture of the hosted macOS runner; CI does not yet run a separate full lifecycle on both architectures.


## Register the installed executable with an AI client

The PKG installs the executable at `/usr/local/bin/trmm-mcp`. Use that absolute path in the client's local stdio MCP configuration rather than relying on `PATH`.

Example Tactical-integrated registration (adapt the surrounding structure to the client's documented schema):

```json
{
  "command": "/usr/local/bin/trmm-mcp",
  "args": ["-config", "/Users/<user>/Library/Application Support/trmm-mcp/config.toml"]
}
```

Replace `<user>` with the actual macOS home-directory name. For standalone mode use `"args": ["-standalone"]`. Keep the API key in the protected config file, not in the AI-client registration.
