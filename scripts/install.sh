#!/usr/bin/env bash
# Install resilio-tray for the current user (no root needed):
#
#   - copies the binary to ~/.local/bin/resilio-tray
#   - installs the icon into the hicolor icon theme
#   - writes a KDE launcher entry (~/.local/share/applications/)
#   - with --autostart, also starts it at login (~/.config/autostart/),
#     after the panel, so the tray icon registers cleanly
#
# Usage:
#   ./scripts/build.sh                 # build first (dist/resilio-tray)
#   ./scripts/install.sh               # binary + launcher entry
#   ./scripts/install.sh --autostart   # ... plus run at login
#   ./scripts/install.sh --uninstall   # remove everything installed
set -euo pipefail

BIN_NAME=resilio-tray
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="$ROOT/dist/$BIN_NAME"
SRC_ICON="$ROOT/assets/icon.png"

BIN_DIR="$HOME/.local/bin"
BIN="$BIN_DIR/$BIN_NAME"
ICON_DEST="$HOME/.local/share/icons/hicolor/256x256/apps/$BIN_NAME.png"
LAUNCHER_DIR="$HOME/.local/share/applications"
LAUNCHER="$LAUNCHER_DIR/$BIN_NAME.desktop"
AUTOSTART_DIR="$HOME/.config/autostart"
AUTOSTART="$AUTOSTART_DIR/$BIN_NAME.desktop"

usage() {
    sed -n '2,14p' "$0" | sed 's/^# \{0,1\}//'
}

AUTOSTART_ENABLED=false
UNINSTALL=false
for arg in "$@"; do
    case "$arg" in
        --autostart) AUTOSTART_ENABLED=true ;;
        --uninstall) UNINSTALL=true ;;
        -h|--help)   usage; exit 0 ;;
        *) echo "error: unknown option: $arg" >&2; usage >&2; exit 1 ;;
    esac
done

if $UNINSTALL; then
    rm -f "$BIN" "$ICON_DEST" "$LAUNCHER" "$AUTOSTART"
    update-desktop-database "$LAUNCHER_DIR" 2>/dev/null || true
    echo "Uninstalled: $BIN"
    echo "           $ICON_DEST"
    echo "           $LAUNCHER"
    echo "           $AUTOSTART"
    exit 0
fi

if [[ ! -x "$SRC" ]]; then
    echo "error: $SRC not found — run scripts/build.sh first" >&2
    exit 1
fi
if [[ ! -f "$SRC_ICON" ]]; then
    echo "error: $SRC_ICON not found" >&2
    exit 1
fi

# Binary.
mkdir -p "$BIN_DIR"
install -m 755 "$SRC" "$BIN"
echo "Installed binary:  $BIN"

# Icon (hicolor theme, referenced by name from the .desktop entries).
mkdir -p "$(dirname "$ICON_DEST")"
install -m 644 "$SRC_ICON" "$ICON_DEST"
echo "Installed icon:    $ICON_DEST"

# Shared .desktop body. The autostart copy additionally asks Plasma to
# launch it after the panel, so the StatusNotifierItem registration does
# not race the tray on login.
desktop_body() {
    cat <<EOF
[Desktop Entry]
Type=Application
Name=Resilio Sync Tray
Comment=Resilio Sync status in the system tray
Exec=$BIN
Icon=$BIN_NAME
Terminal=false
Categories=Utility;
EOF
}

mkdir -p "$LAUNCHER_DIR"
desktop_body > "$LAUNCHER"
echo "Installed launcher: $LAUNCHER"

if $AUTOSTART_ENABLED; then
    mkdir -p "$AUTOSTART_DIR"
    {
        desktop_body
        echo "X-GNOME-Autostart-enabled=true"
        echo "X-KDE-autostart-after=panel"
    } > "$AUTOSTART"
    echo "Installed autostart: $AUTOSTART"
    echo "(manage or disable it under System Settings -> Applications -> Autostart)"
fi

update-desktop-database "$LAUNCHER_DIR" 2>/dev/null || true