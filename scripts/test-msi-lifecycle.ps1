[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    $work = Join-Path $env:RUNNER_TEMP 'trmm-mcp-msi-lifecycle'
    $installDir = Join-Path $work 'install'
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

    $installArgs = @('/i', $packages[0], '/qn', '/norestart', "INSTALLFOLDER=$installDir")
    $p = Start-Process msiexec.exe -ArgumentList $installArgs -Wait -PassThru
    if ($p.ExitCode -notin @(0, 3010)) { throw "Initial MSI install failed: $($p.ExitCode)" }
    $serverPath = Join-Path $installDir 'trmm-mcp.exe'
    $updaterPath = Join-Path $installDir 'trmm-mcp-update.exe'
    if (-not (Test-Path $serverPath) -or -not (Test-Path $updaterPath)) { throw 'MSI did not install both executables to INSTALLFOLDER.' }
    $v = (& $serverPath -version | Out-String).Trim()
    if ($v -notmatch 'trmm-mcp 0\.1\.0') { throw "Unexpected initial installed version: $v" }

    $upgradeArgs = @('/i', $packages[1], '/qn', '/norestart', "INSTALLFOLDER=$installDir")
    $p = Start-Process msiexec.exe -ArgumentList $upgradeArgs -Wait -PassThru
    if ($p.ExitCode -notin @(0, 3010)) { throw "MSI major upgrade failed: $($p.ExitCode)" }
    $v = (& $serverPath -version | Out-String).Trim()
    if ($v -notmatch 'trmm-mcp 0\.1\.1') { throw "Upgrade did not replace the server binary: $v" }
    if (-not (Test-Path $updaterPath)) { throw 'Updater helper disappeared during upgrade.' }

    Remove-Item $updaterPath -Force
    if (Test-Path $updaterPath) { throw 'Could not remove updater to exercise repair.' }
    $repairArgs = @('/fomus', $packages[1], '/qn', '/norestart', "INSTALLFOLDER=$installDir")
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
    Write-Host 'MSI lifecycle passed: install 0.1.0, major upgrade to 0.1.1, repair, uninstall.'
}
finally {
    Remove-Item Env:PACKAGE_ARCH,Env:PACKAGE_VERSION,Env:BINARY_PATH,Env:UPDATER_PATH -ErrorAction SilentlyContinue
    Pop-Location
}
