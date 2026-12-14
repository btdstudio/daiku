# daiku installer for Windows (amd64).
#
#   irm https://github.com/btdstudio/daiku/releases/latest/download/install.ps1 | iex
#
# Windows on ARM64 gets the amd64 build, which runs under x64 emulation.
#
# Environment variables:
#   DAIKU_INSTALL_DIR      absolute folder to install into (default %LOCALAPPDATA%\daiku\bin)
#   DAIKU_NO_MODIFY_PATH=1 leave the user Path alone
#   DAIKU_VERSION          a tag such as v0.10.0 (default: the latest release)
#   DAIKU_DOWNLOAD_BASE    https:// URL, file:// URL or absolute folder holding the
#                          archive and sha256.sum (for tests and mirrors)
#
# The archive's sha256 is checked against sha256.sum before anything is installed.

function Install-Daiku {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    $repo = 'btdstudio/daiku'
    $versionPattern = '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$'

    # TLS 1.2 is not on by default in Windows PowerShell 5.1.
    try {
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    } catch { }

    # Platform.
    $supported = 'Windows amd64'
    if ($PSVersionTable.Platform -eq 'Unix') {
        throw "unsupported platform: this installer is for Windows (supported: $supported)"
    }
    $arch = $env:PROCESSOR_ARCHITEW6432
    if (-not $arch) { $arch = $env:PROCESSOR_ARCHITECTURE }
    if ($arch -eq 'ARM64') {
        Write-Host 'Windows on ARM64 detected: installing the amd64 build (x64 emulation)'
    } elseif ($arch -ne 'AMD64') {
        throw "unsupported platform: Windows $arch (supported: $supported)"
    }
    $archive = 'daiku-windows-amd64.zip'

    # Environment.
    $installDir = $env:DAIKU_INSTALL_DIR
    if (-not $installDir) { $installDir = Join-Path $env:LOCALAPPDATA 'daiku\bin' }
    if ($installDir -notmatch '^([A-Za-z]:[\\/]|\\\\)') {
        throw "DAIKU_INSTALL_DIR must be an absolute path, got '$installDir'"
    }
    $installDir = $installDir.TrimEnd('\', '/')
    # TrimEnd turns C:\ into C:, a drive-relative path, so a drive root is refused.
    if ($installDir -match '^[A-Za-z]:$') {
        throw "DAIKU_INSTALL_DIR must not be a drive root, got '$env:DAIKU_INSTALL_DIR'"
    }

    $version = $env:DAIKU_VERSION
    if ($version) {
        # Case-sensitive: a leading V is refused, not lowered.
        if (-not $version.StartsWith('v', [StringComparison]::Ordinal)) { $version = "v$version" }
        if ($version -cnotmatch $versionPattern) {
            throw "DAIKU_VERSION '$($env:DAIKU_VERSION)' is not a version like v0.10.0"
        }
    }
    $base = $env:DAIKU_DOWNLOAD_BASE
    $remote = $true
    if ($base) {
        if ($base -match '^https://') {
            $base = $base.TrimEnd('/')
        } elseif ($base -match '^file://') {
            $base = ([Uri]$base).LocalPath.TrimEnd('\', '/')
            $remote = $false
        } elseif ($base -match '^([A-Za-z]:[\\/]|\\\\)') {
            $base = $base.TrimEnd('\', '/')
            $remote = $false
        } else {
            throw 'DAIKU_DOWNLOAD_BASE must be an https:// URL, a file:// URL or an absolute path'
        }
    }

    if (-not $base) {
        if (-not $version) {
            # The tag the latest release points at, by following the redirect.
            $r = Invoke-WebRequest -Method Head -UseBasicParsing -Uri "https://github.com/$repo/releases/latest"
            $final = $r.BaseResponse.ResponseUri
            if (-not $final) { $final = $r.BaseResponse.RequestMessage.RequestUri }
            $tag = ([string]$final).Split('/')[-1]
            if ($tag -cnotmatch $versionPattern) {
                throw "could not work out the latest release from '$final'"
            }
            $version = $tag
        }
        $base = "https://github.com/$repo/releases/download/$version"
        $shown = $version
    } elseif ($version) {
        $shown = $version
    } else {
        $shown = "(from $base)"
    }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('daiku-install-' + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        $fetch = {
            param($name)
            $dest = Join-Path $tmp $name
            if ($remote) {
                Invoke-WebRequest -UseBasicParsing -Uri "$base/$name" -OutFile $dest
            } else {
                Copy-Item -LiteralPath (Join-Path $base $name) -Destination $dest
            }
        }
        Write-Host "downloading $archive from $base"
        try {
            & $fetch $archive
        } catch {
            [Console]::Error.WriteLine("could not download $base/$archive")
            [Console]::Error.WriteLine('releases before the Go switchover used daiku-cli-installer, not this script')
            throw
        }
        & $fetch 'sha256.sum'

        # Checksum, before anything is extracted or installed.
        $hashes = @()
        foreach ($line in (Get-Content -LiteralPath (Join-Path $tmp 'sha256.sum'))) {
            if ($line -match '^([0-9A-Fa-f]{64})  (.+)$' -and $Matches[2] -ceq $archive) {
                $hashes += $Matches[1]
            }
        }
        if ($hashes.Count -ne 1) {
            throw "checksum: sha256.sum has $($hashes.Count) lines for $archive, want 1"
        }
        # .NET, not Get-FileHash: a powershell.exe started from pwsh inherits pwsh's
        # PSModulePath and can't load script-module cmdlets.
        $stream = [IO.File]::OpenRead((Join-Path $tmp $archive))
        try {
            $sha = [Security.Cryptography.SHA256]::Create()
            try {
                $got = ([BitConverter]::ToString($sha.ComputeHash($stream))).Replace('-', '')
            } finally { $sha.Dispose() }
        } finally { $stream.Dispose() }
        if ($got -ine $hashes[0]) {
            throw "checksum mismatch for ${archive}: got $got, sha256.sum says $($hashes[0])"
        }

        # Extract and install every executable at the top level.
        $x = Join-Path $tmp 'x'
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        [IO.Compression.ZipFile]::ExtractToDirectory((Join-Path $tmp $archive), $x)
        $exes = @(Get-ChildItem -LiteralPath $x -File -Filter '*.exe' | Sort-Object BaseName)
        if ($exes.Count -eq 0) { throw 'the archive holds no executable' }
        New-Item -ItemType Directory -Force -Path $installDir | Out-Null
        foreach ($exe in $exes) {
            $staged = Join-Path $installDir ('.' + $exe.Name + '.tmp')
            try {
                Copy-Item -LiteralPath $exe.FullName -Destination $staged -Force
                Move-Item -LiteralPath $staged -Destination (Join-Path $installDir $exe.Name) -Force
            } catch {
                Remove-Item -LiteralPath $staged -Force -ErrorAction SilentlyContinue
                throw "could not replace $($exe.Name) in ${installDir}: $($_.Exception.Message) (close any running daiku and try again)"
            }
        }
        # Join the names as "a", "a and b" or "a, b and c".
        $names = @($exes | ForEach-Object { $_.BaseName })
        if ($names.Count -eq 1) { $list = $names[0] }
        else { $list = ($names[0..($names.Count - 2)] -join ', ') + ' and ' + $names[-1] }
        Write-Host "installed $list $shown to $installDir"
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }

    # PATH: the user Path in the registry, read raw so %VAR% entries survive.
    if ($env:DAIKU_NO_MODIFY_PATH -eq '1') { return }
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
    try {
        $raw = [string]$key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
        $want = $installDir.TrimEnd('\')
        $present = $false
        foreach ($entry in ($raw -split ';')) {
            if ($entry -and ($entry.TrimEnd('\', '/') -ieq $want)) { $present = $true }
        }
        if ($present) {
            Write-Host "$installDir is already on your user Path"
        } else {
            if ($raw) { $new = $raw.TrimEnd(';') + ';' + $installDir } else { $new = $installDir }
            $key.SetValue('Path', $new, [Microsoft.Win32.RegistryValueKind]::ExpandString)
            Write-Host "added $installDir to your user Path"
            try {
                if (-not ('DaikuInstall.Native' -as [type])) {
                    Add-Type -Namespace DaikuInstall -Name Native -MemberDefinition '[DllImport("user32.dll", SetLastError=true, CharSet=CharSet.Auto)] public static extern IntPtr SendMessageTimeout(IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam, uint fuFlags, uint uTimeout, out UIntPtr lpdwResult);'
                }
                $result = [UIntPtr]::Zero
                [void][DaikuInstall.Native]::SendMessageTimeout([IntPtr]0xffff, 0x1A, [UIntPtr]::Zero, 'Environment', 2, 5000, [ref]$result)
            } catch { }
            Write-Host 'open a new terminal to use daiku'
        }
    } finally {
        $key.Close()
    }
    $inProcess = $false
    foreach ($entry in ($env:Path -split ';')) {
        if ($entry -and ($entry.TrimEnd('\', '/') -ieq $installDir.TrimEnd('\'))) { $inProcess = $true }
    }
    if (-not $inProcess) { $env:Path = "$installDir;$env:Path" }
}

Install-Daiku
