#!/bin/bash
# Exercise replacement using only disposable copies and a synthetic profile.
set -euo pipefail
candidate=$1
previous=$2
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export HOME="$work/home"
app="$HOME/Applications/AB Chrome.app"
data="$HOME/Library/Application Support/AB Chrome"
bookmark="$data/profile/Default/Bookmarks"
mkdir -p "$HOME/Applications" "$(dirname "$bookmark")"
ditto -x -k "$previous" "$HOME/Applications"
codesign --verify --deep --strict "$app"
test "$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")" = "${3:-0.9.0}"
echo '{"allowlist":["upgrade.example"],"statistics":false}' > "$data/config.json"
echo '{"roots":{},"version":1}' > "$bookmark"
shasum -a 256 "$data/config.json" "$bookmark" > "$work/checksums"

check_install() {
  "$app/Contents/MacOS/ABChrome" --self-test
  "$app/Contents/Helpers/abchrome" -settings > "$work/settings.json"
  grep -Fq 'upgrade.example' "$work/settings.json"
  shasum -a 256 -c "$work/checksums"
}

check_install
cp "$work/settings.json" "$work/before.json"
mv "$app" "$work/previous.app"
ditto "$candidate" "$app"
codesign --verify --deep --strict "$app"
check_install
cmp "$work/before.json" "$work/settings.json"
rm -r "$app"
test ! -e "$app"
shasum -a 256 -c "$work/checksums"
ditto "$candidate" "$app"
check_install
cmp "$work/before.json" "$work/settings.json"
echo 'Upgrade, removal and reinstall preserved settings and profile fixture'

# Exercise the same helper entry point as SwiftUI, only inside the test HOME.
helper="$app/Contents/Helpers/abchrome"
echo '{"allowlist":["saved.example"]}' | "$helper" -save-settings
"$app/Contents/MacOS/ABChrome" --self-test
"$helper" -settings > "$work/saved.json"
grep -Fq 'saved.example' "$work/saved.json"
test "$(stat -f %Lp "$data/config.json")" = 600
