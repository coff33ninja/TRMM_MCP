# Windows MSI installer

**Status:** development prerelease, RC and stable releases; per-user install, AMD64 and ARM64. The MSI installs the MCP server, the architecture-matched `trmm-mcp-setup.exe` AI-client registration helper, and documentation. It does not install a Windows service, add a firewall rule, automatically register an AI client, or write credentials. It adds the per-user install directory to the installing user's PATH so `trmm-mcp` and `trmm-mcp-setup` can be launched from any working directory. Uninstall removes only that exact PATH entry.

The MSI is currently not Authenticode-signed. The release manifest and SHA-256 checksums provide artifact integrity information, but they do not create a Windows publisher identity or SmartScreen reputation. Review the release and verify the artifact before approving installation. Do not disable SmartScreen globally.

## Choose the correct package

Download the MSI matching the Windows machine architecture from the project's GitHub Releases:

- `trmm-mcp_VERSION_windows_amd64.msi` for x64 Windows.
- `trmm-mcp_VERSION_windows_arm64.msi` for ARM64 Windows.

MSI packages are published in automatic development prereleases and tagged RC/stable releases. Windows Installer uses a three-part numeric ProductVersion, so the MSI uses the numeric x.y.z base while retaining the full SemVer prerelease identity in its package identity. CI lifecycle tests cover successive development releases and the transition to stable.

## Install

For the normal interactive installation, double-click the downloaded `.msi` and follow Windows Installer. The installer displays the MIT License and requires acceptance before continuing. This is a per-user installation and should not require machine-wide installation privileges. The installer adds a **trmm-mcp Setup and Documentation** shortcut to the Windows Start Menu; it opens the bundled document and setup menu.

The menu includes the MIT License, project/installer notice, current changelog, project overview, Windows guide, client-installer guide and security audit. Before the helper applies a client registration, it separately displays the MIT License and project notice and requires both acknowledgements. Detection, planning, status and diagnostics remain read-only and do not require acceptance.

Quiet installs using `/qn` do not display interactive dialogs. Administrators using silent deployment must review the same MIT License and project notice before deploying.

After installation, open a new terminal (existing terminals keep their original environment) and run `trmm-mcp -version` or `trmm-mcp-setup version` from any directory. The installed command names retain their hyphens: `trmm-mcp` is the server and `trmm-mcp-setup` is the optional client-registration helper.

The installer updates only the current user's PATH. It preserves existing entries, avoids duplicates, and removes its own entry on uninstall. The MSI uses the canonical `%LOCALAPPDATA%\Programs\trmm-mcp` location; custom `INSTALLFOLDER` overrides are rejected so the PATH entry cannot point at the wrong directory. Windows applications already running may need to be restarted before they inherit the updated PATH.

The default location is:

```text
%LOCALAPPDATA%\Programs\trmm-mcp
```

For a quiet per-user install from PowerShell:

```powershell
msiexec.exe /i .\trmm-mcp_VERSION_windows_amd64.msi /qn /norestart
```

Use the ARM64 filename on ARM64 Windows. The package installs:

- `trmm-mcp.exe`, the MCP server.
- `trmm-mcp-setup.exe`, the companion AI-client registration utility. Its version command reports the MSI release version.
- `LICENSE`, shown in the interactive Windows Installer license/acceptance screen.
- `README.md`, `CHANGELOG.md` and `config.example.toml`.
- `docs/INSTALLER_MENU.md`, `docs/INSTALLER_NOTICE.md`, project overview, Windows guide, client-installer guide and security audit.
- A **trmm-mcp Setup and Documentation** Start Menu shortcut that opens the helper's interactive document menu.

Check the installed server version:

```powershell
& "$env:LOCALAPPDATA\Programs\trmm-mcp\trmm-mcp.exe" -version
```

## Configure

Create the example configuration in the current user's configuration directory:

```powershell
$config = Join-Path $env:APPDATA 'trmm-mcp\config.toml'
& "$env:LOCALAPPDATA\Programs\trmm-mcp\trmm-mcp.exe" -config $config -init
```

