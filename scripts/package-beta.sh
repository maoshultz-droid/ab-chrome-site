#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(cat VERSION)
base="AB-Chrome-v$version"
app="AB Chrome.app"
dmg="$base-macOS-arm64.dmg"
zip="$base-macOS-arm64.zip"
source="$base-source-with-deps.tar.gz"
work=$(mktemp -d)
mkdir -p "$work/image" "$work/source" "$work/mount" "$work/install" bin/dist
ditto "bin/$app" "$work/image/$app"
ln -s /Applications "$work/image/Applications"
cp docs/INSTALL.md "$work/image/INSTALL.txt"
hdiutil create -quiet -ov -volname "AB Chrome $version" -fs HFS+ -format UDZO \
  -srcfolder "$work/image" "bin/dist/$dmg"
if [[ ${AB_SIGNING:-beta} == signed ]]; then
  codesign --force --timestamp --sign "${APPLE_IDENTITY:?}" "bin/dist/$dmg"
  xcrun notarytool submit "bin/dist/$dmg" --keychain-profile "${APPLE_NOTARY_PROFILE:?}" --wait
  xcrun stapler staple "bin/dist/$dmg"
elif [[ ${AB_SIGNING:-beta} != beta || "$version" != 0.* ]]; then
  exit 2
fi
hdiutil verify "bin/dist/$dmg"
hdiutil attach -readonly -nobrowse -mountpoint "$work/mount" "bin/dist/$dmg"
trap 'hdiutil detach "$work/mount"' EXIT
test "$(readlink "$work/mount/Applications")" = /Applications
ditto "$work/mount/$app" "$work/install/$app"
hdiutil detach "$work/mount"
trap - EXIT

installed="$work/install/$app"
codesign --verify --deep --strict "$installed"
test -s "$installed/Contents/Resources/ABChrome.icns"
test "$(plutil -extract CFBundleShortVersionString raw "$installed/Contents/Info.plist")" = "$version"
"$installed/Contents/MacOS/ABChrome" --self-test
for lang in ru en; do
  "$installed/Contents/MacOS/ABChrome" --ui-test -AppleLanguages "($lang)"
done
if [[ $# -gt 0 ]]; then
  bash scripts/test-upgrade.sh "$installed" "$1"
  if [[ $# -gt 1 ]]; then bash scripts/test-upgrade.sh "$installed" "$2" 0.9.3; fi
fi
# Only remove the isolated test copy, never the user's Applications folder.
rm -r "$installed"
test ! -e "$installed"
echo 'DMG installation, launch and removal OK'

git archive HEAD -- . ':(exclude)docs/ROADMAP.md' | tar -x -C "$work/source"
go mod vendor -o "$work/source/vendor"
tar -czf "bin/dist/$source" -C "$work" source
unzip -tq "bin/$zip"
cp "bin/$zip" bin/dist/
if [[ ${AB_SIGNING:-beta} == signed ]]; then
  bash scripts/check-mac.sh bin/dist "v$version" signed
fi
cd bin/dist
shasum -a 256 "$dmg" "$zip" "$source" > SHA256SUMS
shasum -a 256 -c SHA256SUMS
