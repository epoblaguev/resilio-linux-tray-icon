#!/usr/bin/env bash
# Install a .desktop entry so KDE can launch resilio-tray from the app launcher.
# Writes only to ~/.local/share/applications (run this yourself when ready).
set -euo pipefail

cd "$(dirname "$0")/.."
BIN="$(pwd)/dist/resilio-tray"
ICON="$(pwd)/assets/icon.png"

if [[ ! -x "$BIN" ]]; then
    echo "error: $BIN not found — run scripts/build.sh first" >&2
    exit 1
fi

DEST="$HOME/.local/share/applications/resilio-tray.desktop"
mkdir -p "$HOME/.local/share/applications"

cat > "$DEST" <<EOF
[Desktop Entry]
Type=Application
Name=Resilio Sync Tray
Comment=Resilio Sync status in the system tray
Exec=$BIN
Icon=$ICON
Terminal=false
Categories=Utility;
EOF

update-desktop-database "$HOME/.local/share/applications" 2>/dev/null || true
echo "Installed $DEST"