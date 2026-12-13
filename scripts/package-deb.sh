#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(cat VERSION)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
test "$(dpkg --print-architecture)" = amd64
test "$(go env GOOS)/$(go env GOARCH)" = linux/amd64
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
pkg="$tmp/pkg"
doc="$pkg/usr/share/doc/abchrome"
mkdir -p "$pkg/DEBIAN" "$tmp/debian" "$doc/licenses" bin/deb
install -Dm755 -t "$pkg/usr/bin" bin/abchrome bin/abchrome-linux
install -Dm644 linux/abchrome.desktop "$pkg/usr/share/applications/abchrome.desktop"
install -m644 README.md config.example.json "$doc/"
install -m644 LICENSE NOTICE.md "$doc/licenses/"
install -m644 "$(go env GOROOT)/LICENSE" "$doc/licenses/Go.txt"
go mod vendor -o "$tmp/vendor"
while IFS= read -r -d '' file; do
  install -Dm644 "$file" "$doc/licenses/${file#"$tmp/vendor/"}"
done < <(find "$tmp/vendor" -type f \( -iname 'license*' -o -iname 'notice*' -o -iname 'copying*' -o -iname 'patents' \) -print0)
# Compute ABI requirements from the actual linked binaries on the build host.
touch "$tmp/debian/control"
deps=$(cd "$tmp" && dpkg-shlibdeps -O pkg/usr/bin/* | sed -n 's/^shlibs:Depends=//p')
test -n "$deps"
cat > "$pkg/DEBIAN/control" <<CONTROL
Package: abchrome
Version: $version
Architecture: amd64
Section: net
Priority: optional
Maintainer: maoshultz-droid <maoshultz-droid@users.noreply.github.com>
Homepage: https://github.com/maoshultz-droid/ab-chrome
Depends: $deps, ca-certificates, pkexec | policykit-1
Suggests: google-chrome-stable | chromium | chromium-browser
Installed-Size: $(du -sk "$pkg/usr" | cut -f1)
Description: Desktop ad filtering for Chrome and Chromium
 GTK 3 menu and command-line client with a separate browser profile,
 network filtering, cosmetic rules and subscription updates.
CONTROL
name="abchrome_${version}_amd64.deb"
dpkg-deb --root-owner-group -Zxz --build "$pkg" "bin/deb/$name"
cd bin/deb
dpkg-deb --info "$name"
sha256sum "$name" > "$name.sha256"
