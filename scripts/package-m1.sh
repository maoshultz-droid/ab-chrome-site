#!/bin/bash
# Package the committed source and its dependencies; no publishing credentials needed.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?usage: package-m1.sh vX.Y.Z}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
test -z "$(git status --porcelain)" || { echo "Commit changes before packaging" >&2; exit 1; }
go mod verify
make m1
d=$(mktemp -d)
app="$d/AB-Chrome"
mkdir -p "$app/licenses" "$d/source" "$d/out"
git archive HEAD | tar -x -C "$d/source"
go mod vendor -o "$d/source/vendor"
cp bin/abchrome-m1 scripts/Start.command README.md config.example.json "$app/"
cp "$(go env GOROOT)/LICENSE" "$app/licenses/Go.txt"
(
 cd "$d/source/vendor"
 find . -type f \( -iname 'license*' -o -iname 'notice*' -o -iname 'copying*' -o -iname 'patents' \) -print | while IFS= read -r path; do
   mkdir -p "$app/licenses/$(dirname "$path")"
   cp "$path" "$app/licenses/$path"
 done
)
cd "$d"
zip -qr "out/AB-Chrome-$version-macOS-arm64.zip" AB-Chrome
tar czf "out/AB-Chrome-$version-source-with-deps.tar.gz" source
cd out
unzip -tq *.zip
if command -v sha256sum >/dev/null; then
 sha256sum *.zip *.tar.gz > SHA256SUMS
else
 shasum -a 256 *.zip *.tar.gz > SHA256SUMS
fi
cat SHA256SUMS
pwd
