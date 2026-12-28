# Roadmap / known gaps

Ordered roughly by user value. Update this list as items ship.

1. **Per-folder status and history.** The daemon already reports per-folder
   stats (`getsyncfolders`); the tooltip only aggregates. Options: an
   on-demand small window listing folders with progress bars, or a longer
   tooltip. Reference apps: the macOS Resilio tray and the GNOME indicator.
2. **Error detail in the tooltip.** The Error badge exists, but the tooltip
   doesn't distinguish auth failure from daemon-unreachable. Surface the
   actual error string (the client already returns it).
3. **LICENSE file.** The repo has none; add one (MIT is the norm for this
   kind of tool) before promoting the repo beyond personal use.
4. **Re-test connection on URL change.** The login dialog's *Test* button
   validates credentials, but changing the daemon URL requires re-login;
   consider invalidating the client and re-authing in place.
5. **Release binary + install script.** For public distribution: a GitHub
   release with a prebuilt binary (build in an older-base container for
   glibc compatibility) plus a download-and-run `install.sh`. COPR (.spec)
   and an AUR PKGBUILD only if users ask.

## Explicitly not planned (decided against)

- **Runtime SVG rasterization** — badges/icons are pre-rendered PNGs; the
  oksvg/rasterx approach was removed (see `implementation.md`).
- **Multi-size tray pixmaps** — not possible through `fyne.io/systray`
  (single pixmap); 256x256 downscales cleanly on current panels.
- **Plaintext/JSON credential fallback** — keyring or memory-only, always.
- **Status line in the tray menu** — removed deliberately; the menu stays
  static so clicks always register (see `implementation.md`).