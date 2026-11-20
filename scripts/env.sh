# Sourced by build scripts. Gio needs a few X11 development headers; if they
# are missing and we can't install them (no root), fetch the .deb packages
# into a private sysroot instead. Works on Debian/Ubuntu build machines.
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export GOTOOLCHAIN="${GOTOOLCHAIN:-go1.27.4}"
export CGO_ENABLED=1

if ! pkg-config --exists xkbcommon-x11 x11-xcb 2>/dev/null; then
  if ! command -v apt-get >/dev/null || ! command -v dpkg-deb >/dev/null; then
    echo "» Missing development headers. Install the packages listed in the README for your distro." >&2
    return 1 2>/dev/null || exit 1
  fi
  # Debian multiarch directory for this machine (x86_64-linux-gnu, aarch64-linux-gnu, ...).
  TRIPLET="$(dpkg-architecture -qDEB_HOST_MULTIARCH 2>/dev/null || gcc -dumpmachine)"
  CACHE="${XDG_CACHE_HOME:-$HOME/.cache}/linux-centre-build"  # no spaces: CGO flags are split on whitespace
  SR="$CACHE/sysroot"
  if [ ! -f "$SR/.ok" ]; then
    echo "» Fetching missing X11 headers into $SR"
    mkdir -p "$CACHE/debs" "$SR"
    (cd "$CACHE/debs" && apt-get download libxkbcommon-x11-dev libx11-xcb-dev libxcb-xkb-dev >/dev/null)
    for d in "$CACHE"/debs/*.deb; do dpkg-deb -x "$d" "$SR"; done
    for l in "$SR"/usr/lib/$TRIPLET/*.so; do
      t="$(readlink "$l")"; ln -sf "/usr/lib/$TRIPLET/$(basename "$t")" "$l"
    done
    touch "$SR/.ok"
  fi
  export PKG_CONFIG_PATH="$SR/usr/lib/$TRIPLET/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
  export CGO_CFLAGS="-I$SR/usr/include ${CGO_CFLAGS:--O2}"
  export CGO_LDFLAGS="-L$SR/usr/lib/$TRIPLET ${CGO_LDFLAGS:-}"
fi
# Vulkan headers are rarely installed and OpenGL ES is plenty for this UI.
GOTAGS="novulkan"
