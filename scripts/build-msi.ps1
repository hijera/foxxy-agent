[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$Version,
    [string]$CLIBinary = "",
    [string]$DesktopBinary = "",
    [string]$OutputDir = "dist",
    [string]$BuildDir = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

if ($env:OS -ne "Windows_NT") {
    throw "The MSI target requires Windows. Build the CLI and desktop binaries on any platform, then package them on Windows."
}

$root = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot ".."))

function Resolve-FullPath([string]$Path) {
    if ([IO.Path]::IsPathRooted($Path)) {
        return [IO.Path]::GetFullPath($Path)
    }
    return [IO.Path]::GetFullPath((Join-Path (Get-Location) $Path))
}

if ([string]::IsNullOrWhiteSpace($CLIBinary)) {
    $CLIBinary = Join-Path $root "build\foxxycode.exe"
}
if ([string]::IsNullOrWhiteSpace($DesktopBinary)) {
    $DesktopBinary = Join-Path $root "build\foxxycode-desktop.exe"
}
$cliPath = Resolve-FullPath $CLIBinary
$desktopPath = Resolve-FullPath $DesktopBinary
if (!$BuildDir -and !(Test-Path -LiteralPath $cliPath -PathType Leaf)) {
    throw "CLI binary not found: $cliPath. Run 'make msi' to build it."
}
if (!$BuildDir -and !(Test-Path -LiteralPath $desktopPath -PathType Leaf)) {
    throw "Desktop binary not found: $desktopPath. Run 'make build-desktop' first."
}

$outputPath = Resolve-FullPath $OutputDir
New-Item -ItemType Directory -Force -Path $outputPath | Out-Null

$candle = ""
$light = ""
if (![string]::IsNullOrWhiteSpace($env:WIX)) {
    foreach ($directory in @($env:WIX, (Join-Path $env:WIX "bin"))) {
        $candle = Join-Path $directory "candle.exe"
        $light = Join-Path $directory "light.exe"
        if ((Test-Path -LiteralPath $candle -PathType Leaf) -and (Test-Path -LiteralPath $light -PathType Leaf)) {
            break
        }
        $candle = ""
    }
    if (!$candle) {
        throw "Expected candle.exe and light.exe in '$env:WIX' or its bin subdirectory."
    }
} else {
    $candleCommand = Get-Command "candle.exe" -ErrorAction SilentlyContinue
    $lightCommand = Get-Command "light.exe" -ErrorAction SilentlyContinue
    if ($null -ne $candleCommand -and $null -ne $lightCommand) {
        $candle = $candleCommand.Source
        $light = $lightCommand.Source
    }
}

$wixUri = "https://github.com/wixtoolset/wix3/releases/download/wix3141rtm/wix314-binaries.zip"
$wixSHA256 = "6ac824e1642d6f7277d0ed7ea09411a508f6116ba6fae0aa5f2c7daa2ff43d31"
$toolsPath = Join-Path $root "build\tools"
$wixPath = Join-Path $toolsPath "wix-3.14.1"

function Test-PortableWix {
    # Both tools can survive an interrupted extraction without their runtime.
    foreach ($name in @(
        'candle.exe', 'light.exe', 'candle.exe.config', 'light.exe.config',
        'wix.dll', 'winterop.dll', 'wconsole.dll', 'darice.cub',
        'Microsoft.Deployment.Compression.dll', 'Microsoft.Deployment.Compression.Cab.dll',
        'Microsoft.Deployment.WindowsInstaller.dll', 'Microsoft.Deployment.Resources.dll'
    )) {
        $file = [IO.FileInfo]::new((Join-Path $wixPath $name))
        if (!$file.Exists -or !$file.Length) { return $false }
    }
    return $true
}

function Wait-ForWriter([string]$lockPath, [int]$minutes = 3) {
    # A handle, not the presence of the file, identifies an active writer.
    $deadline = [DateTime]::UtcNow.AddMinutes($minutes)
    while ($true) {
        try {
            return [IO.File]::Open($lockPath, 'OpenOrCreate', 'ReadWrite', 'None')
        } catch [IO.IOException] {
            # Only retry a Windows sharing violation (ERROR_SHARING_VIOLATION).
            if (($_.Exception.HResult -band 0xffff) -ne 32 -or [DateTime]::UtcNow -ge $deadline) { throw }
            Start-Sleep -Milliseconds 200
        }
    }
}

