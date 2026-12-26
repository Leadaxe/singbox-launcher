#Requires -Version 5.1
# User-side observer only. See SPECS/225-F-N-LAUNCHER_SELF_UPDATE/PLAN.md.
# Only the launcher talks to the elevated updater. Never run the downloaded EXE.
[CmdletBinding()]
param(
    [string] $OperationId,
    [string] $CurrentVersion,
    [string] $TargetVersion,
    [string] $PackageSha256
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$journal = $null
$stage = 'preflight'

function Assert-UpdatePath([string] $Path, [bool] $Directory = $false) {
    $attributes = [IO.File]::GetAttributes($Path)
    if ($attributes.HasFlag([IO.FileAttributes]::Directory) -ne $Directory) {
        throw 'Unexpected file type.'
    }
    $part = $Path
    while ($part) {
        if ([IO.File]::GetAttributes($part).HasFlag([IO.FileAttributes]::ReparsePoint)) {
            throw 'A path contains a reparse point.'
        }
        $part = [IO.Path]::GetDirectoryName($part)
    }
}

function Write-UpdateStage([string] $Name) {
    $script:stage = $Name
    if ($null -ne $journal) {
        $entry = '{0:o} {1} {2} {3}' -f [DateTime]::UtcNow, $OperationId, $TargetVersion, $Name
        $journal.WriteLine($entry)
        $journal.Flush()
    }
}

function Test-UpdatePackage {
    Assert-UpdatePath $package
    Assert-UpdatePath $checksums
    $length = [IO.FileInfo]::new($package).Length
    if ($length -lt 1 -or $length -gt 256MB -or [IO.FileInfo]::new($checksums).Length -gt 1MB) {
        throw 'Invalid package or checksum size.'
    }

    $found = 0
    foreach ($line in [IO.File]::ReadLines($checksums)) {
        if ($line -cnotmatch '\A([0-9a-fA-F]{64}) [ *](?:\./)?([a-zA-Z0-9_][a-zA-Z0-9._-]*)\z') {
            throw 'Invalid checksums.txt.'
        }
        if ($Matches[2] -ceq $asset) {
            $found++
            if ($Matches[1] -ine $PackageSha256) { throw 'Release checksum changed.' }
        }
    }
    if ($found -ne 1) { throw 'Expected one checksum for the selected installer.' }
    if ((Get-FileHash -LiteralPath $package -Algorithm SHA256).Hash -ine $PackageSha256) {
        throw 'Installer SHA-256 mismatch.'
    }
}

function Read-UpdateRecord([string] $Path) {
    Assert-UpdatePath $Path
    if ([IO.FileInfo]::new($Path).Length -gt 256) { throw 'Oversized status record.' }
    $record = [IO.File]::ReadAllText($Path)
    if ($record -cnotmatch '\A([ -~]+)(?:\r?\n)?\z') {
        throw 'Expected a single ASCII status record.'
    }
    return $Matches[1]
}

function Start-InstalledLauncher([string] $Arguments, [bool] $Probe) {
    Assert-UpdatePath $launcher
    $info = [Diagnostics.ProcessStartInfo]::new()
    $info.FileName = $launcher
    $info.WorkingDirectory = [IO.Path]::GetDirectoryName($launcher)
    $info.UseShellExecute = $false
    $info.Arguments = $Arguments
    $info.RedirectStandardOutput = $Probe
    $info.CreateNoWindow = $Probe
    return [Diagnostics.Process]::Start($info)
}

function Confirm-InstalledLauncher {
    Write-UpdateStage 'checking-version'
    $probe = Start-InstalledLauncher '-update-version' $true
    try {
        $line = $probe.StandardOutput.ReadToEndAsync()
        if (-not $probe.WaitForExit(10000) -or $probe.ExitCode -ne 0 -or
            -not $line.Wait(1000) -or
            $line.Result -cnotmatch ('\A' + [regex]::Escape($TargetVersion) + '(?:\r?\n)?\z')) {
            throw 'The installed launcher did not confirm the requested version.'
        }
    } finally {
        $probe.Dispose()
    }

    Write-UpdateStage 'starting'
    if (Test-Path -LiteralPath $ready) { throw 'Stale launcher acknowledgement.' }
    $gui = Start-InstalledLauncher "-after-update=$OperationId" $false
    try {
        $clock = [Diagnostics.Stopwatch]::StartNew()
        while ($clock.Elapsed.TotalSeconds -lt 30) {
            if ($gui.HasExited) { throw 'The updated launcher exited before startup.' }
            if (Test-Path -LiteralPath $ready) {
                if ((Read-UpdateRecord $ready) -cne "ready $OperationId $TargetVersion $($gui.Id)") {
                    throw 'Unexpected startup acknowledgement.'
                }
                return
            }
            Start-Sleep -Milliseconds 200
        }
        throw 'The new launcher did not confirm startup.'
    } finally {
        $gui.Dispose()
    }
}

try {
    if ([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT) {
        throw 'Windows is required.'
    }
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = [Security.Principal.WindowsPrincipal]::new($identity)
    if ($identity.IsSystem -or $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
        throw 'Run the launcher as a standard user.'
    }
    if (-not [Environment]::Is64BitProcess -or [Environment]::OSVersion.Version.Major -lt 10 -or
        [Environment]::GetEnvironmentVariable('PROCESSOR_ARCHITECTURE', 'Machine') -ne 'AMD64') {
        throw 'Windows 10 or later and native 64-bit PowerShell on x64 are required.'
    }
    $versionPattern = '\Av(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\z'
    if ($OperationId -cnotmatch '\A[0-9a-f]{32}\z' -or
        $PackageSha256 -cnotmatch '\A[0-9a-f]{64}\z' -or
        $CurrentVersion -cnotmatch $versionPattern -or $TargetVersion -cnotmatch $versionPattern) {
        throw 'Expected an operation ID, two stable versions and the release SHA-256.'
    }
    if ([version]$TargetVersion.Substring(1) -le [version]$CurrentVersion.Substring(1)) {
        throw 'The target version must be newer.'
    }

    # The coordinator stages a copy of this script outside the installation.
    $directory = [IO.DirectoryInfo]::new($PSScriptRoot)
    if ($directory.Name -cne $OperationId -or $directory.Parent.Name -cne 'updates' -or
        $directory.FullName -notmatch '^[A-Za-z]:\\') {
        throw 'Expected a local updates directory for this operation.'
    }
    Assert-UpdatePath $directory.FullName $true
    $programs = [Environment]::GetFolderPath([Environment+SpecialFolder]::ProgramFiles)
    $launcher = Join-Path $programs 'singbox-launcher\singbox-launcher.exe'
    $updaterRoot = Join-Path $programs 'singbox-launcher-updater'
    $helper = Join-Path $updaterRoot 'bin\singbox-launcher-updater.exe'
    $results = Join-Path $updaterRoot 'results'
    $receipt = Join-Path $results "$OperationId.txt"
    $ready = Join-Path $PSScriptRoot 'ready'
    $asset = "singbox-launcher-$TargetVersion-win64-setup.exe"
    $package = Join-Path $PSScriptRoot $asset
    $checksums = Join-Path $PSScriptRoot 'checksums.txt'
    $log = Join-Path $PSScriptRoot 'update.log'
    $stream = [IO.File]::Open($log, 'CreateNew', 'Write', 'Read')
    $journal = [IO.StreamWriter]::new($stream)
    Write-UpdateStage 'checking-installation'
    if (-not [IO.File]::Exists($helper)) {
        throw 'Updater missing. Install the official Windows setup package manually first.'
    }
    Assert-UpdatePath $helper
    Assert-UpdatePath $launcher
    Assert-UpdatePath $results $true
    if ((Test-Path -LiteralPath $receipt) -or (Test-Path -LiteralPath $ready)) {
        throw 'This operation already has a result.'
    }
    if (-not [Console]::IsInputRedirected -or -not [Console]::IsOutputRedirected) {
        throw 'Start the update from the launcher.'
    }
    Write-UpdateStage 'checking-package'
    Test-UpdatePackage
    [Console]::Out.Write("prepared $OperationId $TargetVersion`n")
    [Console]::Out.Flush()

    # Only a progress notification. This script cannot grant permission to apply.
    Write-UpdateStage 'waiting-for-launcher'
    $inputReader = [IO.StreamReader]::new([Console]::OpenStandardInput())
    try {
        $message = $inputReader.ReadLineAsync()
        if (-not $message.Wait(600000)) { throw 'Launcher timed out.' }
        if ($message.Result -ceq "cancel $OperationId") {
            Write-UpdateStage 'cancelled'
            exit 2
        }
        if ($message.Result -cne "watch $OperationId $TargetVersion") {
            throw 'Missing or foreign operation confirmation.'
        }
    } finally {
        $inputReader.Dispose()
    }

    # The worker publishes the result atomically after Setup and lock release.
    Write-UpdateStage 'waiting-for-setup'
    $timer = [Diagnostics.Stopwatch]::StartNew()
    while (-not [IO.File]::Exists($receipt)) {
        if ($timer.Elapsed.TotalMinutes -ge 15) { throw 'No confirmed setup result.' }
        Start-Sleep -Milliseconds 250
    }
    $record = Read-UpdateRecord $receipt
    $expected = "$OperationId $TargetVersion $PackageSha256"
    switch -CaseSensitive ($record) {
        "cancelled $expected" {
            Write-UpdateStage 'cancelled'
            exit 2
        }
        "reboot $expected" {
            Write-UpdateStage 'reboot-required'
            [Console]::Error.WriteLine('Restart Windows to complete setup.')
            exit 3
        }
        "failed $expected" { throw 'Setup failed. See the protected updater log.' }
        "installed $expected" { Confirm-InstalledLauncher }
        default { throw 'The result belongs to a different operation or package.' }
    }
    foreach ($file in @($package, $checksums, $ready)) {
        try {
            Assert-UpdatePath $file
            [IO.File]::Delete($file)
        } catch {
            Write-UpdateStage 'cleanup-pending'
        }
    }
    Write-UpdateStage 'succeeded'
} catch {
    $reason = $_.Exception.Message
    [Console]::Error.WriteLine("Update failed ($stage): $reason")
    if ($null -ne $journal) { Write-UpdateStage "failed-$stage" }
    exit 1
} finally {
    if ($null -ne $journal) { $journal.Dispose() }
}
