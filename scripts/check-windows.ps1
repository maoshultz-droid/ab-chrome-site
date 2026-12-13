param([string]$Folder, [string]$Tag, [ValidateSet('beta','signed')][string]$Mode='signed')
$ErrorActionPreference = 'Stop'
if ($Mode -eq 'beta' -and !$Tag.StartsWith('v0.')) { throw 'Beta only' }
if ($Mode -eq 'signed' -and $env:WINDOWS_THUMBPRINT -notmatch '^[a-fA-F0-9]{40}$') { throw 'Certificate required' }
$base = Join-Path $Folder "AB-Chrome-$Tag-Windows-x64"
$temp = New-Item -ItemType Directory -Path (Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid()))
Expand-Archive -LiteralPath "$base-Portable.zip" -DestinationPath $temp.FullName
foreach ($file in "$base-Setup.exe","$temp/abchrome.exe","$temp/abchrome-windows.exe") {
    $s = Get-AuthenticodeSignature -LiteralPath $file
    Write-Host "$file $($s.Status)"
    if ($Mode -eq 'beta' -and $s.Status -eq 'NotSigned') { continue }
    if ($s.Status -ne 'Valid' -or !$s.TimeStamperCertificate -or $s.SignerCertificate.Thumbprint -ne $env:WINDOWS_THUMBPRINT) {
        throw 'Authenticode verification failed'
    }
}
