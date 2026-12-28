# Implementation notes

Maintainer-facing context for `resilio-tray`. User-facing docs: top-level
`README.md`. Roadmap: `next-steps.md`.

## What this is

A Linux system-tray app (Go + Fyne) that monitors a local Resilio Sync daemon
over its WebUI API: live upload/download speeds, files-left progress, global
pause/resume, all surfaced through the tray icon (badge + tooltip) and a
static menu. Credentials live in the system keyring.

## Layout

| Path | Role |
|---|---|
| `main.go` | tray, login dialog, poll loop, icon/tooltip/menu updates |
| `internal/resilio` | daemon API client (auth, session token, actions) |
| `internal/credentials` | keyring storage + legacy-service migration |
| `internal/trayicon` | badge compositing over the base icon |
| `scripts/build.sh` | container build → `dist/resilio-tray` |
| `scripts/build-flatpak.sh` | Flatpak bundle → `dist/resilio-tray.flatpak` |
| `scripts/gen_badges.py` | regenerates badge overlays (Pillow) |
| `scripts/install.sh` | user install: binary → ~/.local/bin, launcher entry, optional autostart |
| `io.github.epoblaguev.resilio-tray.yml` | Flatpak manifest (Flathub convention: repo root) |
| `packaging/resilio-tray.desktop` | desktop entry bundled into the Flatpak |
| `assets/icon.png` | base icon, 256x256 — source of truth, embedded |
| `assets/icon.svg` | design source for the icon (not embedded) |

## Resilio daemon API (verified against a live daemon)

- WebUI base URL, default `http://localhost:8888`. Auth: HTTP Basic on
  `/gui/` requests; a session token is obtained from `GET /gui/token.html`
  (trim whitespace; URL-escape when embedding in query strings).
- Actions: `GET /gui/?token=<t>&action=<name>[&k=v...]`.
- **Pause state**: `action=pause` returns
  `{"status":200,"value":{"allowed":true,"sources":[1]}}` — **paused iff
  `value.sources` is non-empty**. There is no boolean field; do not look for
  `value.paused`/`value.state`. Toggle with
  `action=setpause&allowed=true&value=true|false`.
- **Folder stats**: `action=getsyncfolders&discovery=1` → per folder:
  `local_files`, `local_size`, `size`, `queue_download_files`,
  `queue_upload_files`, `up_speed`, `down_speed`, … There is **no
  `total_files` field** (a previous version read it and showed nothing).
  Percentage = `local_files / (local_files + queue_download_files +
  queue_upload_files)`, aggregated across folders.
- `resilio.Client`: `actionURL()` returns the **path only**; `get()` prepends
  the base URL exactly once (a doubled-URL bug once made everything look
  unreachable). `doAction()` centralizes session handling: logs in if needed
  and retries once on 400/401.

## Fyne / systray / Plasma quirks

- `SetSystemTrayMenu` tears the D-Bus menu down and re-adds **every** item —
  expensive, and it races with an open popup, swallowing clicks. Mitigations,
  all in `main.go`:
  1. the menu is **static** — live status lives in the tooltip, so it is only
     rebuilt on real state changes (login/logout/pause toggle);
  2. `refreshMenu()` skips no-op rebuilds via a content signature (`menuSig`);
  3. poll loops use a generation counter (`pollGen`) so re-login cannot spawn
     duplicate pollers.
- Fyne exposes no tooltip API. Use the `fyne.io/systray` package-level
  singleton directly (`systray.SetTooltip`) — it is the same singleton Fyne's
  driver uses in-process, and setting the tooltip is a cheap D-Bus property
  update that never touches the menu.
- StatusNotifierItem `IconPixmap` carries a **single** pixmap (systray's
  `convertToPixels` converts one image); the panel scales it. True multi-size
  would require bypassing systray with raw SNI D-Bus — not done.
- Only re-set the tray icon when the state actually changes
  (`updateTrayIcon` no-ops on identical state); `SetSystemTrayIcon` emits
  `NewIconSignal`, which Plasma picks up live.
- On the reference Plasma setup the SNI bus name is
  `org.kde.StatusNotifierItem-<pid>-1` (note: `org.kde`, not
  `org.freedesktop`); `kded6` owns the watcher, `plasmashell` the host.
  Inspect live state with:
  `busctl --user get-property org.kde.StatusNotifierItem-<pid>-1 /StatusNotifierItem org.kde.StatusNotifierItem ToolTip`

