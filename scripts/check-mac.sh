#!/bin/bash
set -euo pipefail
base="$1/AB-Chrome-$2-macOS-arm64"
mode=${3:-signed}
[[ "$mode" == signed || ( "$mode" == beta && "$2" == v0.* ) ]] || exit 2
if [[ "$mode" == signed ]]; then
  [[ ${APPLE_TEAM_ID:-} =~ ^[A-Z0-9]{10}$ ]] || exit 2
fi
check() {
  codesign --verify --deep --strict "$1"
  if [[ "$mode" == signed ]]; then
    codesign --verify -R="anchor apple generic and certificate leaf[subject.OU] = \"$APPLE_TEAM_ID\" and certificate leaf[field.1.2.840.113635.100.6.1.13] exists" "$1"
  fi
}
work=$(mktemp -d)
ditto -x -k "$base.zip" "$work/zip"
hdiutil verify "$base.dmg"
hdiutil attach -readonly -nobrowse -mountpoint "$work/mount" "$base.dmg"
trap 'hdiutil detach "$work/mount"' EXIT
for dir in zip mount; do
  app="$work/$dir/AB Chrome.app"
  check "$app"
  check "$app/Contents/Helpers/abchrome"
  test "$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")" = "${2#v}"
  if [[ "$mode" == signed ]]; then
    xcrun stapler validate "$app"
    spctl --assess --type execute "$app"
  fi
done
if [[ "$mode" == signed ]]; then
  check "$base.dmg"
  xcrun stapler validate "$base.dmg"
  spctl --assess --type open --context context:primary-signature "$base.dmg"
fi
