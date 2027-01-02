#Requires -Version 5.1
# Installed next to singbox-launcher.exe. The launcher stops the VPN and
# clears its proxy first. Only the interactive Inno installer requests UAC.
param([string] $TargetVersion)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Get-InstalledVersion {
    $key = 'HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\{9D2B9E7B-73EA-49AC-A77F-43DE503552B0}_is1'
    $location = [Microsoft.Win32.Registry]::GetValue($key, 'InstallLocation', '')
    if (-not $location -or $location.TrimEnd('\') -ne $PSScriptRoot -or
        -not [IO.File]::Exists([IO.Path]::Combine($PSScriptRoot, 'singbox-launcher.exe'))) {
        throw 'Update requires a Windows installation made with Setup.'
    }
    return [Microsoft.Win32.Registry]::GetValue($key, 'DisplayVersion', '')
}

function Assert-Upgrade {
    $current = Get-InstalledVersion
    $tag = '\Av(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\z'
    if ($current -cnotmatch $tag -or $TargetVersion -cnotmatch $tag -or
        [version]$TargetVersion.Substring(1) -le [version]$current.Substring(1)) {
        throw 'Select a newer stable release (vX.Y.Z).'
    }
}

# GitHub redirects release downloads to its asset host. Validate the next
# destination before sending anything. Never log the signed URL.
function Receive-Asset([string] $Name, [IO.Stream] $OutputStream, [int] $Limit) {
    $url = [uri]"https://github.com/Leadaxe/singbox-launcher/releases/download/$TargetVersion/$Name"
    $clock = [Diagnostics.Stopwatch]::StartNew()
    for ($hop = 0; $hop -le 1; $hop++) {
        $request = [Net.HttpWebRequest]::CreateHttp($url)
        $request.AllowAutoRedirect = $false
        $request.Proxy = $null
        $request.UserAgent = 'singbox-launcher'
        $request.Timeout = $request.ReadWriteTimeout = 30000
        $response = $request.GetResponse()
        try {
            $code = [int]$response.StatusCode
            if ($hop -eq 0 -and $code -in 301,302,303,307,308) {
                $url = [uri]$response.Headers['Location']
                if (-not $url.IsAbsoluteUri -or $url.Scheme -ne 'https' -or $url.Port -ne 443 -or
                    $url.UserInfo -or $url.Host -ne 'release-assets.githubusercontent.com') {
                    throw 'Unexpected release download destination.'
                }
                continue
            }
            if ($code -ne 200) { throw "Unexpected HTTP status $code." }
            if ($response.ContentLength -gt $Limit) { throw 'Release file too large.' }
            $source = $response.GetResponseStream()
            $buffer = [byte[]]::new(65536)
            while (($count = $source.Read($buffer, 0, $buffer.Length)) -gt 0) {
                if ($clock.Elapsed.TotalMinutes -gt 10) { throw 'Download timed out.' }
                if ($OutputStream.Length + $count -gt $Limit) { throw 'Release file too large.' }
                $OutputStream.Write($buffer, 0, $count)
            }
            if (!$OutputStream.Length -or ($response.ContentLength -ge 0 -and
                $OutputStream.Length -ne $response.ContentLength)) { throw 'Incomplete download.' }
            return
        } finally {
            $response.Dispose()
        }
    }
}

function Get-ReleaseHash([string] $Asset) {
    $list = [IO.MemoryStream]::new()
    try {
        Receive-Asset 'checksums.txt' $list 1MB
        $text = [Text.Encoding]::ASCII.GetString($list.ToArray())
    } finally {
        $list.Dispose()
    }
    $hash = $null
    foreach ($line in ($text -replace '\r?\n\z','' -split '\r?\n')) {
        if ($line -cnotmatch '\A([0-9a-fA-F]{64}) [ *](?:\./)?([a-zA-Z0-9_][a-zA-Z0-9._-]*)\z') {
            throw 'Invalid checksums.txt.'
        }
        if ($Matches[2] -eq $Asset) {
            if ($hash -or $Matches[2] -cne $Asset) { throw 'Ambiguous installer checksum.' }
            $hash = $Matches[1]
        }
    }
    if (!$hash) { throw 'Installer missing from checksums.txt.' }
    return $hash
}

# A file sharing lock alone does not pin its parent path. Open each directory
# from the top down, without FILE_SHARE_DELETE and without following junctions.
function Protect-Directory([string] $Path) {
    $handle = [Launcher.UpdatePath]::CreateFileW($Path, 1, 3, [IntPtr]::Zero, 3, 0x02200000, [IntPtr]::Zero)
    if ($handle.IsInvalid) { throw "Cannot lock directory: $Path" }
    $locks.Add($handle)
    $attributes = [IO.File]::GetAttributes($Path)
    if (!$attributes.HasFlag([IO.FileAttributes]::Directory) -or
        $attributes.HasFlag([IO.FileAttributes]::ReparsePoint)) {
        throw "Expected a local directory without links: $Path"
    }
}

function Start-Setup([string] $Path) {
    $info = [Diagnostics.ProcessStartInfo]::new()
    $info.FileName = $Path
    $info.WorkingDirectory = [Environment]::SystemDirectory
    $info.UseShellExecute = $true
    $setup = [Diagnostics.Process]::Start($info)
    if (!$setup) { throw 'Windows did not return a Setup process.' }
    try {
        $setup.WaitForExit()
        switch ($setup.ExitCode) {
            0 { return }
            1 { throw 'Setup could not start. Check the Windows permission prompt and Setup message.' }
            2 { throw 'Administrator approval or installation was cancelled.' }
            5 { throw 'Installation was interrupted. Check the installed version.' }
            8 { throw 'Restart Windows before running Setup again.' }
            default { throw "Setup failed (exit code $($setup.ExitCode)). Check the Setup message." }
        }
    } finally {
        $setup.Dispose()
    }
}

$stage = 'checking installation'
$locks = [Collections.Generic.List[IDisposable]]::new()
$directory = $package = $null
$result = 1
try {
    $user = [Security.Principal.WindowsIdentity]::GetCurrent()
    if ($user.IsSystem -or [Security.Principal.WindowsPrincipal]::new($user).IsInRole(
            [Security.Principal.WindowsBuiltInRole]::Administrator)) {
        throw 'Start the updater as a standard user. Only Setup should request administrator rights.'
    }
    if (![Environment]::Is64BitProcess -or [Environment]::OSVersion.Version.Major -lt 10 -or
        [Environment]::GetEnvironmentVariable('PROCESSOR_ARCHITECTURE', 'Machine') -ne 'AMD64') {
        throw 'Windows 10 or later and 64-bit Windows PowerShell on x64 are required.'
    }
    Assert-Upgrade
    $asset = "singbox-launcher-$TargetVersion-win64-setup.exe"
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    $stage = 'downloading checksums.txt'
    $expected = Get-ReleaseHash $asset

    $stage = 'preparing a download folder'
    Add-Type -Name UpdatePath -Namespace Launcher -MemberDefinition @'
[System.Runtime.InteropServices.DllImport("kernel32.dll", CharSet=System.Runtime.InteropServices.CharSet.Unicode, ExactSpelling=true)]
public static extern Microsoft.Win32.SafeHandles.SafeFileHandle CreateFileW(
    string path, uint access, uint share, System.IntPtr security, uint mode, uint flags, System.IntPtr template);
'@
    $local = [Environment]::GetFolderPath('LocalApplicationData')
    if ($local -notmatch '^[A-Za-z]:\\' -or [IO.DriveInfo]::new($local).DriveType -ne 'Fixed') {
        throw 'A local AppData directory is required.'
    }
    $parent = [IO.Path]::GetPathRoot($local)
    foreach ($part in $local.Substring(3).Split('\')) {
        $parent = [IO.Path]::Combine($parent, $part)
        Protect-Directory $parent
    }
    $folder = [IO.Path]::Combine($local, 'singbox-update-' + [Guid]::NewGuid().ToString('N'))
    [void][IO.Directory]::CreateDirectory($folder)
    Protect-Directory $folder
    $directory = $folder

    $stage = 'downloading Setup'
    $path = [IO.Path]::Combine($directory, $asset)
    $output = [IO.File]::Open($path, 'CreateNew', 'Write', 'None')
    $package = $path
    try { Receive-Asset $asset $output 256MB }
    finally { $output.Dispose() }

    $stage = 'verifying Setup'
    # Hash the same open stream we keep locked through UAC and Setup exit.
    # GENERIC_READ, OPEN_EXISTING and FILE_FLAG_OPEN_REPARSE_POINT. Do not
    # follow a link planted between closing the writer and opening the reader.
    $reader = [Launcher.UpdatePath]::CreateFileW($package, 2147483648, [IO.FileShare]::Read,
        [IntPtr]::Zero, 3, 0x00200000, [IntPtr]::Zero)
    if ($reader.IsInvalid) { throw 'Cannot lock the installer for verification.' }
    $locks.Add($reader)
    $locked = [IO.FileStream]::new($reader, [IO.FileAccess]::Read)
    try {
        if ([IO.File]::GetAttributes($package).HasFlag([IO.FileAttributes]::ReparsePoint) -or
            $locked.Length -lt 1 -or $locked.Length -gt 256MB) { throw 'Invalid installer file.' }
        $sha = [Security.Cryptography.SHA256]::Create()
        try { $actual = [BitConverter]::ToString($sha.ComputeHash($locked)).Replace('-', '') }
        finally { $sha.Dispose() }
        if ($actual -ne $expected) { throw 'Installer SHA-256 mismatch.' }
        Assert-Upgrade
        if ([IO.Directory]::GetFileSystemEntries($directory).Length -ne 1) {
            throw 'Unexpected files next to the installer.'
        }
        $stage = 'running Setup'
        Start-Setup $package
        $result = 0
    } finally {
        $locked.Dispose()
    }
} catch {
    $errorDetail = $_.Exception.GetBaseException()
    $reason = $errorDetail.Message
    if ($errorDetail -is [Net.WebException]) {
        $reason = "Could not download from GitHub ($($errorDetail.Status))."
        if ($errorDetail.Response) {
            $reason = "GitHub returned HTTP $([int]$errorDetail.Response.StatusCode)."
            $errorDetail.Response.Dispose()
        }
    }
    if ($errorDetail -is [ComponentModel.Win32Exception] -and $errorDetail.NativeErrorCode -eq 1223) {
        $reason = 'The Windows permission prompt was cancelled.'
    }
    $message = "Update failed ($stage). $reason"
    [Console]::Error.WriteLine($message)
    Add-Type -AssemblyName System.Windows.Forms
    [void][Windows.Forms.MessageBox]::Show($message, 'singbox-launcher', 'OK', 'Error')
} finally {
    # Never recurse into an operation directory or delete a pre-existing file.
    try { if ($package) { [IO.File]::Delete($package) } }
    catch { [Console]::Error.WriteLine('Could not remove the downloaded installer.') }
    foreach ($handle in $locks) { $handle.Dispose() }
    try { if ($directory) { [IO.Directory]::Delete($directory, $false) } }
    catch { [Console]::Error.WriteLine('Could not remove the download directory.') }
}
exit $result
