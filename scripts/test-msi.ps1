# Package small, distinct Windows binaries. Only a disposable CI runner may
# exercise the real per-user installation, shortcut and environment changes.
param([switch]$Install)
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
& $builder -Version 1.0.0 -CLIBinary $first -DesktopBinary $second -OutputDir $scratch
$old = Join-Path $scratch 'foxxycode-desktop_1.0.0_windows_amd64.msi'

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
if (!(Test-Path -LiteralPath $old) -or !(Test-Path -LiteralPath $new)) {
    throw 'Expected both MSI packages in the output directory.'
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
Assert-Installation $first $second
Set-Content -LiteralPath $sample -Value 'keep'
Remove-Item -LiteralPath $cli
Invoke-Installer /fa $old repair
Assert-Installation $first $second
Invoke-Installer /i $new rollback -FailUpgrade
Assert-Installation $first $second
Invoke-Installer /i $new upgrade
Assert-Installation $second $first
Invoke-Installer /x $new uninstall
foreach ($path in @($cli, $desktop, $shortcut)) {
    if (Test-Path -LiteralPath $path) { throw "Uninstall left $path" }
}
if ((Get-InstallPathCount) -ne 0 -or (Get-Content -LiteralPath $sample) -ne 'keep') {
    throw 'Uninstall left a Path entry or lost user data.'
}
