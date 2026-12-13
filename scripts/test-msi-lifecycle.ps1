[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    $work = Join-Path $env:RUNNER_TEMP 'trmm-mcp-msi-lifecycle'
    $installDir = Join-Path $env:LOCALAPPDATA 'Programs\trmm-mcp'
    New-Item -ItemType Directory -Force -Path $work | Out-Null
    $versions = @('0.1.0', '0.1.1')
    $packages = @()
    foreach ($version in $versions) {
        $server = Join-Path $work "trmm-mcp-$version.exe"
        $updater = Join-Path $work "trmm-mcp-update-$version.exe"
        $msi = Join-Path $work "trmm-mcp-$version.msi"
        $ldflags = "-s -w -X github.com/coff33ninja/trmm-mcp/internal/version.Version=$version -X github.com/coff33ninja/trmm-mcp/internal/version.Commit=installer-test -X github.com/coff33ninja/trmm-mcp/internal/version.Date=2026-12-13T00:00:00Z -X github.com/coff33ninja/trmm-mcp/internal/version.Dirty=false"
        & go build -trimpath -ldflags $ldflags -o $server ./cmd/trmm-mcp
        if ($LASTEXITCODE -ne 0) { throw "Server build failed for $version" }
        & go build -trimpath -ldflags $ldflags -o $updater ./cmd/trmm-mcp-update
        if ($LASTEXITCODE -ne 0) { throw "Updater build failed for $version" }
        $env:PACKAGE_ARCH = 'amd64'
        $env:PACKAGE_VERSION = $version
        $env:BINARY_PATH = $server
        $env:UPDATER_PATH = $updater
        & go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package --config nfpm.msi.yaml --packager msi --target $msi
        if ($LASTEXITCODE -ne 0 -or -not (Test-Path $msi)) { throw "MSI packaging failed for $version" }
        $packages += $msi
    }

    # Exercise the documented default per-user path. Do not override INSTALLFOLDER:
    # this catches packaging regressions hidden by a custom test destination.
    $installArgs = @('/i', $packages[0], '/qn', '/norestart')
    $p = Start-Process msiexec.exe -ArgumentList $installArgs -Wait -PassThru
    if ($p.ExitCode -notin @(0, 3010)) { throw "Initial per-user MSI install failed: $($p.ExitCode)" }
    $serverPath = Join-Path $installDir 'trmm-mcp.exe'
    $updaterPath = Join-Path $installDir 'trmm-mcp-update.exe'
    if (-not (Test-Path $serverPath) -or -not (Test-Path $updaterPath)) { throw "MSI did not install both executables to the default per-user path: $installDir" }
    if (-not (Test-Path (Join-Path $installDir 'README.md'))) { throw 'MSI did not install its documentation payload.' }
    $v = (& $serverPath -version | Out-String).Trim()
    if ($v -notmatch 'trmm-mcp 0\.1\.0') { throw "Unexpected initial installed version: $v" }

    $uninstallRoot = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall'
    $registration = Get-ItemProperty "$uninstallRoot\*" -ErrorAction SilentlyContinue | Where-Object { $_.DisplayName -eq 'trmm-mcp' } | Select-Object -First 1
    if (-not $registration) { throw 'Per-user MSI uninstall registration was not written to HKCU.' }
    $machineRegistration = Get-ItemProperty 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*' -ErrorAction SilentlyContinue | Where-Object { $_.DisplayName -eq 'trmm-mcp' } | Select-Object -First 1
    if ($machineRegistration) { throw 'Per-user MSI unexpectedly registered as a machine-wide installation.' }

    # Upgrade without INSTALLFOLDER to prove Windows Installer remembers the
    # original per-user destination instead of silently moving the product.
    $upgradeArgs = @('/i', $packages[1], '/qn', '/norestart')
    $p = Start-Process msiexec.exe -ArgumentList $upgradeArgs -Wait -PassThru
    if ($p.ExitCode -notin @(0, 3010)) { throw "MSI major upgrade failed: $($p.ExitCode)" }
    $v = (& $serverPath -version | Out-String).Trim()
    if ($v -notmatch 'trmm-mcp 0\.1\.1') { throw "Upgrade did not replace the server binary at the original install path: $v" }
    if (-not (Test-Path $updaterPath)) { throw 'Updater helper disappeared during upgrade.' }

    Remove-Item $updaterPath -Force
    if (Test-Path $updaterPath) { throw 'Could not remove updater to exercise repair.' }
    $repairArgs = @('/fomus', $packages[1], '/qn', '/norestart')
    $p = Start-Process msiexec.exe -ArgumentList $repairArgs -Wait -PassThru
    if ($p.ExitCode -notin @(0, 3010)) { throw "MSI repair failed: $($p.ExitCode)" }
    $v = (& $serverPath -version | Out-String).Trim()
    if ($v -notmatch 'trmm-mcp 0\.1\.1') { throw "Repair left an unexpected version: $v" }
    if (-not (Test-Path $updaterPath)) { throw 'MSI repair did not restore the missing updater executable.' }

    $uninstallArgs = @('/x', $packages[1], '/qn', '/norestart')
    $p = Start-Process msiexec.exe -ArgumentList $uninstallArgs -Wait -PassThru
    if ($p.ExitCode -notin @(0, 3010)) { throw "MSI uninstall failed: $($p.ExitCode)" }
    if (Test-Path $serverPath) { throw 'Server executable remains after uninstall.' }
    if (Test-Path $updaterPath) { throw 'Updater executable remains after uninstall.' }
    $remainingRegistration = Get-ItemProperty "$uninstallRoot\*" -ErrorAction SilentlyContinue | Where-Object { $_.DisplayName -eq 'trmm-mcp' } | Select-Object -First 1
    if ($remainingRegistration) { throw 'Per-user MSI uninstall registration remains after uninstall.' }
    Write-Host "MSI lifecycle passed: default per-user install at $installDir, remembered-path major upgrade, repair, and uninstall."
}
finally {
    Remove-Item Env:PACKAGE_ARCH,Env:PACKAGE_VERSION,Env:BINARY_PATH,Env:UPDATER_PATH -ErrorAction SilentlyContinue
    Pop-Location
}