function Move-WixDirectory([string]$from, [string]$to) {
    # Windows may still have the freshly extracted files open for scanning.
    for ($attempt = 0; ; $attempt++) {
        try {
            [IO.Directory]::Move($from, $to)
            return
        } catch [IO.IOException], [UnauthorizedAccessException] {
            if ($attempt -ge 20 -or ($_.Exception.HResult -band 0xffff) -notin 5, 32) { throw }
            Start-Sleep -Milliseconds 250
        }
    }
}

function Initialize-PortableWix {
    if (Test-PortableWix) { return }
    [IO.Directory]::CreateDirectory($toolsPath) | Out-Null
    $lock = Wait-ForWriter "$wixPath.lock"
    try {
        # A previous writer may have repaired the cache while we waited.
        if (Test-PortableWix) { return }
        $download = Join-Path $toolsPath ("wix-" + [guid]::NewGuid().ToString("N"))
        New-Item -ItemType Directory -Path $download -Force | Out-Null
        try {
            $zipPath = Join-Path $download "wix314-binaries.zip"
            Write-Host "Downloading portable WiX 3.14.1..."
            Invoke-WebRequest -UseBasicParsing -Uri $wixUri -OutFile $zipPath
            $actualHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $zipPath).Hash.ToLowerInvariant()
            if ($actualHash -ne $wixSHA256) {
                throw "WiX archive checksum mismatch: expected $wixSHA256, got $actualHash."
            }

            $extractPath = Join-Path $download "extracted"
            Add-Type -AssemblyName System.IO.Compression.FileSystem
            [IO.Compression.ZipFile]::ExtractToDirectory($zipPath, $extractPath)
            if ([IO.Directory]::Exists($wixPath)) {
                # Preserve unknown contents. Only move the incomplete cache
                # aside once its verified replacement is ready to publish.
                $backup = "$wixPath.incomplete-" + [guid]::NewGuid().ToString("N")
                Move-WixDirectory $wixPath $backup
                Write-Warning "Moved incomplete WiX cache to $backup"
            }
            Move-WixDirectory $extractPath $wixPath
        } finally {
            Remove-Item -LiteralPath $download -Recurse -Force
        }
    } finally {
        $lock.Dispose()
    }
}

function Build-Payload([string]$path, [string]$tags, [string]$flags) {
    if (!$tags -or !$flags) { throw "Missing build flags. Use 'make msi' with -BuildDir." }
    & go build -tags $tags -trimpath -ldflags $flags -o $path ./cmd/foxxycode/
    if ($LASTEXITCODE -ne 0) { throw "Go build failed for $path with exit code $LASTEXITCODE." }
}

function Publish-Binaries([string]$directory) {
    # Stage on the destination volume. Keep the first backup until both
    # replacements succeed, including when a running EXE blocks the second.
    [IO.Directory]::CreateDirectory($directory) | Out-Null
    $writer = Wait-ForWriter (Join-Path $directory '.msi-binaries.lock')
    $temp = Join-Path $directory ('.msi-' + [guid]::NewGuid().ToString('N'))
    $published = @()
    $keepBackup = $false
    try {
        [IO.Directory]::CreateDirectory($temp) | Out-Null
        Copy-Item -LiteralPath $cli, $desktop -Destination $temp
        foreach ($name in 'foxxycode.exe', 'foxxycode-desktop.exe') {
            $source = Join-Path $temp $name
            $dest = Join-Path $directory $name
            if ([IO.File]::Exists($dest)) {
                [IO.File]::Replace($source, $dest, "$source.old")
            } else {
                [IO.File]::Move($source, $dest)
            }
            $published += $name
        }
    } catch {
        $keepBackup = $true
        foreach ($name in $published) {
            $backup = Join-Path $temp "$name.old"
            $dest = Join-Path $directory $name
            if ([IO.File]::Exists($backup)) {
                [IO.File]::Replace($backup, $dest, "$backup.discard")
            } else {
                [IO.File]::Move($dest, (Join-Path $temp $name))
            }
        }
        $keepBackup = $false
        throw
    } finally {
        $writer.Dispose()
        if ($keepBackup) {
            Write-Warning "Could not roll back standalone outputs. Recovery files retained in '$temp'."
        } elseif ([IO.Directory]::Exists($temp)) {
            Remove-Item -LiteralPath $temp -Recurse -Force
        }
    }
}

$versionMatch = [regex]::Match($Version.Trim(), "^[vV]?(\d+)\.(\d+)\.(\d+)")
if ($versionMatch.Success) {
    $major = [int]$versionMatch.Groups[1].Value
    $minor = [int]$versionMatch.Groups[2].Value
    $build = [int]$versionMatch.Groups[3].Value
    if ($major -gt 255 -or $minor -gt 255 -or $build -gt 65535) {
        throw "Windows Installer versions require major/minor <= 255 and build <= 65535; got '$Version'."
    }
    $msiVersion = "$major.$minor.$build"
} else {
    $msiVersion = "0.0.0"
}

