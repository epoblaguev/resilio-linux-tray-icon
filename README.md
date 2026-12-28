# Resilio Sync Tray

A Linux system-tray app that keeps the [Resilio Sync](https://www.resilio.com/)
daemon's status in your panel: live upload/download speeds, files-left
progress, and one-click pause/resume — no browser tab required.

Built with **Go + Fyne**. Works with any StatusNotifierItem (SNI) tray:
tested on KDE Plasma 6 (X11 and Wayland), Fedora.

## Features

- **Live status in the tray tooltip** — hover the icon for
  `19.7 MB/s up, 0.0 kB/s down · 3562 files left (54% synced)`, with
  `(Paused)` while syncing is paused.
- **Status badge on the icon** — a small corner badge reflects the current
  state at a glance:

  | Badge | Meaning |
  |---|---|
  | none | idle (logged out, or nothing moving) |
  | ⏸ amber bars | syncing paused |
  | ↓ blue arrow | downloading |
  | ↑ green arrow | uploading |
  | ↓↑ both | transferring in both directions |
  | ! red | daemon unreachable / auth failure |

- **Pause / Resume Syncing** straight from the menu.
- **Open GUI** — jumps to the Resilio WebUI in your default browser.
- **Credentials in the system keyring** (KWallet / Secret Service) —
  encrypted, never a plain-text file. Saved settings log you in silently on
  the next start; **Logout** deletes the stored item.
- **Starts hidden** — the tray icon is the entire UI. The menu is static
  during transfers, so clicks always register.

## Requirements

- A Resilio Sync daemon with its local WebUI enabled
  (default: `http://localhost:8888`, Basic-auth WebUI user).
- Linux with a system tray (SNI). On KDE Plasma, the icon appears in the
  panel automatically.

## Install

No toolchain needed on the host — the build runs in a container (podman or
docker):

```sh
./scripts/build.sh        # -> ./dist/resilio-tray
./dist/resilio-tray       # the icon appears in the panel
```

If you have a Go toolchain and the GL/X11 development headers, plain
`go build -o dist/resilio-tray .` works too.

### Install for the current user

`scripts/install.sh` copies the binary to `~/.local/bin/`, adds the icon to
the icon theme, and registers a KDE launcher entry — no root needed:

```sh
./scripts/install.sh               # binary + launcher entry
./scripts/install.sh --autostart   # also run at login (started after the panel)
./scripts/install.sh --uninstall   # remove it all
```

### Flatpak

A Flatpak bundle can be built instead — still no Go toolchain on the host,
the build runs inside the Flatpak SDK:

```sh
./scripts/build-flatpak.sh         # -> ./dist/resilio-tray.flatpak
flatpak --user install -y dist/resilio-tray.flatpak
flatpak run io.github.epoblaguev.resilio-tray
```

One-time prerequisites (user level): `flatpak`, `rsync`, a `flatpak-builder`
binary, and the SDK/Go-extension runtimes — the exact commands are in the
script header. The manifest declares the tray and keyring D-Bus permissions
and the shared network namespace the app needs; see `.agents/implementation.md`
for the details.

## Usage

On first launch the tray menu offers **Login**. The dialog takes the daemon
URL, WebUI username and password, with **Test** (validate against the
daemon), **Save** (log in and open up the menu), and a **Remember on this
device** checkbox (default on) that stores the settings in your system
keyring.

Once logged in, the menu shows:

- **Open GUI** — the Resilio WebUI in your browser
- **Pause Syncing** / **Resume Syncing**
- **Logout** — deletes the saved keyring credentials
- **Close** — quits the app

Live status appears as the icon's hover tooltip; the icon badge shows the
current direction/state.

## Troubleshooting

- **Icon not visible?** Check *System Settings → Panel → System Tray →
  Entries* for a "Resilio Sync" placeholder to enable.
- **Nothing happens at startup?** The app starts hidden by design — look for
  the icon, not a window. Run it from a terminal to see log output.
- **Login fails?** Verify the WebUI is enabled on the daemon and the URL
  includes the port (default `8888`). The dialog's *Test* button reports the
  exact error.

## Development

- **Dev container**: open the folder with VS Code Dev Containers (works with
  podman) — the container provides Go, gopls, and all C/GL headers. Run the
  *app* from the host, not the container (it needs your session's D-Bus and
  display sockets).
- **Badges**: regenerate with `python3 scripts/gen_badges.py` (requires
  Pillow). Badge overlays must match the base icon's dimensions exactly —
  both the generator and the compositor enforce this.
- **Maintainer notes**: implementation details, Resilio API quirks, and the
  roadmap live in [`.agents/`](.agents/) — the agent/maintainer counterpart
  of a project's `.claude/` folder.

## Project layout

```
.
├── main.go                     # tray, login, status polling, icon updates
├── internal/
│   ├── resilio/                # minimal client for the daemon's WebUI API
│   ├── credentials/            # keyring-backed credential storage
│   └── trayicon/               # status badge compositing
├── assets/
│   ├── icon.png                # base tray icon (256x256)
│   └── icon.svg                # icon design source
├── scripts/
│   ├── build.sh                # container build -> ./dist/resilio-tray
│   ├── gen_badges.py           # regenerate status badge overlays
│   └── install.sh              # user install: binary, launcher, optional autostart
├── Containerfile               # fedora:45 + Go + GL/X11 headers
├── .devcontainer/              # VS Code Dev Containers config
└── .agents/                    # maintainer/agent notes (not user docs)
```