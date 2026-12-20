[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$Version,
    [string]$CLIBinary = "",
    [string]$DesktopBinary = "",
    [string]$OutputDir = "dist"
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
if (!(Test-Path -LiteralPath $cliPath -PathType Leaf)) {
    throw "CLI binary not found: $cliPath. Run 'make msi' to build it."
}
if (!(Test-Path -LiteralPath $desktopPath -PathType Leaf)) {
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
    return (Test-Path -LiteralPath $candle -PathType Leaf) -and (Test-Path -LiteralPath $light -PathType Leaf)
}

function Initialize-PortableWix {
    if (Test-PortableWix) { return }

    # Serialize writers across processes. The handle is released even if a
    # build is killed, so an existing lock file never means a stale lock.
    [IO.Directory]::CreateDirectory($toolsPath) | Out-Null
    $lockPath = "$wixPath.lock"
    $deadline = [DateTime]::UtcNow.AddMinutes(3)
    while ($true) {
        try {
            $lock = [IO.File]::Open($lockPath, 'OpenOrCreate', 'ReadWrite', 'None')
            break
        } catch [IO.IOException] {
            # Only retry a Windows sharing violation (ERROR_SHARING_VIOLATION).
            if (($_.Exception.HResult -band 0xffff) -ne 32 -or [DateTime]::UtcNow -ge $deadline) { throw }
            Start-Sleep -Milliseconds 200
        }
    }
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
                [IO.Directory]::Move($wixPath, $backup)
                Write-Warning "Moved incomplete WiX cache to $backup"
            }
            [IO.Directory]::Move($extractPath, $wixPath)
        } finally {
            Remove-Item -LiteralPath $download -Recurse -Force
        }
    } finally {
        $lock.Dispose()
    }
}

if ([string]::IsNullOrWhiteSpace($candle)) {
    $candle = Join-Path $wixPath "candle.exe"
    $light = Join-Path $wixPath "light.exe"
    Initialize-PortableWix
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
New-Item -ItemType Directory -Path $stagePath | Out-Null
try {
    Copy-Item -LiteralPath $cliPath -Destination (Join-Path $stagePath "foxxycode.exe")
    Copy-Item -LiteralPath $desktopPath -Destination (Join-Path $stagePath "foxxycode-desktop.exe")

    $objectPath = Join-Path $workPath "product.wixobj"
    $wxsPath = Join-Path $root "packaging\windows\product.wxs"
    & $candle -nologo -arch x64 "-dProductVersion=$msiVersion" "-dSourceDir=$stagePath" -out $objectPath $wxsPath
    if ($LASTEXITCODE -ne 0) {
        throw "WiX compiler failed with exit code $LASTEXITCODE."
    }

    & $light -nologo -sice:ICE61 -sice:ICE69 -sice:ICE91 -out $target -pdbout (Join-Path $workPath "foxxycode.wixpdb") $objectPath
    if ($LASTEXITCODE -ne 0) {
        throw "WiX linker failed with exit code $LASTEXITCODE."
    }
} finally {
    Remove-Item -LiteralPath $workPath -Recurse -Force
}

$artifact = Get-Item -LiteralPath $target
$hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $target).Hash.ToLowerInvariant()
Write-Host "MSI: $($artifact.FullName)"
Write-Host "SHA256: $hash"