$safeVersion = $Version.Trim() -replace '[^0-9A-Za-z._+-]', '-'
if ([string]::IsNullOrWhiteSpace($safeVersion)) {
    $safeVersion = "dev"
}
$target = Join-Path $outputPath "foxxycode-desktop_${safeVersion}_windows_amd64.msi"
$workPath = Join-Path $root ("build\msi-" + [guid]::NewGuid().ToString("N"))
$stagePath = Join-Path $workPath "stage"
try {
    # The explicit enum avoids the FileStream overload taking a Boolean useAsync.
    $publisher = [IO.FileStream]::new("$target.lock", [IO.FileMode]::OpenOrCreate,
        [IO.FileAccess]::Write, [IO.FileShare]::None, 1, [IO.FileOptions]::DeleteOnClose)
} catch [IO.IOException] {
    if (($_.Exception.HResult -band 0xffff) -eq 32) { throw "MSI already being built: $target" }
    throw
}
try {
    New-Item -ItemType Directory -Path $stagePath | Out-Null
    $cli = Join-Path $stagePath "foxxycode.exe"
    $desktop = Join-Path $stagePath "foxxycode-desktop.exe"
    if ($BuildDir) {
        # ui-build replaces shared chunks. Hold the checkout lock until both
        # binaries have embedded them, even with separate BUILD_DIR values.
        $uiLock = Wait-ForWriter (Join-Path $root 'build\.msi-ui.lock') 30
        try {
            & $env:MSI_MAKE ui-build "VERSION=$Version"
            if ($LASTEXITCODE) { throw "UI build failed with exit code $LASTEXITCODE." }
            Build-Payload $desktop $env:MSI_DESKTOP_TAGS $env:MSI_DESKTOP_LDFLAGS
            Build-Payload $cli $env:MSI_CLI_TAGS $env:MSI_CLI_LDFLAGS
        } finally {
            $uiLock.Dispose()
        }
    } else {
        Copy-Item -LiteralPath $cliPath -Destination $cli
        Copy-Item -LiteralPath $desktopPath -Destination $desktop
    }

    if (!$candle) {
        $candle = Join-Path $wixPath "candle.exe"
        $light = Join-Path $wixPath "light.exe"
        Initialize-PortableWix
    }

    $objectPath = Join-Path $workPath "product.wixobj"
    $wxsPath = Join-Path $root "packaging\windows\product.wxs"
    & $candle -nologo -arch x64 "-dProductVersion=$msiVersion" "-dSourceDir=$stagePath" -out $objectPath $wxsPath
    if ($LASTEXITCODE -ne 0) {
        throw "WiX compiler failed with exit code $LASTEXITCODE."
    }

    # light can write a database before ICE validation fails. Keep it private
    # on the destination volume until validation and hashing both succeed.
    $publishDir = Join-Path $outputPath ('.msi-' + [guid]::NewGuid().ToString('N'))
    $candidate = Join-Path $publishDir ([IO.Path]::GetFileName($target))
    New-Item -ItemType Directory -Path $publishDir | Out-Null
    try {
        & $light -nologo -sice:ICE61 -sice:ICE69 -sice:ICE91 -out $candidate -pdbout (Join-Path $workPath "foxxycode.wixpdb") $objectPath
        if ($LASTEXITCODE -ne 0) {
            throw "WiX linker failed with exit code $LASTEXITCODE."
        }
        $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $candidate).Hash.ToLowerInvariant()
        if ([IO.File]::Exists($target)) {
            [IO.File]::Replace($candidate, $target, [NullString]::Value)
        } else {
            [IO.File]::Move($candidate, $target)
        }
    } finally {
        [IO.File]::Delete($candidate)
        [IO.Directory]::Delete($publishDir)
    }
    Write-Host "MSI: $target"
    Write-Host "SHA256: $hash"
    if ($BuildDir) {
        try {
            Publish-Binaries (Resolve-FullPath $BuildDir)
        } catch {
            Write-Warning "MSI created, but could not publish standalone binaries to '$BuildDir': $_"
        }
    }
} finally {
    $publisher.Dispose()
    if ([IO.Directory]::Exists($workPath)) {
        Remove-Item -LiteralPath $workPath -Recurse -Force
    }
}
