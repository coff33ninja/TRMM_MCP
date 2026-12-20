# Flatpak distribution

**Status:** published in automatic development prereleases, most recently `v0.1.0-rc.2.dev.38.1` from successful CI run `50679683190` on 2026-12-20.
Both AMD64 and ARM64 bundles are attached to the signed release. CI passed
bundle creation, install, upgrade, app-private configuration persistence,
permission checks and uninstall. The bundle is not published on Flathub.


## Package model

Application ID: `io.github.coff33ninja.trmm-mcp`

The release produces separate Linux AMD64 (`x86_64`) and ARM64 (`aarch64`)
bundles. Each bundle contains the single `trmm-mcp` executable, including its update subcommands, and uses the
Freedesktop Platform 25.08 runtime. The runtime is supplied by Flathub; the app
bundle is attached to the project's GitHub Release.

This is a command-line MCP server, not a desktop application. Host MCP clients
launch it through `flatpak run` and communicate over standard input/output. The
sandboxed executable is not added to the host PATH; this is intentional because
`/app/bin/trmm-mcp` exists only inside the Flatpak sandbox. Native DEB/RPM
installations place `trmm-mcp` in `/usr/bin`, while the macOS PKG places it in
`/usr/local/bin`.
The sandbox grants network access only. It does not grant the home directory,
host filesystem, D-Bus, devices, service management, or arbitrary host command
execution. Configuration, cache and staged updates remain inside Flatpak's
private per-app XDG directories.

## Install

Download the `.flatpak` asset from the GitHub release page and install the architecture matching
your Linux machine:

```sh
flatpak install --user --bundle ./trmm-mcp_VERSION_linux_amd64.flatpak
```

For ARM64, use `trmm-mcp_VERSION_linux_arm64.flatpak` instead. The bundle points
Flatpak at Flathub for its Freedesktop runtime dependency.

## Create the Tactical configuration

The Flatpak has its own private configuration directory. Create the example
file inside the sandbox:

```sh
flatpak run --user --command=sh io.github.coff33ninja.trmm-mcp -c \
  'trmm-mcp -config "$XDG_CONFIG_HOME/trmm-mcp/config.toml" -init'
```

On the host, the file is stored at:

```text
~/.var/app/io.github.coff33ninja.trmm-mcp/config/trmm-mcp/config.toml
```

Edit it with a host text editor. Keep the API key in this file or provide it
through a protected environment variable. Do not put credentials in an MCP
client's JSON/TOML registration.

## MCP client command

Run the installed Flatpak from any host working directory with `flatpak run --command=trmm-mcp io.github.coff33ninja.trmm-mcp -version`. Do not expect the bare `trmm-mcp` command to resolve on the host PATH for a Flatpak-only installation.

Use the following command and arguments in a local MCP client registration:

```json
{
  "command": "flatpak",
  "args": [
    "run",
    "--command=trmm-mcp",
    "io.github.coff33ninja.trmm-mcp"
  ]
}
```

Use `-standalone` as an additional argument when only project/release
intelligence is required and no Tactical configuration should be loaded.

## Update and removal

Flatpak-managed installations must not be updated by replacing `/app/bin`
files. Download the newer signed release bundle and ask Flatpak to reinstall
it:

```sh
flatpak install --user --bundle --reinstall ./trmm-mcp_NEW_VERSION_linux_amd64.flatpak
```

The bundle itself is checksummed and listed in the signed release manifest.
The embedded updater may stage a verified portable artifact, but it does not
activate a Flatpak installation. Use Flatpak for the actual package update.

Remove the application with:

```sh
flatpak uninstall --user io.github.coff33ninja.trmm-mcp
```

Use `--delete-data` only if you also intend to remove the app-private
configuration, cache and staged update data.

## Security boundaries

- The app needs `--share=network` for Tactical API and release metadata access.
- No `--filesystem=home`, `--filesystem=host`, `--filesystem=host-os`, or
  unrestricted path permissions are granted.
- No host service, firewall rule, client registration or background daemon is
  installed.
- The private config path is intentionally separate from non-Flatpak installs.
- Updates are performed by Flatpak, not by the portable binary activation code.

See the [Flatpak sandbox permission guide](https://docs.flatpak.org/en/latest/sandbox-permissions.html)
and [manifest documentation](https://docs.flatpak.org/en/latest/manifests.html).

## CI validation coverage

CI builds both `x86_64` and `aarch64` bundles. The complete install, upgrade/reinstall, app-private configuration persistence, permission and uninstall lifecycle currently runs on an `x86_64` runner. The ARM64 bundle is built and checked as an artifact, but is not executed on native ARM64 hardware in CI yet.


### Absolute launcher path

The MCP client must launch Flatpak through the host's `flatpak` executable. If the client does not search `PATH`, set `command` to the absolute path of the host launcher. On many Linux distributions this is `/usr/bin/flatpak`, but verify the actual location with `command -v flatpak` and use the returned absolute path. The arguments remain `run`, `--command=trmm-mcp`, and the application ID shown above.

Do not configure a host path such as `/app/bin/trmm-mcp`: that path exists inside the Flatpak sandbox, not as a directly launchable host executable. Do not pass the host `~/.config/trmm-mcp/config.toml`; Flatpak uses its app-private configuration path.
