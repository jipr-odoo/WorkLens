#!/bin/bash
# Builds WorkLens and adds it to your commands and the apps menu.
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"
# GTK and WebKit headers unpacked in your home folder; not needed when the -dev packages are installed
if ! pkg-config --exists gtk4 webkitgtk-6.0 2>/dev/null && [ -f ~/.local/opt/gtk-sysroot/env.sh ]; then . ~/.local/opt/gtk-sysroot/env.sh; fi
if ! command -v go >/dev/null; then
  for d in /usr/local/go/bin ~/.local/opt/go/bin; do [ -x "$d/go" ] && PATH="$d:$PATH" && break; done
fi
command -v go >/dev/null || { echo "Go was not found. See Install in README.md."; exit 1; }
pkg-config --exists gtk4 webkitgtk-6.0 || { echo "The GTK 4 and WebKitGTK 6 packages are missing. See Install in README.md."; exit 1; }
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o assets/worklens-box ./box
mkdir -p bin ~/.local/bin ~/.local/share/applications ~/.local/share/icons/hicolor/256x256/apps
go build -trimpath -tags production -ldflags "-s -w" -o bin/worklens.new .
mv bin/worklens.new bin/worklens
ln -sfn "$PWD/bin/worklens" ~/.local/bin/worklens
cp assets/icon.png ~/.local/share/icons/hicolor/256x256/apps/worklens.png
cat > ~/.local/share/applications/worklens.desktop <<D
[Desktop Entry]
Type=Application
Name=WorkLens
Comment=Review Odoo pull requests and develop Odoo tasks
Exec="$PWD/bin/worklens"
Icon=$PWD/assets/icon.png
Terminal=false
Categories=Development;
StartupWMClass=worklens
D
touch ~/.local/share/icons/hicolor; update-desktop-database ~/.local/share/applications 2>/dev/null || true
echo "Done. Start it with: worklens"