## Icon / badge contract

- Base icon: `assets/icon.png`, **256x256**, embedded as a pre-rendered PNG.
  `assets/icon.svg` is kept as the design source only — there is **no runtime
  SVG rasterization** (an oksvg/rasterx iteration was deliberately removed in
  favor of pre-rendering; do not reintroduce it).
- Badges: `internal/trayicon/badges/*.png` — full-canvas 256x256 transparent
  overlays, circle positioned bottom-right by the generator, composited with
  a plain alpha-over draw at (0,0).
- **Invariant: badge and base icon dimensions must match exactly.**
  Enforced at both ends: `trayicon.Compose` errors on mismatch (caller logs
  and keeps the previous icon), and `scripts/gen_badges.py` refuses to run
  when its `SIZE` constant differs from `assets/icon.png`.
- Changing the icon size ⇒ update `SIZE` + geometry in `gen_badges.py`,
  regenerate badges, rebuild.
- States: `Idle` (no badge), `Paused`, `Download`, `Upload`, `Both`, `Error`.

## Credentials

- System keyring via `zalando/go-keyring` (Secret Service API over D-Bus;
  `ksecretd` on the reference machine). Service `resilio-tray`, account
  `resilio`, value = JSON blob `{URL, Username, Password}`.
- Legacy migration: items stored under the pre-rename service `stray-test`
  are re-saved under the new service and deleted on first `Load()`.
- Never falls back to a plaintext file. If the keyring is unavailable
  (locked/headless), the app runs memory-only and says so in the log.
- Login dialog has a "Remember on this device" checkbox (default on); Save
  persists after a successful login. "Logout" deletes the keyring item.

## Build & deploy workflow (host has no Go toolchain)

- Quick verify:
  `podman run --rm -v "$PWD":/src:Z -w /src resilio-tray-builder sh -c 'go build ./... && go vet ./...'`
  (or any image with Go; the module cache makes repeat runs fast).
- Full build: `scripts/build.sh` — builds the `resilio-tray-builder` image
  (fedora:45 + Go + gcc + GL/X11/Wayland headers), named volumes cache
  `go mod` and build cache, outputs `dist/resilio-tray`.
- The binary is cgo-linked (Fyne/GLFW) against fedora:45 — the same glibc as
  the host distro — so it runs on the host unchanged. Keep the base image in
  sync if the host distro is upgraded.
- **Run from the host inside the Plasma session.** Launching from a plain
  shell fails (no `DISPLAY`/`DBUS_SESSION_BUS_ADDRESS`/…). Borrow the session
  environment from plasmashell:

  ```sh
  PLASMA_PID=$(pgrep -x plasmashell | head -1)
  env -i $(tr '\0' '\n' < /proc/$PLASMA_PID/environ \
      | grep -E '^(DISPLAY|WAYLAND_DISPLAY|XDG_RUNTIME_DIR|XDG_SESSION_TYPE|DBUS_SESSION_BUS_ADDRESS|XDG_CURRENT_DESKTOP|HOME|USER|PATH|XDG_DATA_DIRS|XDG_CONFIG_DIRS)=' \
      | tr '\n' ' ') ./dist/resilio-tray &
  ```

- The app starts **hidden**; the tray icon is the only UI. Logs go to stderr
  (redirect to a file when launching detached).

## Flatpak

- Manifest: `io.github.epoblaguev.resilio-tray.yml` at the repo root
  (Flathub convention). Runtime `org.freedesktop.Platform//26.08`, SDK
  `org.freedesktop.Sdk//26.08` + `sdk-extensions:
  org.freedesktop.Sdk.Extension.golang` (Go 1.27).
- **No filesystem permissions are needed at all** — the app is fully
  self-contained.
- **Network is namespaced**: Flatpak puts apps in a private network
  namespace (loopback only — the localhost daemon is unreachable), so
  `--share=network` is required. Observed live as `dial tcp [::1]:8888:
  connect: connection refused` while the daemon was running fine on the
  host. Tradeoff: the app gets full network access; Flatpak has no
  "localhost-only" permission.
