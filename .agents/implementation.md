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
| `scripts/gen_badges.py` | regenerates badge overlays (Pillow) |
| `scripts/install.sh` | user install: binary → ~/.local/bin, launcher entry, optional autostart |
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

## Status semantics

- `paused` = daemon global pause (`sources` non-empty), independent of folder
  state.
- Badge direction chosen from per-folder `up_speed`/`down_speed` sums:
  >0 down ⇒ Download, >0 up ⇒ Upload, both ⇒ Both; fetch/auth failure ⇒
  Error; logged out or nothing moving ⇒ Idle.
- Tooltip format: `<up> up, <down> down` + ` (Paused)` +
  ` · N files left (P% synced)` (last part omitted when the daemon reports no
  queue).