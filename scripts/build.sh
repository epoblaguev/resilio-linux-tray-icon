#!/usr/bin/env bash
# Build resilio-tray inside the container image; binary lands in ./dist on the host.
# The host itself never needs Go, gcc, or any -devel packages.
set -euo pipefail

cd "$(dirname "$0")/.."

RUNTIME="${CONTAINER_RUNTIME:-podman}"
if ! command -v "$RUNTIME" >/dev/null 2>&1; then
    RUNTIME=docker
fi
if ! command -v "$RUNTIME" >/dev/null 2>&1; then
    echo "error: neither podman nor docker found" >&2
    exit 1
fi

IMAGE="${IMAGE:-resilio-tray-builder}"
PROJECT="$(pwd)"

echo "==> Building image $IMAGE (first run downloads Fedora + Go modules, takes a while)"
"$RUNTIME" build -t "$IMAGE" -f Containerfile .

echo "==> Building binary"
mkdir -p dist
# Named volumes keep the Go module/build cache between runs so rebuilds are fast.
"$RUNTIME" run --rm \
    -v "$PROJECT":/src:Z \
    -v resilio-tray-gomod:/go/pkg/mod \
    -v resilio-tray-gocache:/root/.cache/go-build \
    -e GOFLAGS=-buildvcs=false \
    "$IMAGE"

echo "==> Done: $PROJECT/dist/resilio-tray"
echo "    Run it with: ./dist/resilio-tray"