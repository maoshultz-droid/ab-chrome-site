# PowerShell 7.3+, Go and Inno Setup 6.3+ on Windows x64.
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Set-Location "$PSScriptRoot/.."
$version = (Get-Content VERSION -Raw).Trim()
if ($version -notmatch '^\d+\.\d+\.\d+$') { throw 'Invalid version' }
if ($env:GITHUB_REF_TYPE -eq 'tag' -and $env:GITHUB_REF_NAME -ne "v$version") { throw 'Tag mismatch' }
$compiler = "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
if (!(Test-Path $compiler)) { $compiler = (Get-Command ISCC.exe).Source }
$base = "AB-Chrome-v$version-Windows-x64"
$out = 'bin/windows'
if (Test-Path $out) { throw 'Use a clean bin/windows output directory' }
$dist = "$out/dist"
$installed = "$out/installed"
$portable = "$out/portable"
$src = "$out/source"
New-Item -ItemType Directory -Path $dist,$installed,$portable,$src | Out-Null
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go mod verify
(Get-Content windows/app.manifest -Raw).Replace("@VERSION@", $version) | Set-Content "$out/app.manifest" -Encoding utf8NoBOM
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -manifest "$out/app.manifest" -ico windows/abchrome.ico -o cmd/abchrome-windows/icon_windows_amd64.syso
go test -count=1 -tags integration ./cmd/abchrome-windows
go mod vendor -o "$src/vendor"
$licenses = "$installed/licenses"
New-Item -ItemType Directory -Path $licenses | Out-Null
Copy-Item LICENSE,NOTICE.md $licenses
Copy-Item "$(go env GOROOT)/LICENSE" "$licenses/Go.txt"
$vendor = (Resolve-Path "$src/vendor").Path
Get-ChildItem $vendor -Recurse -File | Where-Object Name -Match '^(license|notice|copying|patents)' | ForEach-Object {
    $target = Join-Path $licenses ([IO.Path]::GetRelativePath($vendor,$_.FullName))
    New-Item -ItemType Directory -Force -Path (Split-Path $target) | Out-Null
    Copy-Item -LiteralPath $_.FullName -Destination $target
}
Copy-Item $licenses $portable -Recurse
foreach ($dir in $installed,$portable) {
    $flags = '-s -w'
    if ($dir -eq $portable) { $flags += ' -X github.com/maoshultz-droid/ab-chrome/internal/platform.distribution=portable' }
    go build -trimpath -ldflags="$flags -H windowsgui" -o "$dir/abchrome-windows.exe" ./cmd/abchrome-windows
    go build -trimpath -ldflags="$flags" -o "$dir/abchrome.exe" ./cmd/abchrome
    Copy-Item README.md,config.example.json $dir
}
if ($env:AB_SIGNING -eq 'signed') {
    $thumb = $env:WINDOWS_THUMBPRINT
    if ($thumb -notmatch '^[a-fA-F0-9]{40}$') { throw 'Code signing certificate required' }
    $tool = (Get-Command signtool.exe -CommandType Application).Source
    $timestamp = 'http://timestamp.digicert.com'
    foreach ($dir in $installed,$portable) {
        foreach ($file in 'abchrome.exe','abchrome-windows.exe') {
            & $tool sign /sha1 $thumb /fd SHA256 /tr $timestamp /td SHA256 "$dir/$file"
            & $tool verify /pa /all "$dir/$file"
        }
    }
    # Inno Setup signs the uninstaller before embedding it in Setup.
    $sign = '/Sabchrome=$q' + $tool + '$q sign /sha1 ' + $thumb + ' /fd SHA256 /tr ' + $timestamp + ' /td SHA256 $f'
    & $compiler "/DVersion=$version" /DSignBuild $sign windows/setup.iss
} elseif ((!$env:AB_SIGNING -or $env:AB_SIGNING -eq 'beta') -and $version.StartsWith('0.')) {
    & $compiler "/DVersion=$version" windows/setup.iss
} else {
    throw 'Signing required'
}
Compress-Archive -Path "$portable/*" -DestinationPath "$dist/$base-Portable.zip"
if ($env:AB_SIGNING -eq 'signed') {
    & "$PSScriptRoot/check-windows.ps1" $dist "v$version" signed
}
Get-ChildItem $dist -File | ForEach-Object {
    "$((Get-FileHash $_.FullName).Hash.ToLowerInvariant())  $($_.Name)"
} | Set-Content "$out/SHA256SUMS" -Encoding ascii
Move-Item "$out/SHA256SUMS" $dist
