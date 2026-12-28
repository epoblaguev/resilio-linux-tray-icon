#!/usr/bin/env bash
# Install a .desktop entry so KDE can launch stray-test from the app launcher.
# Writes only to ~/.local/share/applications (run this yourself when ready).
set -euo pipefail

cd "$(dirname "$0")/.."
BIN="$(pwd)/dist/stray-test"
ICON="$(pwd)/assets/icon.png"

if [[ ! -x "$BIN" ]]; then
    echo "error: $BIN not found — run scripts/build.sh first" >&2
    exit 1
fi

DEST="$HOME/.local/share/applications/stray-test.desktop"
mkdir -p "$HOME/.local/share/applications"

cat > "$DEST" <<EOF
[Desktop Entry]
Type=Application
Name=Stray Test
Comment=System tray test app (future Resilio Sync status monitor)
Exec=$BIN
Icon=$ICON
Terminal=false
Categories=Utility;
EOF

update-desktop-database "$HOME/.local/share/applications" 2>/dev/null || true
echo "Installed $DEST"