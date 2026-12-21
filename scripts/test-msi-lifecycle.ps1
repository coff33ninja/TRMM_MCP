[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    $work = Join-Path $env:RUNNER_TEMP 'trmm-mcp-msi-lifecycle'
    $installDir = Join-Path $env:LOCALAPPDATA 'Programs\trmm-mcp'
    function Get-UserPathValue {
        return [string](Get-ItemProperty -LiteralPath 'HKCU:\Environment' -Name Path -ErrorAction SilentlyContinue).Path
    }
    function Get-UserPathEntries {
        return @((Get-UserPathValue) -split ';' | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
    }
    function Test-UserPathContains([string]$Directory) {
        $expected = [IO.Path]::GetFullPath($Directory).TrimEnd('\')
        return @((Get-UserPathEntries) | Where-Object {
            try { [string]::Equals([IO.Path]::GetFullPath([Environment]::ExpandEnvironmentVariables($_.Trim().Trim('"')).TrimEnd('\')), $expected, [StringComparison]::OrdinalIgnoreCase) } catch { $false }
        }).Count -eq 1
    }
    New-Item -ItemType Directory -Force -Path $work | Out-Null
    $versions = @('0.1.0-rc.2.dev.1', '0.1.0-rc.2.dev.2', '0.1.0', '0.1.1')
    $packages = @()
    foreach ($version in $versions) {
        $setupPath = Join-Path $work "trmm-mcp-setup-$version.exe"
        Push-Location (Join-Path $root 'client-installer')
        try {
            $setupLdflags = "-X main.version=$version"
            & go build -trimpath -ldflags $setupLdflags -o $setupPath ./cmd/trmm-mcp-setup
            if ($LASTEXITCODE -ne 0 -or -not (Test-Path $setupPath)) { throw "AI-client installer build failed for $version." }
        }
        finally { Pop-Location }

        $server = Join-Path $work "trmm-mcp-$version.exe"
        $msi = Join-Path $work "trmm-mcp-$version.msi"
        $ldflags = "-s -w -X github.com/coff33ninja/trmm-mcp/internal/version.Version=$version -X github.com/coff33ninja/trmm-mcp/internal/version.Commit=installer-test -X github.com/coff33ninja/trmm-mcp/internal/version.Date=2026-12-13T00:00:00Z -X github.com/coff33ninja/trmm-mcp/internal/version.Dirty=false"
        & go build -trimpath -ldflags $ldflags -o $server ./cmd/trmm-mcp
        if ($LASTEXITCODE -ne 0) { throw "Server build failed for $version" }
        $env:PACKAGE_ARCH = 'amd64'
        $env:PACKAGE_VERSION = $version
        $env:MSI_PRODUCT_VERSION = ($version -split '[-+]')[0]
        $env:BINARY_PATH = $server
        $env:SETUP_BINARY_PATH = $setupPath
        & go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package --config nfpm.msi.yaml --packager msi --target $msi
        if ($LASTEXITCODE -ne 0 -or -not (Test-Path $msi)) { throw "MSI packaging failed for $version" }

        $enhancedMsi = Join-Path $work "trmm-mcp-$version-enhanced.msi"
        $sourceHash = (Get-FileHash -LiteralPath $msi -Algorithm SHA256).Hash
        & (Join-Path $PSScriptRoot 'enhance-msi.ps1') -InputMsi $msi -OutputMsi $enhancedMsi
        if (-not (Test-Path -LiteralPath $enhancedMsi)) { throw "MSI enhancement did not create an output for $version" }
        if ((Get-FileHash -LiteralPath $msi -Algorithm SHA256).Hash -ne $sourceHash) { throw "MSI enhancement modified its source package for $version" }
        $packages += $enhancedMsi
    }
    $installer = New-Object -ComObject WindowsInstaller.Installer
    $productVersions = @()
    $productCodes = @()
    foreach ($package in $packages) {
        $db = $installer.OpenDatabase($package, 0)
        $tick = [char]96
        foreach ($propertyName in @('ProductVersion', 'ProductCode')) {
            $query = 'SELECT ' + $tick + 'Value' + $tick + ' FROM ' + $tick + 'Property' + $tick + ' WHERE ' + $tick + 'Property' + $tick + ' = ''' + $propertyName + ''''
            $view = $db.OpenView($query)
            $view.Execute()
            $row = $view.Fetch()
            if (-not $row) { throw "MSI is missing its $propertyName property: $package" }
            if ($propertyName -eq 'ProductVersion') { $productVersions += $row.StringData(1) }
            else { $productCodes += $row.StringData(1) }
            $view.Close()
        }
        $filesQuery = 'SELECT ' + $tick + 'FileName' + $tick + ' FROM ' + $tick + 'File' + $tick
        $filesView = $db.OpenView($filesQuery)
        $filesView.Execute()
        $foundSetup = $false
        while ($fileRow = $filesView.Fetch()) {
            if ($fileRow.StringData(1) -match '(^|\|)trmm-mcp-setup\.exe$') { $foundSetup = $true }
        }
        $filesView.Close()
        if (-not $foundSetup) { throw "MSI does not contain trmm-mcp-setup.exe: $package" }
        $requiredPayload = @('LICENSE', 'README.md', 'CHANGELOG.md', 'INSTALLER_MENU.md', 'INSTALLER_NOTICE.md', 'PROJECT_VISION.md', 'WINDOWS.md', 'CLIENT_INSTALLER_SPEC.md', 'SECURITY_AUDIT.md')
        $payloadNames = @()
        $payloadView = $db.OpenView('SELECT ' + $tick + 'FileName' + $tick + ' FROM ' + $tick + 'File' + $tick)
        $payloadView.Execute()
        while ($payloadRow = $payloadView.Fetch()) { $payloadNames += ($payloadRow.StringData(1) -split '\|')[-1] }
        $payloadView.Close()
        foreach ($required in $requiredPayload) { if ($required -notin $payloadNames) { throw "MSI is missing required documentation payload ${required}: $package" } }
        $licenseView = $db.OpenView('SELECT ' + $tick + 'Type' + $tick + ', ' + $tick + 'Text' + $tick + ' FROM ' + $tick + 'Control' + $tick + ' WHERE ' + $tick + 'Dialog_' + $tick + ' = ''WelcomeDlg'' AND ' + $tick + 'Control' + $tick + ' = ''License''')
        $licenseView.Execute()
        $licenseRow = $licenseView.Fetch()
        $licenseDialog = $false
        if ($licenseRow -and $licenseRow.StringData(1) -eq 'ScrollableText' -and $licenseRow.StringData(2) -match 'MIT License|Permission is hereby granted') { $licenseDialog = $true }
        $licenseView.Close()
        $acceptView = $db.OpenView('SELECT ' + $tick + 'Control' + $tick + ' FROM ' + $tick + 'Control' + $tick + ' WHERE ' + $tick + 'Dialog_' + $tick + ' = ''WelcomeDlg'' AND ' + $tick + 'Control' + $tick + ' = ''Accept''')
        $acceptView.Execute()
        $licenseAcceptance = $null -ne $acceptView.Fetch()
        $acceptView.Close()
        if (-not $licenseDialog -or -not $licenseAcceptance) { throw "MSI does not display a scrollable MIT License and acceptance control in the interactive install UI: $package" }
        $shortcutView = $db.OpenView('SELECT ' + $tick + 'Name' + $tick + ', ' + $tick + 'Arguments' + $tick + ' FROM ' + $tick + 'Shortcut' + $tick)
        $shortcutView.Execute()
        $menuShortcut = $false
        while ($shortcutRow = $shortcutView.Fetch()) { if ($shortcutRow.StringData(1) -match 'trmm-mcp Setup and Documentation' -and $shortcutRow.StringData(2) -eq 'menu') { $menuShortcut = $true } }
        $shortcutView.Close()
        if (-not $menuShortcut) { throw "MSI is missing its Start Menu documentation shortcut: $package" }
    }
    $expectedProductVersions = @('0.1.0', '0.1.0', '0.1.0', '0.1.1')
    for ($i = 0; $i -lt $packages.Count; $i++) {
        if ($productVersions[$i] -ne $expectedProductVersions[$i]) { throw "Unexpected MSI ProductVersion for $($versions[$i]): $($productVersions[$i])" }
    }
    if (@($productCodes | Select-Object -Unique).Count -ne $packages.Count) { throw 'Distinct SemVer releases did not receive unique MSI ProductCodes.' }
    $summary = $installer.SummaryInformation($packages[0], 0)
    if ([int]$summary.Property(15) -ne 10) { throw 'MSI summary does not mark a per-user installation (WordCount 2|8).' }
    $database = $installer.OpenDatabase($packages[0], 0)
    $tick = [char]96
    $query = 'SELECT ' + $tick + 'Value' + $tick + ' FROM ' + $tick + 'Property' + $tick + ' WHERE ' + $tick + 'Property' + $tick + ' = ''UpgradeCode'''
    $view = $database.OpenView($query)
    $view.Execute()
    $row = $view.Fetch()
    if (-not $row) { throw 'MSI package is missing its UpgradeCode property.' }
    $upgradeCode = $row.StringData(1)
    $view.Close()

    $originalUserPath = Get-UserPathValue
    if (Test-UserPathContains $installDir) { throw 'CI runner already contains the MSI install directory in user PATH; refusing an ambiguous lifecycle test.' }
    $installArgs = @('/i', $packages[0], '/qn', '/norestart')
    $p = Start-Process msiexec.exe -ArgumentList $installArgs -Wait -PassThru
    if ($p.ExitCode -notin @(0, 3010)) { throw "Initial per-user MSI install failed: $($p.ExitCode)" }
    $serverPath = Join-Path $installDir 'trmm-mcp.exe'
    $setupInstalled = Join-Path $installDir 'trmm-mcp-setup.exe'
    if (-not (Test-Path $serverPath)) { throw "MSI did not install the executable to the default per-user path: $installDir" }
    if (-not (Test-Path $setupInstalled)) { throw 'MSI did not install the AI-client registration helper.' }
    if (-not (Test-UserPathContains $installDir)) { throw 'MSI did not add exactly one install-directory entry to the current user PATH.' }
    # Simulate a fresh terminal by loading the persisted user PATH into this test process.
    $env:PATH = (Get-UserPathValue) + ';' + $env:PATH
    $resolvedServer = Get-Command trmm-mcp -CommandType Application -ErrorAction Stop
    $resolvedSetup = Get-Command trmm-mcp-setup -CommandType Application -ErrorAction Stop
    if ([IO.Path]::GetFullPath($resolvedServer.Source) -ine [IO.Path]::GetFullPath($serverPath)) { throw "Bare trmm-mcp resolved to an unexpected executable: $($resolvedServer.Source)" }
    if ([IO.Path]::GetFullPath($resolvedSetup.Source) -ine [IO.Path]::GetFullPath($setupInstalled)) { throw "Bare trmm-mcp-setup resolved to an unexpected executable: $($resolvedSetup.Source)" }
    $pathVersion = (& trmm-mcp -version | Out-String).Trim()
    if ($LASTEXITCODE -ne 0 -or $pathVersion -notmatch [regex]::Escape("trmm-mcp $($versions[0])")) { throw "Bare trmm-mcp command failed after PATH installation: $pathVersion" }
    $setupVersion = (& $setupInstalled version | Out-String).Trim()
    if ($LASTEXITCODE -ne 0 -or $setupVersion -ne "trmm-mcp-setup $($versions[0])") { throw "Unexpected bundled helper version: $setupVersion" }
    $setupDetection = (& $setupInstalled detect --json | ConvertFrom-Json)
    if ($LASTEXITCODE -ne 0 -or $setupDetection.schema_version -ne 1) { throw 'Bundled helper detection smoke test failed.' }
    $embeddedVersion = (& $serverPath update version | Out-String).Trim()
    if ($embeddedVersion -notmatch [regex]::Escape("trmm-mcp updater $($versions[0])")) { throw "Embedded updater command is unavailable: $embeddedVersion" }
    foreach ($requiredDoc in @('LICENSE', 'README.md', 'CHANGELOG.md', 'docs\INSTALLER_MENU.md', 'docs\INSTALLER_NOTICE.md', 'docs\PROJECT_VISION.md', 'docs\WINDOWS.md', 'docs\CLIENT_INSTALLER_SPEC.md', 'docs\SECURITY_AUDIT.md')) {
        if (-not (Test-Path (Join-Path $installDir $requiredDoc))) { throw "MSI did not install required documentation: $requiredDoc" }
    }
    $menuHelp = (& $setupInstalled help | Out-String)
    if ($menuHelp -notmatch 'menu' -or $menuHelp -notmatch 'acknowledge-notice') { throw 'Bundled setup helper does not expose its documentation menu and acknowledgement requirements.' }
    $menuShortcut = Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs\trmm-mcp Setup and Documentation.lnk'
    if (-not (Test-Path $menuShortcut)) { throw 'MSI did not create its Start Menu setup and documentation shortcut.' }
    $v = (& $serverPath -version | Out-String).Trim()
    if ($v -notmatch [regex]::Escape("trmm-mcp $($versions[0])")) { throw "Unexpected initial installed version: $v" }
    $products = @($installer.RelatedProducts($upgradeCode))
    if ($products.Count -ne 1) { throw "Expected one registered per-user MSI product, found $($products.Count)." }
    if ($installer.ProductInfo($products[0], 'ProductName') -cne 'trmm-mcp') { throw 'Windows Installer registered an unexpected product name.' }

    foreach ($index in @(1, 2, 3)) {
        $upgradeArgs = @('/i', $packages[$index], '/qn', '/norestart')
        $p = Start-Process msiexec.exe -ArgumentList $upgradeArgs -Wait -PassThru
        if ($p.ExitCode -notin @(0, 3010)) { throw "MSI upgrade to $($versions[$index]) failed: $($p.ExitCode)" }
        $v = (& $serverPath -version | Out-String).Trim()
        if ($v -notmatch [regex]::Escape("trmm-mcp $($versions[$index])")) { throw "Upgrade did not install $($versions[$index]) at the original path: $v" }
        if (-not (Test-Path $setupInstalled)) { throw "Upgrade to $($versions[$index]) removed the bundled helper." }
        if (-not (Test-UserPathContains $installDir)) { throw "Upgrade to $($versions[$index]) removed or duplicated the user PATH entry." }
        $setupVersion = (& $setupInstalled version | Out-String).Trim()
        if ($LASTEXITCODE -ne 0 -or $setupVersion -ne "trmm-mcp-setup $($versions[$index])") { throw "Unexpected bundled helper version after upgrade: $setupVersion" }
        $embeddedVersion = (& $serverPath update version | Out-String).Trim()
        if ($embeddedVersion -notmatch [regex]::Escape("trmm-mcp updater $($versions[$index])")) { throw "Embedded updater did not upgrade with the server: $embeddedVersion" }
        $products = @($installer.RelatedProducts($upgradeCode))
        if ($products.Count -ne 1) { throw "Upgrade left an unexpected number of registered products: $($products.Count)." }
    }

    $repairArgs = @('/fomus', $packages[3], '/qn', '/norestart')
    $p = Start-Process msiexec.exe -ArgumentList $repairArgs -Wait -PassThru
    if ($p.ExitCode -notin @(0, 3010)) { throw "MSI repair failed: $($p.ExitCode)" }
    $v = (& $serverPath -version | Out-String).Trim()
    if ($v -notmatch 'trmm-mcp 0\.1\.1') { throw "Repair left an unexpected version: $v" }
    if (-not (Test-Path $setupInstalled)) { throw 'MSI repair did not restore the bundled helper.' }
    if (-not (Test-UserPathContains $installDir)) { throw 'MSI repair did not preserve exactly one user PATH entry.' }
    $setupVersion = (& $setupInstalled version | Out-String).Trim()
    if ($LASTEXITCODE -ne 0 -or $setupVersion -ne 'trmm-mcp-setup 0.1.1') { throw "Unexpected bundled helper version after MSI repair: $setupVersion" }
    $embeddedVersion = (& $serverPath update version | Out-String).Trim()
    if ($embeddedVersion -notmatch 'trmm-mcp updater 0\.1\.1') { throw "MSI repair did not restore the embedded updater command: $embeddedVersion" }

    $uninstallArgs = @('/x', $packages[3], '/qn', '/norestart')
    $p = Start-Process msiexec.exe -ArgumentList $uninstallArgs -Wait -PassThru
    if ($p.ExitCode -notin @(0, 3010)) { throw "MSI uninstall failed: $($p.ExitCode)" }
    if (Test-Path $serverPath) { throw 'Server executable remains after uninstall.' }
    if (Test-Path $setupInstalled) { throw 'AI-client registration helper remains after uninstall.' }
    if (Test-Path $menuShortcut) { throw 'Setup and documentation Start Menu shortcut remains after uninstall.' }
    if ((Get-UserPathValue) -cne $originalUserPath) { throw 'MSI uninstall did not restore the exact original user PATH value.' }
    if (@($installer.RelatedProducts($upgradeCode)).Count -ne 0) { throw 'Windows Installer still reports the product as installed after uninstall.' }
    Write-Host 'MSI lifecycle passed: license/acceptance UI, documentation and menu shortcut, per-user PATH add/preserve/remove, server and helper install, upgrades, repair and uninstall.'
}
finally {
    Remove-Item Env:PACKAGE_ARCH,Env:PACKAGE_VERSION,Env:MSI_PRODUCT_VERSION,Env:BINARY_PATH,Env:SETUP_BINARY_PATH -ErrorAction SilentlyContinue
    Pop-Location
}
