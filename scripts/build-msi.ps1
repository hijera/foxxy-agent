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
    $candle = Join-Path $env:WIX "candle.exe"
    $light = Join-Path $env:WIX "light.exe"
    if (!(Test-Path -LiteralPath $candle -PathType Leaf) -or !(Test-Path -LiteralPath $light -PathType Leaf)) {
        throw "WIX is set to '$env:WIX', but candle.exe or light.exe is missing there."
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

if ([string]::IsNullOrWhiteSpace($candle)) {
    $candle = Join-Path $wixPath "candle.exe"
    $light = Join-Path $wixPath "light.exe"
    if (!(Test-Path -LiteralPath $candle -PathType Leaf) -or !(Test-Path -LiteralPath $light -PathType Leaf)) {
        New-Item -ItemType Directory -Force -Path $toolsPath | Out-Null
        $zipPath = Join-Path $toolsPath "wix314-binaries.zip"
        Write-Host "Downloading portable WiX 3.14.1..."
        Invoke-WebRequest -UseBasicParsing -Uri $wixUri -OutFile $zipPath
        $actualHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $zipPath).Hash.ToLowerInvariant()
        if ($actualHash -ne $wixSHA256) {
            throw "WiX archive checksum mismatch: expected $wixSHA256, got $actualHash."
        }

        $extractPath = Join-Path $toolsPath "wix-3.14.1.extracting"
        if (Test-Path -LiteralPath $extractPath) {
            Remove-Item -LiteralPath $extractPath -Recurse -Force
        }
        New-Item -ItemType Directory -Force -Path $extractPath | Out-Null
        $tar = Join-Path $env:SystemRoot "System32\tar.exe"
        & $tar -xf $zipPath -C $extractPath
        if ($LASTEXITCODE -ne 0) {
            throw "Could not extract portable WiX with tar.exe (exit code $LASTEXITCODE)."
        }
        if (Test-Path -LiteralPath $wixPath) {
            Remove-Item -LiteralPath $wixPath -Recurse -Force
        }
        Move-Item -LiteralPath $extractPath -Destination $wixPath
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
$workPath = Join-Path $root "build\msi"
$stagePath = Join-Path $workPath "stage"
if (Test-Path -LiteralPath $workPath) {
    Remove-Item -LiteralPath $workPath -Recurse -Force
}
New-Item -ItemType Directory -Force -Path $stagePath | Out-Null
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

$artifact = Get-Item -LiteralPath $target
$hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $target).Hash.ToLowerInvariant()
Write-Host "MSI: $($artifact.FullName)"
Write-Host "SHA256: $hash"
