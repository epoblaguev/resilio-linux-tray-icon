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
6. **Flatpak / Flathub distribution.** The bundle builds and runs (see
   `implementation.md` for the sandbox findings). Still missing for a
   Flathub submission: an AppStream metainfo file and the submission PR to
   the flathub repo. Autostart can't be managed from inside the sandbox —
   Flatpak users add a `~/.config/autostart` entry manually.
7. **Cleaner SNI bus name under Flatpak.** systray owns
   `org.kde.StatusNotifierItem-<sandbox-pid>-1`, which forces the broad
   `--own-name=org.kde.*` grant — and two Flatpak tray apps using this
   library can collide on the same namespaced pid (often 2). Modern
   toolkits (Electron 45+, Qt6) register under their unique connection
   name (`:1.xx`) instead; patching or vendoring systray to do the same
   would drop the broad grant.
8. **Single-instance guard.** A second launch (e.g. from the start menu
   while one is already running) starts a second tray icon, and the two
   collide on `org.kde.StatusNotifierItem-2-1` (the sandbox pid is usually
   2 for every Flatpak app). Check for an existing instance at startup
   (well-known name or lock) and make the second launch a no-op.

## Explicitly not planned (decided against)

- **Runtime SVG rasterization** — badges/icons are pre-rendered PNGs; the
  oksvg/rasterx approach was removed (see `implementation.md`).
- **Multi-size tray pixmaps** — not possible through `fyne.io/systray`
  (single pixmap); 256x256 downscales cleanly on current panels.
- **Plaintext/JSON credential fallback** — keyring or memory-only, always.
- **Status line in the tray menu** — removed deliberately; the menu stays
  static so clicks always register (see `implementation.md`).