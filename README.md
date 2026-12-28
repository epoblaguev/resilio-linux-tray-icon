# stray-test

A minimal KDE system-tray app (the skeleton for a future Resilio Sync status
monitor), built with **Go + Fyne** and developed entirely inside a container —
the host stays clean.

- Tray icon (StatusNotifierItem, works on Plasma's panel on both X11 and
  Wayland). On startup the menu has a single **Login** item.
- **Login** opens a dialog (server URL, username, password) with **Test**,
  **Save** and **Cancel** buttons, plus a **Remember on this device**
  checkbox. *Test* checks the credentials against the daemon; *Save* logs in
  and reveals the rest of the menu; *Cancel* leaves the app in login-only
  mode. With *Remember* checked, the settings are stored in the system
  keyring (Secret Service / KWallet — encrypted, never a plain-text file)
  and the app logs in silently on the next start.
- Once logged in, the menu shows (top to bottom):
  - **Open GUI** — opens the Resilio WebUI in the default browser.
  - **Pause Syncing** / **Resume Syncing** — toggles global pause.
  - **Logout** — deletes the saved keyring credentials and returns to
    login-only mode.
  - **Close** — quits the app.
- The live status — `19.7 MB/s up, 0.0 kB/s down`, like the macOS Resilio
  tray — is shown as the tray icon's **hover tooltip** (with ` (Paused)`
  while syncing is paused, and ` · N files left (P% synced)` when the
  daemon reports queued files). Keeping it out of the menu means the menu
  is static during transfers and never rebuilt, so clicks always register.
- The tray icon carries a small status badge (bottom-right): pause bars
  while paused, a blue ↓ while downloading, a green ↑ while uploading,
  both arrows while transferring in both directions, and a red "!" on
  errors.

The daemon connection uses Resilio's local WebUI API (HTTP Basic auth plus a
session token; see `internal/resilio/client.go`). Nothing is hardcoded: the
server URL defaults to `http://localhost:8888` but is editable in the dialog.

## Layout

```
strata_test/
├── main.go                     # the whole app (tray, login, status polling)
├── internal/resilio/           # minimal client for the local Sync daemon API
├── internal/credentials/       # keyring-backed storage for connection settings
├── go.mod                      # pins fyne.io/fyne/v2 v2.8.5
├── assets/icon.png             # tray/app base icon (256x256; status badges composite over it)
├── Containerfile               # fedora:45 + Go + gcc + GL/X11 headers
├── .devcontainer/              # VS Code / Dev Containers config (uses podman)
└── scripts/
    ├── build.sh                # build in container -> ./dist/stray-test
    ├── install-desktop.sh      # optional: add KDE launcher entry
    └── gen_badges.py           # regenerates the status badge overlays (Pillow)
```

## Build (no toolchain needed on the host)

```sh
./scripts/build.sh        # uses podman (or docker if CONTAINER_RUNTIME=docker)
./dist/stray-test         # run it; the icon appears in the panel
```

First build downloads the Fedora base image and Go modules; subsequent builds
reuse the module/build cache volumes and are fast.

The base image is `fedora:45` to match the host's glibc, so the cgo-linked
binary produced in the container runs directly on the host. Keep them in sync
if the host distro is upgraded.

## Development in the devcontainer

Open this folder with the VS Code **Dev Containers** extension (it works with
podman — set `"dev.containers.dockerPath": "podman"` in VS Code settings if
needed). The container gives you `go`, `gopls`, and all C/GL headers for
debug builds; `go mod download` runs automatically on start.

Note: run the *app* from the host, not the container — passing Wayland/D-Bus
sockets through would be needed for the tray icon and window to reach your
KDE session, and running the host-built binary is simpler and more reliable.

## Optional: KDE launcher entry

```sh
./scripts/install-desktop.sh
```

Writes `~/.local/share/applications/stray-test.desktop` pointing at the
built binary and its icon.

## Tray-icon troubleshooting

- Plasma registers tray icons via the SNI D-Bus protocol; if the icon doesn't
  appear, check *System Settings → Panel → System Tray → Entries* for a
  "Stray Test" placeholder to configure.
- The app starts **hidden** by design — the tray icon is the entry point.
- If you change `assets/icon.png`'s size, update `SIZE` (and the badge
  geometry) in `scripts/gen_badges.py` and re-run it — the badge overlays
  must match the base icon's dimensions exactly; the app errors loudly on a
  mismatch instead of drawing a mispositioned badge.

## Next steps

1. ~~Poll the Resilio Sync daemon's local API and show up/down speeds~~ — done
   (login dialog + live status in the tray icon tooltip).
2. ~~Map sync state → icon color~~ — done (status badges composited over the
   base icon: paused / down / up / both / error).
3. Show per-folder status (and recent history) in the tray menu and/or the
   window, like the macOS app and the GNOME indicator do.
4. ~~Decide how to persist credentials between runs~~ — done (system
   keyring via Secret Service; "Logout" deletes the stored item).