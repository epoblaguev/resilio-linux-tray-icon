#!/usr/bin/env bash
# Build resilio-tray as a Flatpak bundle: dist/resilio-tray.flatpak
#
# Requirements (all user-level, one-time):
#   - flatpak 1.18+ with a "flathub" remote
#   - org.freedesktop.Sdk//26.08
#   - org.freedesktop.Sdk.Extension.golang//26.08
#   - flatpak-builder on the host (dnf install flatpak-builder, or extract
#     the binary from the build container — see .agents/implementation.md;
#     the org.flatpak.Builder flatpak was tried first, but its sandboxed
#     libflatpak could not resolve the user-installed Sdk)
# Install the flatpak parts with:
#   flatpak --user remote-add --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo
#   flatpak --user install -y flathub org.freedesktop.Sdk//26.08 \
#       org.freedesktop.Sdk.Extension.golang//26.08
#
# flatpak-builder's module build sandbox has no network, so the Go modules
# are vendored first (done in the podman container, keeping the host clean).
set -euo pipefail
cd "$(dirname "$0")/.."

APP_ID=io.github.epoblaguev.resilio-tray
STAGE=build/flatpak-src
BUILD_DIR=build/flatpak-build
REPO_DIR=build/repo

command -v flatpak >/dev/null 2>&1 || { echo "error: flatpak not found" >&2; exit 1; }
command -v rsync >/dev/null 2>&1 || { echo "error: rsync not found" >&2; exit 1; }
# Prefer a real flatpak-builder; ~/.local/bin is checked explicitly since
# that is where the container-extracted binary may live.
FB="$(command -v flatpak-builder || true)"
[ -z "$FB" ] && [ -x "$HOME/.local/bin/flatpak-builder" ] && FB="$HOME/.local/bin/flatpak-builder"
if [ -z "$FB" ]; then
    echo "error: flatpak-builder not found" >&2
    echo "  install it (dnf install flatpak-builder) or see the script header" >&2
    exit 1
fi

# Wipe build outputs AND flatpak-builder's state dir. The state dir caches
# module builds; a stale cache once served an old binary while the new
# finish-args were applied (portal fix silently absent). Correctness over
# a few saved seconds of rebuild.
rm -rf build .flatpak-builder
mkdir -p "$STAGE"

# Stage sources: exclude VCS history and build outputs.
rsync -a \
    --exclude .git --exclude dist --exclude build \
    --exclude .flatpak-build \
    ./ "$STAGE/"

# Vendor Go modules so the (network-less) flatpak-builder sandbox can build.
# Same cache volumes as build.sh, so repeat runs don't re-download modules.
podman run --rm \
    -v "$PWD/$STAGE":/src:Z \
    -v resilio-tray-gomod:/go/pkg/mod \
    -v resilio-tray-gocache:/root/.cache/go-build \
    -w /src resilio-tray-builder \
    sh -c 'go mod vendor'

# Build into a local repo, then bundle.
"$FB" --user --force-clean --repo="$REPO_DIR" \
    "$BUILD_DIR" "$STAGE/$APP_ID.yml"

mkdir -p dist

# Optional GPG signing of the bundle. Set GPG_KEY_ID to a GPG secret-key ID or
# fingerprint to sign; leave it unset for an unsigned bundle. Unsigned bundles
# still install locally (flatpak skips GPG verification for files you install
# explicitly), but signing is required to publish to a remote such as Flathub
# and lets users check the bundle's provenance.
#
# One-time key setup if you don't have a GPG key yet:
#   gpg --full-generate-key                      # pick a signing-capable key
#   gpg --list-secret-keys --keyid-format=long   # note the key ID (e.g. ABCD1234...)
#   export GPG_KEY_ID=ABCD1234...
# then re-run this script. To let others verify, share your public key:
#   gpg --armor --export "$GPG_KEY_ID" > resilio-tray.pubkey.asc
if [ -n "${GPG_KEY_ID:-}" ]; then
    echo "==> Signing bundle with GPG key ${GPG_KEY_ID}"
    flatpak build-bundle --gpg-sign="$GPG_KEY_ID" "$REPO_DIR" "dist/resilio-tray.flatpak" "$APP_ID"
else
    flatpak build-bundle "$REPO_DIR" "dist/resilio-tray.flatpak" "$APP_ID"
fi

echo "==> Done: $PWD/dist/resilio-tray.flatpak"
echo "    Install: flatpak --user install dist/resilio-tray.flatpak"
echo "    Run:     flatpak run $APP_ID"