$ErrorActionPreference = 'Stop'
# Match the canonical per-user MSI install location. This hook runs before
# package files are removed, and never touches unrelated PATH entries.
$installPath = Join-Path $env:LOCALAPPDATA 'Programs\trmm-mcp'
$installPath = [IO.Path]::GetFullPath($installPath).TrimEnd('\')
$key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
if ($null -eq $key) { exit 0 }
try {
    $old = [string]$key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
    if ([string]::IsNullOrEmpty($old)) { exit 0 }
    $kind = $key.GetValueKind('Path')
    $kept = [System.Collections.Generic.List[string]]::new()
    foreach ($entry in $old.Split([char]';')) {
        $remove = $false
        if (-not [string]::IsNullOrWhiteSpace($entry)) {
            try {
                $remove = [string]::Equals([IO.Path]::GetFullPath([Environment]::ExpandEnvironmentVariables($entry.Trim().Trim('"')).TrimEnd('\')), $installPath, [StringComparison]::OrdinalIgnoreCase)
            } catch {}
        }
        if (-not $remove) { $kept.Add($entry) }
    }
    $key.SetValue('Path', [string]::Join(';', $kept.ToArray()), $kind)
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
