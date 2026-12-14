# Test scripts/install.ps1 against a goreleaser snapshot (Windows only).
#
#   install-test.ps1 <snapshot dir> <version> [-Shell powershell|pwsh]
#
# Each case runs the installer as a child process with a throwaway USERPROFILE and
# LOCALAPPDATA. The user Path in the real registry is saved first and restored at
# the end, because the installer writes it.
param(
    [Parameter(Mandatory = $true, Position = 0)][string]$SnapshotDir,
    [Parameter(Mandatory = $true, Position = 1)][string]$Version,
    [string]$Shell = 'powershell'
)
$ErrorActionPreference = 'Stop'

$dist = (Resolve-Path -LiteralPath $SnapshotDir).Path
$installer = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\install.ps1')).Path
$archive = 'daiku-windows-amd64.zip'
$root = Join-Path ([IO.Path]::GetTempPath()) ('daiku-install-test-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $root | Out-Null

$script:caseName = ''
function Fail($message) {
    throw "FAIL: $($script:caseName): $message"
}
function Pass { Write-Host "ok   $($script:caseName)" }

function Get-RawPath {
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment')
    try {
        $has = $key.GetValueNames() -contains 'Path'
        if (-not $has) { return $null }
        return [pscustomobject]@{
            Value = [string]$key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
            Kind  = $key.GetValueKind('Path')
        }
    } finally { $key.Close() }
}
function Set-RawPath($saved) {
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
    try {
        if ($null -eq $saved) {
            if ($key.GetValueNames() -contains 'Path') { $key.DeleteValue('Path') }
        } else {
            $key.SetValue('Path', $saved.Value, $saved.Kind)
        }
    } finally { $key.Close() }
}
function Count-InPath($dir) {
    $raw = Get-RawPath
    if ($null -eq $raw) { return 0 }
    $n = 0
    foreach ($e in ($raw.Value -split ';')) {
        if ($e -and ($e.TrimEnd('\') -ieq $dir.TrimEnd('\'))) { $n++ }
    }
    return $n
}

$counter = 0
# Runs the installer in a fresh home. Returns an object with Code, Out, Err, Home, Local.
function Invoke-Installer($base, $extraEnv) {
    $script:counter++
    $home1 = Join-Path $root "h$($script:counter)"
    $local = Join-Path $home1 'AppData\Local'
    New-Item -ItemType Directory -Force -Path $local | Out-Null
    return Invoke-InstallerIn $home1 $local $base $extraEnv
}
function Invoke-InstallerIn($home1, $local, $base, $extraEnv) {
    # The child gets its own environment block, so this process's environment is
    # never changed (pwsh lost PROCESSOR_ARCHITECTURE after a set-and-restore).
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $Shell
    $psi.Arguments = "-NoProfile -ExecutionPolicy Bypass -File `"$installer`""
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $envs = $psi.EnvironmentVariables
    foreach ($n in @('DAIKU_INSTALL_DIR', 'DAIKU_NO_MODIFY_PATH', 'DAIKU_VERSION', 'GITHUB_PATH')) {
        if ($envs.ContainsKey($n)) { $envs.Remove($n) }
    }
    $envs['USERPROFILE'] = $home1
    $envs['LOCALAPPDATA'] = $local
    $envs['DAIKU_DOWNLOAD_BASE'] = $base
    if ($extraEnv) {
        foreach ($k in $extraEnv.Keys) {
            if ($extraEnv[$k] -eq '') {
                if ($envs.ContainsKey($k)) { $envs.Remove($k) }
            } else {
                $envs[$k] = $extraEnv[$k]
            }
        }
    }
    $p = [System.Diagnostics.Process]::Start($psi)
    $outTask = $p.StandardOutput.ReadToEndAsync()
    $errTask = $p.StandardError.ReadToEndAsync()
    $p.WaitForExit()
    return [pscustomobject]@{
        Code  = $p.ExitCode
        Out   = $outTask.Result
        Err   = $errTask.Result
        Home  = $home1
        Local = $local
    }
}

function Get-Sha256($path) {
    $stream = [IO.File]::OpenRead($path)
    try {
        $sha = [Security.Cryptography.SHA256]::Create()
        try { return ([BitConverter]::ToString($sha.ComputeHash($stream))).Replace('-', '').ToLower() } finally { $sha.Dispose() }
    } finally { $stream.Dispose() }
}

# A copy of the snapshot with a changed archive and rewritten sha256.sum.
function New-Dist($name, [scriptblock]$edit, [bool]$keepLine) {
    $d = Join-Path $root $name
    New-Item -ItemType Directory -Path $d | Out-Null
    Copy-Item -Path (Join-Path $dist '*.zip') -Destination $d
    Copy-Item -Path (Join-Path $dist '*.tar.gz') -Destination $d
    if ($edit) { & $edit (Join-Path $d $archive) }
    $lines = @(Get-Content -LiteralPath (Join-Path $dist 'sha256.sum') | Where-Object { -not $_.EndsWith("  $archive") })
    if ($keepLine) {
        $h = Get-Sha256 (Join-Path $d $archive)
        $lines += "$h  $archive"
    }
    [IO.File]::WriteAllText((Join-Path $d 'sha256.sum'), (($lines -join "`n") + "`n"))
    return $d
}

$savedPath = Get-RawPath
try {
    $script:caseName = 'default install'
    Set-RawPath $savedPath
    $r = Invoke-Installer $dist $null
    if ($r.Code -ne 0) { Fail "exit $($r.Code): $($r.Err)" }
    $dir = Join-Path $r.Local 'daiku\bin'
    $exe = Join-Path $dir 'daiku.exe'
    if (-not (Test-Path -LiteralPath $exe)) { Fail "no $exe" }
    $got = (& $exe version)
    if ($got -ne "daiku $Version") { Fail "daiku version printed '$got'" }
    $tui = Join-Path $dir 'daiku-tui.exe'
    if (-not (Test-Path -LiteralPath $tui)) { Fail "no $tui" }
    $tuiGot = (& $tui --version)
    if ($tuiGot -ne $Version) { Fail "daiku-tui --version printed '$tuiGot'" }
    if ($r.Out -notmatch 'installed daiku and daiku-tui ') { Fail "install message: $($r.Out)" }
    if ((Count-InPath $dir) -ne 1) { Fail "user Path holds the folder $(Count-InPath $dir) times" }
    Pass

    $script:caseName = 'rerun adds nothing twice'
    $r2 = Invoke-InstallerIn $r.Home $r.Local $dist $null
    if ($r2.Code -ne 0) { Fail "exit $($r2.Code): $($r2.Err)" }
    if ((Count-InPath $dir) -ne 1) { Fail "user Path holds the folder $(Count-InPath $dir) times" }
    Pass

    $script:caseName = 'DAIKU_NO_MODIFY_PATH=1'
    Set-RawPath $savedPath
    $before = Get-RawPath
    $r = Invoke-Installer $dist @{ DAIKU_NO_MODIFY_PATH = '1' }
    if ($r.Code -ne 0) { Fail "exit $($r.Code): $($r.Err)" }
    if (-not (Test-Path -LiteralPath (Join-Path $r.Local 'daiku\bin\daiku.exe'))) { Fail 'daiku not installed' }
    $after = Get-RawPath
    if ($null -eq $before -and $null -eq $after) {
    } elseif ($null -eq $before -or $null -eq $after -or $before.Value -cne $after.Value -or $before.Kind -ne $after.Kind) {
        Fail 'the user Path changed'
    }
    Pass

    $script:caseName = 'DAIKU_INSTALL_DIR'
    Set-RawPath $savedPath
    $custom = Join-Path $root 'custom'
    $r = Invoke-Installer $dist @{ DAIKU_INSTALL_DIR = $custom; DAIKU_NO_MODIFY_PATH = '1' }
    if ($r.Code -ne 0) { Fail "exit $($r.Code): $($r.Err)" }
    if (-not (Test-Path -LiteralPath (Join-Path $custom 'daiku.exe'))) { Fail 'daiku not in the custom folder' }
    if (Test-Path -LiteralPath (Join-Path $r.Local 'daiku')) { Fail 'the default folder was created' }
    Pass

    $script:caseName = 'every executable is installed'
    $extraDist = New-Dist 'extra-dist' {
        param($zip)
        $u = Join-Path $root 'unpack'
        Expand-Archive -LiteralPath $zip -DestinationPath $u
        Copy-Item -LiteralPath (Join-Path $u 'daiku.exe') -Destination (Join-Path $u 'daiku-extra.exe')
        Remove-Item -LiteralPath $zip
        Compress-Archive -Path (Join-Path $u '*') -DestinationPath $zip
    } $true
    $r = Invoke-Installer $extraDist @{ DAIKU_NO_MODIFY_PATH = '1' }
    if ($r.Code -ne 0) { Fail "exit $($r.Code): $($r.Err)" }
    $bin = Join-Path $r.Local 'daiku\bin'
    foreach ($f in @('daiku.exe', 'daiku-extra.exe')) {
        if (-not (Test-Path -LiteralPath (Join-Path $bin $f))) { Fail "$f missing" }
    }
    foreach ($f in @('README.md', 'LICENSE', 'CHANGELOG.md')) {
        if (Test-Path -LiteralPath (Join-Path $bin $f)) { Fail "$f was installed" }
    }
    Pass

    $script:caseName = 'corrupted archive'
    $badDist = New-Dist 'bad-dist' $null $true
    $fs = [IO.File]::Open((Join-Path $badDist $archive), 'Append')
    $fs.WriteByte(120)
    $fs.Close()
    $r = Invoke-Installer $badDist @{ DAIKU_NO_MODIFY_PATH = '1' }
    if ($r.Code -eq 0) { Fail 'exit 0' }
    if ($r.Err -notmatch 'checksum') { Fail "stderr does not name the checksum: $($r.Err)" }
    if (Test-Path -LiteralPath (Join-Path $r.Local 'daiku')) { Fail 'something was installed' }
    Pass

    $script:caseName = 'sha256.sum without the line'
    $noLine = New-Dist 'noline-dist' $null $false
    $r = Invoke-Installer $noLine @{ DAIKU_NO_MODIFY_PATH = '1' }
    if ($r.Code -eq 0) { Fail 'exit 0' }
    if ($r.Err -notmatch 'checksum') { Fail "stderr does not name the checksum: $($r.Err)" }
    if (Test-Path -LiteralPath (Join-Path $r.Local 'daiku')) { Fail 'something was installed' }
    Pass

    $script:caseName = 'unsupported architecture'
    $r = Invoke-Installer $dist @{ PROCESSOR_ARCHITECTURE = 'x86'; PROCESSOR_ARCHITEW6432 = ''; DAIKU_NO_MODIFY_PATH = '1' }
    if ($r.Code -eq 0) { Fail 'exit 0' }
    if ($r.Err -notmatch 'unsupported platform: Windows x86') { Fail "stderr: $($r.Err)" }
    if ($r.Err -notmatch 'amd64') { Fail 'stderr does not list the supported targets' }
    Pass

    $script:caseName = 'ARM64 installs amd64 with a note'
    $r = Invoke-Installer $dist @{ PROCESSOR_ARCHITECTURE = 'ARM64'; PROCESSOR_ARCHITEW6432 = ''; DAIKU_NO_MODIFY_PATH = '1' }
    if ($r.Code -ne 0) { Fail "exit $($r.Code): $($r.Err)" }
    if ($r.Out -notmatch 'x64 emulation') { Fail "stdout: $($r.Out)" }
    if (-not (Test-Path -LiteralPath (Join-Path $r.Local 'daiku\bin\daiku.exe'))) { Fail 'daiku not installed' }
    Pass

    $script:caseName = 'bad input'
    $r = Invoke-Installer $dist @{ DAIKU_INSTALL_DIR = 'relative\bin' }
    if ($r.Code -eq 0 -or $r.Err -notmatch 'DAIKU_INSTALL_DIR') { Fail "relative dir: $($r.Err)" }
    $r = Invoke-Installer 'http://example.com/x' $null
    if ($r.Code -eq 0 -or $r.Err -notmatch 'DAIKU_DOWNLOAD_BASE') { Fail "http base: $($r.Err)" }
    $r = Invoke-Installer $dist @{ DAIKU_VERSION = '1.0;x' }
    if ($r.Code -eq 0 -or $r.Err -notmatch 'DAIKU_VERSION') { Fail "version: $($r.Err)" }
    $r = Invoke-Installer $dist @{ DAIKU_VERSION = 'V0.10.0' }
    if ($r.Code -eq 0 -or $r.Err -notmatch 'DAIKU_VERSION') { Fail "V-prefixed version: $($r.Err)" }
    $r = Invoke-Installer $dist @{ DAIKU_INSTALL_DIR = 'C:\' }
    if ($r.Code -eq 0 -or $r.Err -notmatch 'drive root') { Fail "drive root: $($r.Err)" }
    Pass

    Write-Host 'all install.ps1 cases passed'
} finally {
    Set-RawPath $savedPath
    Remove-Item -LiteralPath $root -Recurse -Force -ErrorAction SilentlyContinue
}
