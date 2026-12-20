# Package small, distinct Windows binaries. Only a disposable CI runner may
# exercise the real per-user installation, shortcut and environment changes.
param([switch]$Install, [switch]$TestPortable)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
if ($Install -and $env:MSI_TEST_RUNNER -ne 'github-hosted') {
    throw 'Only run -Install on a GitHub-hosted Windows runner.'
}

$root = Split-Path $PSScriptRoot
$scratch = Join-Path $root ("build\msi test " + [guid]::NewGuid().ToString("N"))
$authoring = Join-Path $scratch 'packaging\windows\product.wxs'
$builder = Join-Path $scratch 'scripts\build-msi.ps1'
New-Item -ItemType Directory -Force -Path (Split-Path $builder), (Split-Path $authoring) | Out-Null
Copy-Item -LiteralPath "$PSScriptRoot\build-msi.ps1" -Destination $builder
Copy-Item -LiteralPath "$root\packaging\windows\product.wxs" -Destination $authoring

$first = "$env:SystemRoot\System32\whoami.exe"
$second = "$env:SystemRoot\System32\hostname.exe"

function Test-InterleavedBuilds {
    # Finish a second make between the old desktop prerequisite and CLI
    # recipe. A tiny Go module makes the version of each payload observable.
    Copy-Item -LiteralPath "$root\Makefile" -Destination $scratch
    New-Item -ItemType Directory -Path "$scratch\internal\version", "$scratch\cmd\foxxycode" | Out-Null
    Set-Content "$scratch\go.mod" 'module github.com/hijera/foxxycode-agent' -Encoding ascii
    Set-Content "$scratch\internal\version\version.go" 'package version; var Version = "unset"' -Encoding ascii
    Set-Content "$scratch\cmd\foxxycode\main.go" @'
package main
import ("fmt"; "github.com/hijera/foxxycode-agent/internal/version")
func main() { fmt.Print(version.Version) }
'@ -Encoding ascii
    Set-Content "$scratch\interleave.mk" @'
msi: interleave
interleave:
	$(MAKE) -o ui-build msi VERSION=3.0.0
'@ -Encoding ascii
    Push-Location $scratch
    try {
        & make -o ui-build -f Makefile -f interleave.mk msi VERSION=2.0.0 'BUILD_DIR=shared build' 'DIST_DIR=shared build'
        if ($LASTEXITCODE) { throw 'Interleaved make failed.' }
        foreach ($version in '2.0.0', '3.0.0') {
            $package = "shared build\foxxycode-desktop_${version}_windows_amd64.msi"
            & "$cache\dark.exe" -nologo -x $version -o "$version.wxs" $package
            if ($LASTEXITCODE) { throw "Cannot extract $package" }
            foreach ($id in 'FoxxyCodeExecutable', 'FoxxyCodeDesktopExecutable') {
                $exe = "$scratch\$version\$id.exe"
                Copy-Item -LiteralPath "$version\File\$id" -Destination $exe
                $actual = & $exe | Out-String
                if ($actual.Trim() -ne $version) { throw "$package contains $id version $actual" }
            }
        }
    } finally { Pop-Location }
}
if ($TestPortable) {
    # Exercise the portable fallback even on a runner with WiX preinstalled.
    $cache = Join-Path $scratch 'build\tools\wix-3.14.1'
    New-Item -ItemType Directory -Path $cache -Force | Out-Null
    # A partial extraction can leave both executables but no runtime DLLs.
    Copy-Item -LiteralPath $first -Destination "$cache\candle.exe"
    Copy-Item -LiteralPath $second -Destination "$cache\light.exe"
    $savedWix = $env:WIX
    $savedPath = $env:Path
    try {
        $env:WIX = $null
        $env:Path = "$env:SystemRoot\System32;$env:SystemRoot"
        & $builder -Version 1.0.0 -CLIBinary $first -DesktopBinary $second -OutputDir $scratch
        foreach ($tool in 'candle.exe', 'light.exe', 'wix.dll', 'winterop.dll', 'darice.cub') {
            if (!(Test-Path -LiteralPath (Join-Path $cache $tool) -PathType Leaf)) {
                throw "Portable cache recovery did not restore $tool"
            }
        }
        $env:WIX = $cache
        $env:Path = "$env:ProgramFiles\Git\usr\bin;$savedPath"
        Test-InterleavedBuilds
    } finally {
        $env:WIX = $savedWix
        $env:Path = $savedPath
    }
} else {
    & $builder -Version 1.0.0 -CLIBinary $first -DesktopBinary $second -OutputDir $scratch
}
$old = Join-Path $scratch 'foxxycode-desktop_1.0.0_windows_amd64.msi'
if (Test-Path -LiteralPath "$old.lock") { throw 'Completed build left the destination locked.' }

# A second publisher must fail before touching a package still being built.
$busy = [IO.FileStream]::new("$old.lock", [IO.FileMode]::CreateNew,
    [IO.FileAccess]::Write, [IO.FileShare]::None, 1, [IO.FileOptions]::DeleteOnClose)
try {
    $before = (Get-FileHash $old).Hash
    try {
        & $builder -Version 1.0.0 -CLIBinary $second -DesktopBinary $first -OutputDir $scratch
        throw 'Two publishers accepted the same MSI destination.'
    } catch {
        if ($_.Exception.Message -notlike 'MSI already being built:*') { throw }
    }
    if ((Get-FileHash $old).Hash -ne $before) { throw 'Concurrent build changed the package.' }
} finally {
    $busy.Dispose()
}
& $builder -Version 1.0.0 -CLIBinary $first -DesktopBinary $second -OutputDir $scratch

