# Installer and product notice

Please review this notice before registering the server with an AI client.

## Project identity

trmm-mcp is an independent community project. It is not affiliated with, endorsed by, or an official product of Tactical RMM, its maintainers, or any AI-client vendor. Product names are used only to identify supported integrations.

## What the installer changes

The Windows MSI installs the trmm-mcp server, its optional client-registration helper, and local documentation. It adds the canonical per-user install directory to the installing user's PATH so both commands can be launched from a new terminal, and removes that exact entry on uninstall. It does not install a Windows service or silently register an AI client. Client registration is a separate action initiated by the operator.

The registration helper reads client configuration to inspect existing entries. When you explicitly apply a registration, it creates a recovery backup and changes only the selected registration. Use its status, doctor, plan and undo commands to inspect and manage that configuration.

## Permissions and operational responsibility

- Standalone mode does not connect to Tactical RMM.
- Integrated mode defaults to read-only. Write-enabled mode exposes state-changing tools and must be selected deliberately.
- Enabling write access is not blanket authorization for every action. Review proposed operations and approve consequential changes.
- Protect the server configuration file because it contains the Tactical API credential.
- Review the supported-client list and compatibility notes in the installed documentation before registration.
- You remain responsible for selecting the target client profile, reviewing configuration changes, protecting credentials and complying with the policies that apply to systems you administer.

## Warranty and liability

The software is provided under the MIT License in the accompanying LICENSE file, including its warranty disclaimer and limitation of liability. This notice explains the product and installer behaviour; it does not replace or amend the MIT License.

## Acknowledgement

Before the helper applies a client registration, you must separately confirm that you have reviewed the MIT License and this project notice. Declining either acknowledgement cancels the registration operation without changing the client configuration.
