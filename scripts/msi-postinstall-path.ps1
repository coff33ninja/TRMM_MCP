$ErrorActionPreference = 'Stop'
# This per-user MSI deliberately uses its canonical install location. The
# custom action runs after InstallFiles, before registry-write actions.
$installPath = Join-Path $env:LOCALAPPDATA 'Programs\trmm-mcp'
if (-not (Test-Path -LiteralPath (Join-Path $installPath 'trmm-mcp.exe'))) {
    throw 'The canonical per-user install folder was not populated; user PATH was not changed. Custom INSTALLFOLDER overrides are not supported.'
}
$installPath = [IO.Path]::GetFullPath($installPath).TrimEnd('\')
$key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
try {
    $old = [string]$key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
    $kind = if ($key.GetValueNames() -contains 'Path') { $key.GetValueKind('Path') } else { [Microsoft.Win32.RegistryValueKind]::ExpandString }
    $present = $false
    foreach ($entry in $old.Split([char]';')) {
        if ([string]::IsNullOrWhiteSpace($entry)) { continue }
        try {
            if ([string]::Equals([IO.Path]::GetFullPath([Environment]::ExpandEnvironmentVariables($entry.Trim().Trim('"')).TrimEnd('\')), $installPath, [StringComparison]::OrdinalIgnoreCase)) { $present = $true; break }
        } catch {}
    }
    if (-not $present) {
        $updated = if ([string]::IsNullOrEmpty($old)) { $installPath } else { $installPath + ';' + $old }
        $key.SetValue('Path', $updated, $kind)
    }
} finally { $key.Dispose() }
if (-not ('TrmmPathBroadcast' -as [type])) {
    Add-Type @'
using System;
using System.Runtime.InteropServices;
public static class TrmmPathBroadcast {
  [DllImport("user32.dll", CharSet=CharSet.Auto, SetLastError=true)]
  public static extern IntPtr SendMessageTimeout(IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam, uint fuFlags, uint uTimeout, out UIntPtr lpdwResult);
}
'@
}
$result = [UIntPtr]::Zero
[void][TrmmPathBroadcast]::SendMessageTimeout([IntPtr]0xffff, 0x001A, [UIntPtr]::Zero, 'Environment', 0x0002, 5000, [ref]$result)
