#!/bin/bash
# Only run on disposable CI runners.
set -euo pipefail
test "${GITHUB_ACTIONS:-}" = true
deb="abchrome_$(cat VERSION)_amd64.deb"
(cd bin/deb && sha256sum -c "$deb.sha256")
sudo apt-get install -y ./bin/deb/abchrome_0.9.3_amd64.deb
test "$(dpkg-query -W -f='${Version}' abchrome)" = 0.9.3
dpkg --compare-versions "$(cat VERSION)" gt 0.9.3
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_CONFIG_HOME="$tmp/config" XDG_DATA_HOME="$tmp/data"
echo '{"allowlist":["package.example"]}' | /usr/bin/abchrome -save-settings
/usr/bin/abchrome -settings | grep -F package.example
mkdir -p "$XDG_DATA_HOME/AB Chrome/profile"
echo preserved > "$XDG_DATA_HOME/AB Chrome/profile/marker"
sha256sum "$XDG_CONFIG_HOME/AB Chrome/config.json" "$XDG_DATA_HOME/AB Chrome/profile/marker" > "$tmp/before"
install_candidate() {
  sudo /usr/bin/apt-get --assume-yes --no-remove install "$PWD/bin/deb/$deb"
  test -x /usr/bin/pkexec
  test "$(dpkg-query -W -f='${Version}' abchrome)" = "$(cat VERSION)"
  desktop-file-validate /usr/share/applications/abchrome.desktop
  /usr/bin/abchrome -settings | grep -F package.example
  sha256sum -c "$tmp/before"
}
install_candidate
for lang in en ru; do
  LANGUAGE=$lang timeout 60s dbus-run-session -- xvfb-run -a /usr/bin/abchrome-linux --ui-test
done
sudo apt-get purge -y abchrome
test ! -e /usr/bin/abchrome
test ! -e /usr/bin/abchrome-linux
test ! -e /usr/share/applications/abchrome.desktop
sha256sum -c "$tmp/before"
install_candidate
