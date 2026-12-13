# Windows MSI installer

**Status:** development prerelease, RC and stable releases; per-user install, AMD64 and ARM64. The MSI installs the single MCP executable and documentation. It does not install a Windows service, add a firewall rule, change PATH, register an AI client, or write credentials.

The MSI is currently not Authenticode-signed. The release manifest and SHA-256 checksums provide artifact integrity information, but they do not create a Windows publisher identity or SmartScreen reputation. Review the release and verify the artifact before approving installation. Do not disable SmartScreen globally.

## Choose the correct package

Download the MSI matching the Windows machine architecture from the project's GitHub Releases:

- `trmm-mcp_VERSION_windows_amd64.msi` for x64 Windows.
- `trmm-mcp_VERSION_windows_arm64.msi` for ARM64 Windows.

MSI packages are published in automatic development prereleases and tagged RC/stable releases. Windows Installer uses a three-part numeric ProductVersion, so the MSI uses the numeric x.y.z base while retaining the full SemVer prerelease identity in its package identity. CI lifecycle tests cover successive development releases and the transition to stable.

## Install

For the normal interactive installation, double-click the downloaded `.msi` and follow Windows Installer. This is a per-user installation and should not require machine-wide installation privileges.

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
- README, changelog and example configuration documentation.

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
- No service, scheduled task, firewall exception, PATH mutation or AI-client registration is created.
- The embedded trmm-mcp update command can stage verified releases. Its explicit activation path is for portable Windows EXE installs only and rejects MSI-managed installations.

## CI validation coverage

CI smoke-builds both AMD64 and ARM64 MSI packages. The full install, major-upgrade, repair and uninstall lifecycle currently runs on an AMD64 Windows runner. The ARM64 MSI is package-built and checked for a valid output, but is not yet installed on native ARM64 Windows hardware in CI.


## Register the installed executable with an AI client

Use the installed executable's absolute path in the client's local stdio MCP configuration. Do not use only `trmm-mcp.exe`: the MSI intentionally does not modify `PATH`, and desktop clients may not inherit the terminal environment.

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
