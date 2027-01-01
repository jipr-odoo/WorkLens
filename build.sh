#!/bin/bash
# Builds WorkLens and adds it to your commands and the apps menu.
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"
# GTK and WebKit headers unpacked in your home folder; not needed when the -dev packages are installed
if ! pkg-config --exists gtk4 webkitgtk-6.0 2>/dev/null && [ -f ~/.local/opt/gtk-sysroot/env.sh ]; then . ~/.local/opt/gtk-sysroot/env.sh; fi
if ! command -v go >/dev/null; then
  for d in /usr/local/go/bin /snap/bin ~/.local/opt/go/bin ~/.local/go/bin ~/go/bin; do [ -x "$d/go" ] && PATH="$d:$PATH" && break; done
fi
# WorkLens started from the apps menu does not know what your shell (fish, zsh, bash) adds to the PATH, so ask that shell
if ! command -v go >/dev/null; then
  sh=$(getent passwd "$(id -u)" | cut -d: -f7)
  g=$(setsid -w timeout -k 1 10 "${SHELL:-${sh:-/bin/bash}}" -l -i -c 'command -v go' 2>/dev/null </dev/null | grep '^/' | tail -n 1) || true
  if [ -n "$g" ] && [ -x "$g" ]; then PATH="$(dirname "$g"):$PATH"; fi
fi
command -v go >/dev/null || { echo "Go was not found. Run ./build.sh in a terminal where \"go version\" works, or see Manual setup in README.md."; exit 1; }
pkg-config --exists gtk4 webkitgtk-6.0 || { echo "The GTK 4 and WebKitGTK 6 packages are missing. See Manual setup in README.md."; exit 1; }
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
