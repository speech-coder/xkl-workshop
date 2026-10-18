#!/usr/bin/env bash
#
# Gives the desktop app its own icon and name where the desktop looks for them, so the task bar (on WSLg, the
# Windows task bar) shows the mxklab icon and not the generic Linux one. A window is matched to an icon by its app
# id (appid.go: org.wails.mxklab) naming a .desktop file; this installs that file and the icon for the current user.
# Run it after ./build.sh; run it again if the binary moves. `--remove` takes them out.
set -euo pipefail
cd "$(dirname "$0")"
data="${XDG_DATA_HOME:-$HOME/.local/share}"
id=org.wails.mxklab
app="$data/applications/$id.desktop"
png="$data/icons/hicolor/512x512/apps/mxklab.png"
svg="$data/icons/hicolor/scalable/apps/mxklab.svg"
if [[ ${1:-} == --remove ]]; then
	rm -f "$app" "$png" "$svg"
	echo "removed"
	exit 0
fi
bin="$PWD/xkl-workshop-desktop"
[[ -x $bin ]] || { echo "build it first: $bin does not exist (./build.sh)" >&2; exit 1; }
mkdir -p "$(dirname "$app")" "$(dirname "$png")" "$(dirname "$svg")"
cp packaging/mxklab.png "$png"
cp packaging/mxklab.svg "$svg"
# The path may hold spaces: the Exec key quotes it.
sed "s|@EXEC@|\"$bin\"|" packaging/$id.desktop > "$app"
command -v update-desktop-database >/dev/null && update-desktop-database "$data/applications" 2>/dev/null || true
command -v gtk-update-icon-cache >/dev/null && gtk-update-icon-cache -q -t "$data/icons/hicolor" 2>/dev/null || true
echo "installed $app and the icon; the task bar may need the app restarted (and, on WSL, wsl --shutdown) to show it"
