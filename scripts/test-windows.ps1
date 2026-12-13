# Only for disposable Windows runners.
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
if ($env:GITHUB_ACTIONS -ne 'true') { throw 'Requires disposable CI runner' }
Set-Location "$PSScriptRoot/../bin/windows/dist"
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public class Window {
    [DllImport("user32.dll")] public static extern bool PostMessageW(IntPtr hwnd, uint msg, IntPtr wp, IntPtr lp);
}
'@
function Test-Window([string]$Dir) {
    $proc = Start-Process "$Dir/abchrome-windows.exe" -PassThru
    for ($i=0; $i -lt 100 -and !$proc.HasExited; $i++) {
        $proc.Refresh()
        if ($proc.MainWindowHandle -ne 0) { break }
        Start-Sleep -Milliseconds 100
    }
    if ($proc.HasExited -or !$proc.MainWindowHandle) { throw "No window in $Dir" }
    # WM_COMMAND / quitID closes the window through the application's exit path.
    if (![Window]::PostMessageW($proc.MainWindowHandle,273,106,0)) { throw 'Quit failed' }
    if (!$proc.WaitForExit(10000) -or $proc.ExitCode -ne 0) { throw 'GUI exit failed' }
}
function Invoke-Setup([string]$File) {
    $proc = Start-Process $File -ArgumentList '/VERYSILENT','/SUPPRESSMSGBOXES','/NORESTART','/SP-' -Wait -PassThru
    if ($proc.ExitCode -ne 0) { throw "$File returned $($proc.ExitCode)" }
}
$installed = "$env:LOCALAPPDATA/Programs/AB Chrome"
$data = "$env:LOCALAPPDATA/AB Chrome"
$shortcut = Join-Path ([Environment]::GetFolderPath('Programs')) 'AB Chrome.lnk'
if ((Test-Path $installed) -or (Test-Path $data)) { throw 'Expected a clean runner' }
$portable = Join-Path $env:RUNNER_TEMP 'AB Portable'
$old = "$PSScriptRoot/../bin/previous/AB-Chrome-v0.9.2-Windows-x64"
if ((Get-FileHash "$old-Setup.exe").Hash -ne '299cc173108c0d02605ea861f81f3f505d597d46a778f11e8407fb0b6cd51aa3' -or
    (Get-FileHash "$old-Portable.zip").Hash -ne '0e27f0558ab40579e7036c320cd3cb89876dd979256cc2ab529b2cab5c80d9e7') {
    throw 'Previous Windows release failed verification'
}
Expand-Archive "$old-Portable.zip" $portable
Test-Window $portable
if (!(Test-Path "$portable/Data/config.json") -or (Test-Path $data)) { throw 'Portable data isolation failed' }
'{"allowlist":["portable.example"]}' | & "$portable/abchrome.exe" -save-settings
$portableHash = (Get-FileHash "$portable/Data/config.json").Hash
New-Item -ItemType Directory -Force "$portable/Data/profile" | Out-Null
Set-Content "$portable/Data/profile/marker" 'portable'
Expand-Archive (Get-Item *-Portable.zip).FullName $portable -Force
Test-Window $portable
if ((Test-Path $data) -or (Get-FileHash "$portable/Data/config.json").Hash -ne $portableHash -or
    (Get-Content "$portable/Data/profile/marker") -ne 'portable') { throw 'Portable upgrade failed' }
$setup = (Get-Item *-Setup.exe).FullName
Invoke-Setup "$old-Setup.exe"
if (!(Test-Path $shortcut)) { throw 'Missing shortcut' }
Test-Window $installed
'{"allowlist":["installed.example"]}' | & "$installed/abchrome.exe" -save-settings
$cfg = "$data/config.json"
$hash = (Get-FileHash $cfg).Hash
New-Item -ItemType Directory "$data/profile" | Out-Null
Set-Content "$data/profile/marker" 'kept'
function Test-Candidate {
    Invoke-Setup $setup
    foreach ($file in 'abchrome-windows.exe','abchrome.exe') {
        if ((Get-FileHash "$installed/$file").Hash -ne (Get-FileHash "../installed/$file").Hash) {
            throw "Wrong installed binary: $file"
        }
    }
    Test-Window $installed
    if ((Get-FileHash $cfg).Hash -ne $hash -or (Get-Content "$data/profile/marker") -ne 'kept' -or
        (& "$installed/abchrome.exe" -settings | ConvertFrom-Json).allowlist[0] -ne 'installed.example') {
        throw 'Installed settings or profile changed'
    }
}
Test-Candidate
Invoke-Setup "$installed/unins000.exe"
if ((Test-Path "$installed/abchrome-windows.exe") -or (Test-Path "$installed/abchrome.exe") -or (Test-Path $shortcut)) { throw 'Uninstall failed' }
if ((Get-FileHash $cfg).Hash -ne $hash -or (Get-Content "$data/profile/marker") -ne 'kept') { throw 'User data changed' }
if ((& "$portable/abchrome.exe" -settings | ConvertFrom-Json).allowlist[0] -ne 'portable.example') { throw 'Portable settings changed' }
Test-Candidate
Invoke-Setup "$installed/unins000.exe"
