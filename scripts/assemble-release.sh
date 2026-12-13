#!/usr/bin/env bash
set -euo pipefail
version=$(cat VERSION)
base="AB-Chrome-v$version"
mkdir dist
collect() {
  local dir="artifacts/$1" file=$2 sums=${3:-SHA256SUMS}
  (
    cd "$dir" &&
    test -s "$file" &&
    tr -d '\r' < "$sums" | grep -Fx "$(sha256sum "$file")" >/dev/null
  ) || { echo "Missing or invalid package: $file" >&2; exit 1; }
  cp "$dir/$file" dist/
}
collect AB-Chrome-M1 "$base-macOS-arm64.dmg"
collect AB-Chrome-M1 "$base-macOS-arm64.zip"
collect AB-Chrome-M1 "$base-source-with-deps.tar.gz"
collect windows-x64 "$base-Windows-x64-Setup.exe"
collect windows-x64 "$base-Windows-x64-Portable.zip"
deb="abchrome_${version}_amd64.deb"
collect linux-amd64 "$deb" "$deb.sha256"
cd dist
sha256sum * > SHA256SUMS
sha256sum -c SHA256SUMS
