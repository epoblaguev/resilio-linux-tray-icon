# Build image for resilio-tray (Go + Fyne).
#
# Base matches the host (Fedora 45) so the cgo-linked binary produced here
# runs unchanged on the host: same glibc, same GL/X11 ABI.
FROM fedora:45

# Fyne needs cgo (gcc) plus GL/X11 development headers.
# The Wayland headers are needed because Fyne 2.8's GLFW backend compiles
# the wl_* sources on Linux even when running under XWayland.
RUN dnf -y install \
        golang \
        gcc \
        git \
        ca-certificates \
        mesa-libGL-devel \
        mesa-libEGL-devel \
        libXcursor-devel \
        libXrandr-devel \
        libXinerama-devel \
        libXi-devel \
        libXxf86vm-devel \
        wayland-devel \
        libxkbcommon-devel \
    && dnf clean all

WORKDIR /src

# Default command builds the app into /src/dist (mount the project at /src).
CMD ["sh", "-c", "go mod tidy && go build -trimpath -o dist/resilio-tray ."]