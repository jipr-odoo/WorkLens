#!/bin/bash
# Makes worklens_amd64.deb and its checksum in dist/. It installs nothing on this computer.
# Needs Go and the packages libgtk-4-dev, libwebkitgtk-6.0-dev and dpkg-dev.
set -euo pipefail
umask 022
here=$(cd "$(dirname "$(readlink -f "$0")")" && pwd)
cd "$here/.."
version=$(tr -d '[:space:]' < VERSION)
out=${1:-dist}
mkdir -p "$out"
out=$(cd "$out" && pwd)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
p=$t/debian/worklens

CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o assets/worklens-box ./box
mkdir -p "$p/usr/bin" "$p/usr/share/applications" "$p/usr/share/icons/hicolor/256x256/apps" "$p/usr/share/icons/hicolor/scalable/apps" "$p/usr/share/doc/worklens" "$p/DEBIAN"
CGO_ENABLED=1 go build -trimpath -tags production -ldflags "-s -w" -o "$p/usr/bin/worklens" .
install -m644 assets/icon.png "$p/usr/share/icons/hicolor/256x256/apps/worklens.png"
install -m644 assets/icon.svg "$p/usr/share/icons/hicolor/scalable/apps/worklens.svg"
install -m644 packaging/worklens.desktop "$p/usr/share/applications/worklens.desktop"
install -m644 packaging/copyright "$p/usr/share/doc/worklens/copyright"
install -m755 packaging/postinst packaging/postrm "$p/DEBIAN/"
printf 'worklens (%s) stable; urgency=medium\n\n  * See https://github.com/jipr-odoo/WorkLens/releases/tag/v%s\n\n -- WorkLens <jipr-odoo@users.noreply.github.com>  %s\n' "$version" "$version" "$(date -R)" |
  gzip -9n > "$p/usr/share/doc/worklens/changelog.gz"

# the packages that have the libraries of this program
printf 'Source: worklens\n\nPackage: worklens\nArchitecture: amd64\n' > "$t/debian/control"
libs=$(cd "$t" && dpkg-shlibdeps -O "$p/usr/bin/worklens" 2>/dev/null | sed -n 's/^shlibs:Depends=//p')
[ -n "$libs" ] || { echo "The needed libraries were not found"; exit 1; }
cat > "$p/DEBIAN/control" <<C
Package: worklens
Version: $version
Architecture: amd64
Maintainer: WorkLens <jipr-odoo@users.noreply.github.com>
Installed-Size: $(du -sk --exclude=DEBIAN "$p" | cut -f1)
Depends: $libs, git, bubblewrap, apparmor-profiles, xclip, libnotify-bin, xdg-utils, xdg-user-dirs, pkexec | policykit-1
Recommends: postgresql
Section: devel
Priority: optional
Homepage: https://github.com/jipr-odoo/WorkLens
Description: review Odoo pull requests and develop Odoo tasks
 WorkLens gives every pull request and every task its own folder, server and
 terminal, and lets Claude Code help with your own skills.
 .
 It only reads from GitHub. Comments and pushes are always yours.
C
dpkg-deb --root-owner-group --build "$p" "$out/worklens_amd64.deb"
cd "$out" && sha256sum worklens_amd64.deb > worklens_amd64.deb.sha256
