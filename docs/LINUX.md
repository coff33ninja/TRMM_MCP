# Linux packages

The project publishes native DEB and RPM packages for AMD64 and ARM64. Each package installs the single trmm-mcp executable under /usr/bin, with documentation under /usr/share/doc/trmm-mcp.

Packages do not create a systemd service, open ports, change firewall rules, register AI clients, or write credentials. The server runs as an MCP stdio process launched by the MCP client unless the operator explicitly configures another transport.

## Choose the package

Download the package matching the distribution family and CPU architecture from GitHub Releases:

- Debian, Ubuntu and compatible systems: `.deb`.
- Fedora, RHEL, Rocky, AlmaLinux and compatible systems: `.rpm`.
- AMD64 systems use `amd64`; ARM64 systems use `arm64` in the asset name.

Development prereleases and tagged releases publish DEB/RPM packages. Flatpak is a separate optional sandboxed distribution; see [Flatpak distribution](FLATPAK.md).

## Install and upgrade

Debian/Ubuntu:

```sh
sudo apt install ./trmm-mcp_VERSION_linux_amd64.deb
```

Fedora/RHEL-family:

```sh
sudo dnf install ./trmm-mcp_VERSION_linux_amd64.rpm
```

Replace `amd64` with `arm64` for ARM64 machines. To upgrade, install the newer package using the same package manager and command. The package manager owns the installed files and performs the replacement.

Check the installed version:

```sh
trmm-mcp -version
trmm-mcp update version
```

## Configure

Create a user-owned example configuration:

```sh
config="${XDG_CONFIG_HOME:-$HOME/.config}/trmm-mcp/config.toml"
trmm-mcp -config "$config" -init
```

Edit the TOML file and add the Tactical API URL and API key if using the Tactical integration. The `-init` command creates the parent directory and refuses to overwrite an existing file unless `-force` is supplied. Keep credentials out of MCP client registration JSON/TOML.

For project and release intelligence without Tactical configuration, launch with `-standalone`; no Tactical config file is required. MCP clients should launch `/usr/bin/trmm-mcp` using stdio and pass `-config` plus the config path as separate arguments when using the Tactical integration.

## Remove

Debian/Ubuntu:

```sh
sudo apt remove trmm-mcp
```

Fedora/RHEL-family:

```sh
sudo dnf remove trmm-mcp
```

Package removal deletes the package-managed executables and documentation. The user's configuration under `~/.config/trmm-mcp` is not part of the package payload.

## Update safety

The embedded trmm-mcp update command verifies signed release metadata and stages portable artifacts after explicit approval. It does not replace DEB/RPM-managed files. Always update these installations through `apt`, `dnf`, or the corresponding package manager so the package database remains accurate.

## CI validation coverage

DEB and RPM packages are produced for AMD64 and ARM64. The install, upgrade and removal lifecycle currently runs on an AMD64 Ubuntu runner; ARM64 package generation is validated, but the packages are not yet installed on native ARM64 Linux hardware in CI. Flatpak has a separate validation note in [the Flatpak guide](FLATPAK.md).


## Register the installed executable with an AI client

Use `/usr/bin/trmm-mcp` as the command for DEB/RPM installations. Configure the absolute path rather than relying on `PATH`, because desktop AI clients may not inherit the interactive shell environment.

Example Tactical-integrated stdio registration (adapt the surrounding structure to the client's documented schema):

```json
{
  "command": "/usr/bin/trmm-mcp",
  "args": ["-config", "/home/<user>/.config/trmm-mcp/config.toml"]
}
```

Replace `<user>` with the actual home-directory name. For standalone mode use `"args": ["-standalone"]`. Pass `-config` and its path as separate arguments. Keep the API key in the protected config file, not in the AI-client registration.
