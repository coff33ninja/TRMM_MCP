# trmm-mcp setup and information menu

Use the **trmm-mcp Setup and Documentation** shortcut in the Windows Start Menu, or run `trmm-mcp-setup.exe menu` from the installed application folder, to browse the documents shipped with this release.

The menu provides direct access to:

- **MIT License**: the software license and warranty disclaimer.
- **Project and installer notice**: project independence, installer behaviour, permission model and operator responsibilities.
- **Current release notes**: the shipped `CHANGELOG.md`.
- **Project overview**: architecture, scope and design principles.
- **Windows guide**: installation, configuration and update instructions.
- **AI-client installer guide**: supported clients, compatibility, registration, recovery and troubleshooting.
- **Security audit**: documented security decisions and known limitations.

The MSI displays the MIT License during interactive installation and requires acceptance before continuing. It creates a Start Menu shortcut that opens this documentation menu. Silent enterprise deployments follow the Windows Installer silent-install policy and should be used only by administrators who have reviewed the same license and notice.

The helper also requires separate license acceptance and project-notice acknowledgement before applying an AI-client registration. Detection, status, doctor and plan are read-only and remain available without accepting the registration terms.

The Windows MSI adds its canonical per-user install directory to the current user's PATH and removes that entry on uninstall. Open a new terminal after installation before using `trmm-mcp` or `trmm-mcp-setup` by command name. Linux DEB/RPM and macOS PKG packages install the server in standard executable directories; Flatpak must be launched through `flatpak run`.

The installer does not silently register AI clients. Review the plan, choose standalone or integrated mode, and explicitly select read-only or write-enabled permissions for integrated mode. Read-only is the default.
