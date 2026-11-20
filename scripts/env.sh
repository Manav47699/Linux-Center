# Sourced by build scripts. Gio needs a few X11 development headers; if they
# are missing and we can't install them (no root), fetch the .deb packages
# into a private sysroot instead. Works on Debian/Ubuntu build machines.
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export GOTOOLCHAIN="${GOTOOLCHAIN:-go1.24.9}"
export CGO_ENABLED=1

if ! pkg-config --exists xkbcommon-x11 x11-xcb 2>/dev/null; then
  CACHE="${XDG_CACHE_HOME:-$HOME/.cache}/linux-centre-build"  # no spaces: CGO flags are split on whitespace
  SR="$CACHE/sysroot"
  if [ ! -f "$SR/.ok" ]; then
    echo "» Fetching missing X11 headers into $SR"
    mkdir -p "$CACHE/debs" "$SR"
    (cd "$CACHE/debs" && apt-get download libxkbcommon-x11-dev libx11-xcb-dev libxcb-xkb-dev >/dev/null)
    for d in "$CACHE"/debs/*.deb; do dpkg-deb -x "$d" "$SR"; done
    for l in "$SR"/usr/lib/x86_64-linux-gnu/*.so; do
      t="$(readlink "$l")"; ln -sf "/usr/lib/x86_64-linux-gnu/$(basename "$t")" "$l"
    done
    touch "$SR/.ok"
  fi
  export PKG_CONFIG_PATH="$SR/usr/lib/x86_64-linux-gnu/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
  export CGO_CFLAGS="-I$SR/usr/include ${CGO_CFLAGS:--O2}"
  export CGO_LDFLAGS="-L$SR/usr/lib/x86_64-linux-gnu ${CGO_LDFLAGS:-}"
fi
# Vulkan headers are rarely installed and OpenGL ES is plenty for this UI.
GOTAGS="novulkan"
