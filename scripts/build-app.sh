#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
app="bin/AB Chrome.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Helpers"
licenses="$app/Contents/Resources/licenses"
mkdir -p "$licenses"
cp LICENSE NOTICE.md "$licenses/"
cp "$(go env GOROOT)/LICENSE" "$licenses/Go.txt"
go mod vendor -o bin/vendor
while IFS= read -r file; do
    dest="$licenses/${file#bin/vendor/}"
    mkdir -p "$(dirname "$dest")"
    cp "$file" "$dest"
done < <(find bin/vendor -type f \( -iname 'license*' -o -iname 'notice*' -o -iname 'copying*' -o -iname 'patents' \))
version=$(cat VERSION)
sed "s/@VERSION@/$version/" macos/Info.plist > "$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist"
mkdir -p bin/ABChrome.iconset
swift macos/icon.swift bin/ABChrome.iconset
iconutil -c icns bin/ABChrome.iconset -o "$app/Contents/Resources/ABChrome.icns"
cp bin/abchrome-m1 "$app/Contents/Helpers/abchrome"
swiftc -swift-version 5 -O -target arm64-apple-macos13.0 macos/main.swift -o "$app/Contents/MacOS/ABChrome"
codesign --force --sign - "$app/Contents/Helpers/abchrome"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
"$app/Contents/MacOS/ABChrome" --self-test
ditto -c -k --keepParent "$app" "bin/AB-Chrome-v${version}-macOS-arm64.zip"
