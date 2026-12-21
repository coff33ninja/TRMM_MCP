[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$InputMsi,
    [Parameter(Mandatory = $true)]
    [string]$OutputMsi,
    [string]$LicensePath = (Join-Path (Split-Path -Parent $PSScriptRoot) 'LICENSE')
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$tick = [char]96

function ConvertTo-RtfText {
    param([Parameter(Mandatory = $true)][string]$Text)
    $builder = [System.Text.StringBuilder]::new()
    foreach ($character in $Text.ToCharArray()) {
        $code = [int]$character
        if ($code -eq 13) { continue }
        if ($code -eq 10) { [void]$builder.Append('\par ' + [Environment]::NewLine); continue }
        if ($code -eq 9) { [void]$builder.Append('\tab '); continue }
        if ($character -eq '\') { [void]$builder.Append('\\'); continue }
        if ($character -eq '{') { [void]$builder.Append('\{'); continue }
        if ($character -eq '}') { [void]$builder.Append('\}'); continue }
        if ($code -ge 0x20 -and $code -le 0x7e) {
            [void]$builder.Append($character)
        }
        elseif ($code -lt 0x20) {
            [void]$builder.Append(' ')
        }
        else {
            $signedCode = if ($code -gt 32767) { $code - 65536 } else { $code }
            [void]$builder.Append('\u' + $signedCode + '?')
        }
    }
    return '{\rtf1\ansi\deff0\viewkind4\uc1{\fonttbl{\f0\fnil Segoe UI;}}\pard\f0\fs18 ' + $builder.ToString() + '}'
}

function Get-MsiTableSnapshot {
    param(
        [Parameter(Mandatory = $true)]$Database,
        [Parameter(Mandatory = $true)][string]$Table,
        [Parameter(Mandatory = $true)][string[]]$Columns
    )
    $quotedColumns = ($Columns | ForEach-Object { "$tick$_$tick" }) -join ', '
    $query = "SELECT $quotedColumns FROM $tick$Table$tick"
    $view = $null
    $rows = [System.Collections.Generic.List[string]]::new()
    try {
        $view = $Database.OpenView($query)
        $view.Execute()
        while ($record = $view.Fetch()) {
            try {
                $values = for ($index = 1; $index -le $Columns.Count; $index++) { [string]$record.StringData($index) }
                $rows.Add(($values -join [char]31))
            }
            finally { [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($record) }
        }
        return (($rows.ToArray() | Sort-Object) -join [char]30)
    }
    finally {
        if ($null -ne $view) {
            $view.Close()
            [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($view)
        }
    }
}

function Get-MsiPreservationSnapshot {
    param([Parameter(Mandatory = $true)]$Database)
    $tables = [ordered]@{
        Property = @('Property', 'Value')
        CustomAction = @('Action', 'Type', 'Source', 'Target', 'ExtendedType')
        InstallUISequence = @('Action', 'Condition', 'Sequence')
        InstallExecuteSequence = @('Action', 'Condition', 'Sequence')
    }
    $snapshot = [ordered]@{}
    foreach ($table in $tables.Keys) {
        $snapshot[$table] = Get-MsiTableSnapshot -Database $Database -Table $table -Columns $tables[$table]
    }
    return ($snapshot | ConvertTo-Json -Compress)
}
$inputFullPath = [IO.Path]::GetFullPath($InputMsi)
$outputFullPath = [IO.Path]::GetFullPath($OutputMsi)
$licenseFullPath = [IO.Path]::GetFullPath($LicensePath)

if (-not (Test-Path -LiteralPath $inputFullPath -PathType Leaf)) { throw "Input MSI does not exist: $inputFullPath" }
if (-not (Test-Path -LiteralPath $licenseFullPath -PathType Leaf)) { throw "License file does not exist: $licenseFullPath" }
if ([string]::Equals($inputFullPath, $outputFullPath, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'InputMsi and OutputMsi must be different paths. The source package is never modified in place.'
}
if ([IO.Path]::GetExtension($outputFullPath) -ine '.msi') { throw 'OutputMsi must have an .msi extension.' }

$outputDirectory = Split-Path -Parent $outputFullPath
New-Item -ItemType Directory -Force -Path $outputDirectory | Out-Null
Copy-Item -LiteralPath $inputFullPath -Destination $outputFullPath -Force

$installer = $null
$database = $null
$committed = $false
$failure = $null
try {
    $licenseText = [IO.File]::ReadAllText($licenseFullPath, [Text.Encoding]::UTF8).TrimEnd()
    if ([string]::IsNullOrWhiteSpace($licenseText)) { throw 'License file is empty.' }
    $rtf = ConvertTo-RtfText -Text $licenseText
    if (-not $rtf.StartsWith('{\rtf1', [StringComparison]::Ordinal)) { throw 'Generated license content is not valid RTF.' }

    $installer = New-Object -ComObject WindowsInstaller.Installer
    # 1 = msiOpenDatabaseModeTransact. Only the copied output package is opened for editing.
    $database = $installer.OpenDatabase($outputFullPath, 1)
    $preservationSnapshot = Get-MsiPreservationSnapshot -Database $database

    # Only the Control table is modified below; package identity and execution tables are untouched.

    $dialogView = $null
    $dialogRecord = $null
    try {
        $dialogView = $database.OpenView("SELECT $tick" + 'Dialog' + "$tick FROM $tick" + 'Dialog' + "$tick WHERE $tick" + 'Dialog' + "$tick = 'WelcomeDlg'")
        $dialogView.Execute()
        $dialogRecord = $dialogView.Fetch()
        if ($null -eq $dialogRecord) { throw 'Expected nFPM WelcomeDlg was not found. Refusing to guess at a different MSI layout.' }
    }
    finally {
        if ($null -ne $dialogRecord) { [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($dialogRecord) }
        if ($null -ne $dialogView) {
            $dialogView.Close()
            [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($dialogView)
        }
    }

    $controlView = $null
    $controlRecord = $null
    try {
        $controlView = $database.OpenView("SELECT $tick" + 'Type' + "$tick, $tick" + 'Text' + "$tick FROM $tick" + 'Control' + "$tick WHERE $tick" + 'Dialog_' + "$tick = 'WelcomeDlg' AND $tick" + 'Control' + "$tick = 'License'")
        $controlView.Execute()
        $controlRecord = $controlView.Fetch()
        if ($null -eq $controlRecord) { throw 'Expected WelcomeDlg.License control was not found. Refusing to modify an unknown MSI layout.' }
        $currentType = [string]$controlRecord.StringData(1)
        if ($currentType -notin @('Text', 'ScrollableText')) {
            throw "WelcomeDlg.License has unexpected control type '$currentType'. Expected Text or ScrollableText."
        }
    }
    finally {
        if ($null -ne $controlRecord) { [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($controlRecord) }
        if ($null -ne $controlView) {
            $controlView.Close()
            [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($controlView)
        }
    }

    $escapedRtf = $rtf.Replace("'", "''")
    $updateQuery = "UPDATE $tick" + 'Control' + "$tick SET $tick" + 'Type' + "$tick = 'ScrollableText', $tick" + 'Text' + "$tick = '$escapedRtf' WHERE $tick" + 'Dialog_' + "$tick = 'WelcomeDlg' AND $tick" + 'Control' + "$tick = 'License'"
    $updateView = $database.OpenView($updateQuery)
    try { $updateView.Execute() }
    finally {
        $updateView.Close()
        [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($updateView)
    }

    $database.Commit()
    $committed = $true

    # Output verification runs after releasing the transactional MSI handle.
}
catch {
    $failure = $_
}
finally {
    if ($null -ne $database) { [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($database) }
    if ($null -ne $installer) { [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($installer) }
}

if ($null -ne $failure) {
    if (Test-Path -LiteralPath $outputFullPath) { Remove-Item -LiteralPath $outputFullPath -Force }
    throw $failure
}
if (-not $committed -or -not (Test-Path -LiteralPath $outputFullPath -PathType Leaf)) {
    throw 'MSI enhancement did not commit a final output package.'
}

$verifyInstaller = $null
$verifyDatabase = $null
$verifyFailure = $null
try {
    $verifyInstaller = New-Object -ComObject WindowsInstaller.Installer
    $verifyDatabase = $verifyInstaller.OpenDatabase($outputFullPath, 0)

    $verifyView = $null
    $verifyRecord = $null
    try {
        $verifyView = $verifyDatabase.OpenView("SELECT $tick" + 'Type' + "$tick, $tick" + 'Text' + "$tick FROM $tick" + 'Control' + "$tick WHERE $tick" + 'Dialog_' + "$tick = 'WelcomeDlg' AND $tick" + 'Control' + "$tick = 'License'")
        $verifyView.Execute()
        $verifyRecord = $verifyView.Fetch()
        if ($null -eq $verifyRecord) { throw 'Enhanced MSI lost the WelcomeDlg.License control.' }
        $postChangeSnapshot = Get-MsiPreservationSnapshot -Database $verifyDatabase
        if ($postChangeSnapshot -ne $preservationSnapshot) { throw 'MSI package identity, custom actions, or install sequencing changed during enhancement.' }
        $verifyType = [string]$verifyRecord.StringData(1)
        $verifyText = [string]$verifyRecord.StringData(2)
        if ($verifyType -ne 'ScrollableText') { throw 'Enhanced MSI license control is not ScrollableText.' }
        if (-not $verifyText.StartsWith(('{' + [char]92 + 'rtf1'), [StringComparison]::Ordinal)) { throw 'Enhanced MSI license control does not contain RTF content.' }
    }
    finally {
        if ($null -ne $verifyRecord) { [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($verifyRecord) }
        if ($null -ne $verifyView) {
            $verifyView.Close()
            [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($verifyView)
        }
    }

}
catch {
    $verifyFailure = $_
}
finally {
    if ($null -ne $verifyDatabase) { [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($verifyDatabase) }
    if ($null -ne $verifyInstaller) { [void][Runtime.InteropServices.Marshal]::FinalReleaseComObject($verifyInstaller) }
}
if ($null -ne $verifyFailure) {
    if (Test-Path -LiteralPath $outputFullPath) { Remove-Item -LiteralPath $outputFullPath -Force }
    throw $verifyFailure
}

Write-Output "Enhanced MSI created: $outputFullPath"
Write-Output 'Verified: WelcomeDlg.License is ScrollableText with RTF. The source MSI was copied, not modified; only the copied package Control table was updated.'