# Inject a failure into the test copy only, after old-product removal and
# before commit. Require discovery of the earlier installation to trigger it.
$fault = @'
    <CustomAction Id="TestRollback" Error="Intentional upgrade failure" />
    <InstallExecuteSequence>
      <Custom Action="TestRollback" Before="InstallFinalize">FAIL_UPGRADE AND WIX_UPGRADE_DETECTED</Custom>
    </InstallExecuteSequence>
'@
$source = [IO.File]::ReadAllText($authoring)
[IO.File]::WriteAllText($authoring, $source.Replace('</Product>', "$fault</Product>"))
& $builder -Version 1.0.1 -CLIBinary $second -DesktopBinary $first -OutputDir $scratch
$new = Join-Path $scratch 'foxxycode-desktop_1.0.1_windows_amd64.msi'
[IO.File]::WriteAllText($authoring, $source)
& $builder -Version 1.0.1-rebuild -CLIBinary $first -DesktopBinary $second -OutputDir $scratch
$rebuild = Join-Path $scratch 'foxxycode-desktop_1.0.1-rebuild_windows_amd64.msi'
foreach ($package in $old, $new, $rebuild) {
    if (!(Test-Path -LiteralPath $package -PathType Leaf)) { throw "Missing MSI: $package" }
}
if (!$Install) { return }

$folder = Join-Path $env:LOCALAPPDATA 'Programs\foxxycode'
$cli = Join-Path $folder 'foxxycode.exe'
$desktop = Join-Path $folder 'foxxycode-desktop.exe'
$shortcut = Join-Path ([Environment]::GetFolderPath('Programs')) 'FoxxyCode\FoxxyCode.lnk'
$projects = Join-Path ([Environment]::GetFolderPath('MyDocuments')) 'FoxxyCode'
$sample = Join-Path $projects 'project.txt'
foreach ($path in @($folder, $shortcut, $projects)) {
    if (Test-Path -LiteralPath $path) { throw "Expected a clean runner, found $path" }
}

function Invoke-Installer([string]$Action, [string]$Package, [string]$Step, [switch]$FailUpgrade) {
    $log = Join-Path $scratch "$Step.log"
    $arguments = "$Action `"$Package`" /qn /norestart /l*v `"$log`""
    if ($FailUpgrade) { $arguments += ' FAIL_UPGRADE=1' }
    $process = Start-Process msiexec.exe -ArgumentList $arguments -WindowStyle Hidden -Wait -PassThru
    if ($FailUpgrade -and $process.ExitCode -eq 1603 -and
        (Select-String -LiteralPath $log -SimpleMatch 'Intentional upgrade failure' -Quiet)) { return }
    if ($FailUpgrade -or $process.ExitCode -ne 0) {
        Get-Content -LiteralPath $log -Tail 60
        throw "$Step returned unexpected exit code $($process.ExitCode)"
    }
}

function Get-InstallPathCount {
    $entries = [Environment]::GetEnvironmentVariable('Path', 'User') -split ';'
    return @($entries | Where-Object { $_.TrimEnd('\') -eq $folder }).Count
}

function Assert-Installation([string]$ExpectedCLI, [string]$ExpectedDesktop) {
    if ((Get-Content -LiteralPath $sample) -ne 'keep') { throw 'Lost the project file.' }
    if ((Get-FileHash $cli).Hash -ne (Get-FileHash $ExpectedCLI).Hash -or
        (Get-FileHash $desktop).Hash -ne (Get-FileHash $ExpectedDesktop).Hash) {
        throw 'Unexpected installed binaries.'
    }
    if ((Get-InstallPathCount) -ne 1) { throw 'Expected exactly one user Path entry.' }
    $link = (New-Object -ComObject WScript.Shell).CreateShortcut($shortcut)
    if ($link.TargetPath -ne $desktop -or $link.WorkingDirectory.TrimEnd('\') -ne $projects -or
        !(Test-Path -LiteralPath $projects -PathType Container)) {
        throw 'Invalid Start menu shortcut or missing workspace.'
    }
}

Invoke-Installer /i $old install
Set-Content -LiteralPath $sample -Value 'keep'
Assert-Installation $first $second
Copy-Item -LiteralPath $second -Destination $cli -Force
Invoke-Installer /fa $old repair
Assert-Installation $first $second
Invoke-Installer /i $new rollback -FailUpgrade
Assert-Installation $first $second
Invoke-Installer /i $new upgrade
Assert-Installation $second $first
Invoke-Installer /i $rebuild same-version
Assert-Installation $first $second
Invoke-Installer /x $rebuild uninstall
foreach ($path in @($cli, $desktop, $shortcut)) {
    if (Test-Path -LiteralPath $path) { throw "Uninstall left $path" }
}
if ((Get-InstallPathCount) -ne 0 -or (Get-Content -LiteralPath $sample) -ne 'keep') {
    throw 'Uninstall left a Path entry or lost user data.'
}

# The first entry of a REG_EXPAND_SZ Path has a special prefix in AppSearch.
$key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
$original = $key.GetValue('Path', $null, 'DoNotExpandEnvironmentNames')
if ($null -ne $original) { $kind = $key.GetValueKind('Path') }
try {
    $key.SetValue('Path', "$folder\;$original", 'ExpandString')
    Invoke-Installer /i $old manual-install
    Assert-Installation $first $second
    Invoke-Installer /fa $old manual-repair
    Assert-Installation $first $second
    Invoke-Installer /i $new manual-upgrade
    Assert-Installation $second $first
    Invoke-Installer /x $new manual-uninstall
    if ((Get-InstallPathCount) -ne 1) { throw 'Uninstall removed the pre-existing Path entry.' }
} finally {
    if ($null -eq $original) { $key.DeleteValue('Path', $false) }
    else { $key.SetValue('Path', $original, $kind) }
    $key.Dispose()
}