Edit the resulting TOML file and add the Tactical API URL and API key if using the Tactical integration. The `-init` command creates the parent directory and does not overwrite an existing file unless `-force` is supplied. Keep credentials out of MCP client registration JSON/TOML.

For project and release intelligence without Tactical configuration, launch the server with `-standalone` instead. MCP clients should use the absolute path to `trmm-mcp.exe`; pass `-config` and the config path as separate arguments when using the Tactical integration.

## Upgrade

Close MCP clients that are currently running this server, then run the newer MSI. Windows Installer performs the major upgrade and preserves the original per-user installation location. Do not copy a portable EXE over an MSI-managed installation and do not use the portable `activate` command for it.

Quiet upgrade:

```powershell
msiexec.exe /i .\trmm-mcp_NEW_VERSION_windows_amd64.msi /qn /norestart
```

## Uninstall

Use Windows Installer with the same MSI package file. Run:

```powershell
msiexec.exe /x .\trmm-mcp_VERSION_windows_amd64.msi /qn /norestart
```

Uninstall removes the package-managed executables and documentation. User configuration and credentials are not part of the MSI payload and should be treated as separate user data.

## Support boundaries

- Per-user MSI packages are architecture-specific and published in development prereleases, RCs and stable releases.
- MSI and EXE downloads are not currently Authenticode-signed.
- MSI upgrades and uninstall must be performed through Windows Installer.
- No service, scheduled task, firewall exception or AI-client registration is created. The MSI does add its per-user install directory to the current user's PATH and removes that entry on uninstall.
- The embedded trmm-mcp update command can stage verified releases. Its explicit activation path is for portable Windows EXE installs only and rejects MSI-managed installations.

## CI validation coverage

CI smoke-builds both AMD64 and ARM64 MSI packages. The full install, major-upgrade, repair and uninstall lifecycle currently runs on an AMD64 Windows runner. The ARM64 MSI is package-built and checked for a valid output, but is not yet installed on native ARM64 Windows hardware in CI.


## Register the installed executable with an AI client

The MSI places `trmm-mcp-setup.exe` beside the server executable. MSI installation itself does not change AI-client configuration. Run the helper explicitly when you are ready to inspect and configure clients:

```powershell
$setup = Join-Path $env:LOCALAPPDATA 'Programs\trmm-mcp\trmm-mcp-setup.exe'
& $setup menu
& $setup detect
& $setup plan --binary (Join-Path $env:LOCALAPPDATA 'Programs\trmm-mcp\trmm-mcp.exe')
& $setup status --json
& $setup doctor --binary (Join-Path $env:LOCALAPPDATA 'Programs\trmm-mcp\trmm-mcp.exe') --json
```

Review the plan before using the helper's explicit `apply` command. Apply/undo support is adapter- and client-version-specific. VS Code stable user-profile settings and OpenCode JSONC now use comment-preserving, backed-up JSONC transactions; custom VS Code profiles can be selected explicitly with --config-path; Insiders profiles are not auto-detected. The helper is independently buildable from `client-installer/` for development and testing.

Use the installed executable's absolute path in the client's local stdio MCP configuration. Although the MSI adds the directory to the interactive user's PATH, absolute paths remain more reliable for desktop clients that start with a restricted or stale environment.

For the default per-user install, the executable is:

```text
C:/Users/<user>/AppData/Local/Programs/trmm-mcp/trmm-mcp.exe
```

For example, if the Windows profile directory is `coff3`:

```json
{
  "command": "C:/Users/coff3/AppData/Local/Programs/trmm-mcp/trmm-mcp.exe",
  "args": ["-config", "C:/Users/coff3/AppData/Roaming/trmm-mcp/config.toml"]
}
```

Replace the profile name and config path with the actual paths on that computer. For standalone mode use `"args": ["-standalone"]`. Keep `-config` and its path as separate arguments. Do not put the Tactical API key in the client registration.