- **D-Bus is proxied and filtered**: Flatpak apps do not get the raw
  session bus; each app talks to a per-app `xdg-dbus-proxy` whose default
  policy only allows the app's own name plus portals. The tray handshake
  and the keyring need explicit `finish-args` — without them the icon
  silently never appears and `keyring.Get` fails (both were observed live
  during the first Flatpak test):
  - `--talk-name=org.kde.StatusNotifierWatcher` — register with the
    watcher (the systray library hardcodes the org.kde name; on this KDE
    system kded6 owns it).
  - `--own-name=org.kde.*` — the watcher must be able to reach the
    item's bus name; without ownership the proxy refuses and the icon
    never shows (bugs.kde.org#427625, egoist/mygo#4631). The name is
    `org.kde.StatusNotifierItem-<pid>-1` with a **namespaced** pid, so it
    can't be granted exactly, and flatpak rejects partial globs
    (`StatusNotifierItem-*` → "Invalid dbus name"); a whole-element
    wildcard is accepted and is what other tray-app Flatpaks use
    (flatpark.org/docs/packagers/solutions/desktop-integration). Tradeoff:
    the app may own any `org.kde.*` name. A cleaner future fix: patch
    systray to register under the unique connection name (`:1.xx`) like
    Electron 45+/Qt6 do — then only the watcher grant is needed.
  - `--talk-name=org.freedesktop.secrets` — Secret Service (KWallet) for
    stored credentials.
  Portals (e.g. the OpenURI browser launch) work with the default policy.
- **Browser launch**: the runtime's xdg-open (v1.0.6) cannot find host
  browsers inside the sandbox, so `openBrowser()` detects `FLATPAK_ID` and
  calls the OpenURI portal over the session bus (godbus) instead, falling
  back to xdg-open on portal failure.
  The portal keys its request object by `handle_token`, so the token must
  be **unique per request**: with a fixed token, later calls hit the stale
  request — they succeed (no error!) but no browser opens. Observed live:
  the first click opened the WebUI, every subsequent click was silently
  dropped. The token is now `resilio_tray_open_browser_<UnixNano>`.
- **Build**: `scripts/build-flatpak.sh` — stages sources into
  `build/flatpak-src` (rsync, excluding `.git`/`dist`/`build`), vendors Go
  modules via podman (flatpak-builder's module sandbox has **no network**),
  builds with the host flatpak-builder into `build/repo`, then
  `flatpak build-bundle` → `dist/resilio-tray.flatpak`.
- **Build sandbox quirks (learned the hard way)**:
  - flatpak-builder does not put sdk-extension bins on PATH — build commands
    must use `PATH=/usr/lib/sdk/golang/bin:$PATH go build …`.
  - The `org.flatpak.Builder` flatpak (branch `stable`) was tried first;
    its sandboxed libflatpak reported `Unable to find sdk org.freedesktop.Sdk
    version 26.08` even though the user-installed Sdk was visible inside the
    sandbox. Fix: a real flatpak-builder binary. It is not in the host PATH;
    it was extracted from the fedora:45 container (same glibc/libs as the
    host, `ldd` clean) to `~/.local/bin/flatpak-builder`. With root,
    `dnf install flatpak-builder` is the clean route.
  - flatpak-builder's state dir (`.flatpak-builder/` at the repo root)
    caches module builds across runs. A stale cache once served an old
    binary while the new `finish-args` were applied — the portal fix was
    silently absent (symptom: new permissions active, old code behavior).
    `build-flatpak.sh` now wipes it on every run.
- One-time setup (user level): add the flathub remote + install
  `org.freedesktop.Sdk//26.08` and `org.freedesktop.Sdk.Extension.golang//26.08`
  (exact commands in the build script header).
- Install/run: `flatpak --user install dist/resilio-tray.flatpak`, then
  `flatpak run io.github.epoblaguev.resilio-tray`.
- **Autostart for Flatpak installs** cannot be managed from inside the app
  (sandboxed config dir); users add a `Exec=flatpak run <app-id>` entry in
  `~/.config/autostart/` or use the DE's autostart UI. `install.sh
  --autostart` applies to non-Flatpak installs only.
- AppStream metainfo is **not** bundled yet — required for a Flathub
  submission, not for local/bundle installs.

## Status semantics

- `paused` = daemon global pause (`sources` non-empty), independent of folder
  state.
- Badge direction chosen from per-folder `up_speed`/`down_speed` sums:
  >0 down ⇒ Download, >0 up ⇒ Upload, both ⇒ Both; fetch/auth failure ⇒
  Error; logged out or nothing moving ⇒ Idle.
- Tooltip format: `<up> up, <down> down` + ` (Paused)` +
  ` · N files left (P% synced)` (last part omitted when the daemon reports no
  queue).