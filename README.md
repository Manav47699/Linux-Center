# Linux Centre

An all-in-one settings and control app for Linux, for people who'd rather click
than type commands. It's one file: download it, put it anywhere, double-click it.

## Using it

1. Share **`dist/LinuxCentre.tar.gz`** (5 MB). Use the archive rather than the bare
   file, because Dropbox, Google Drive and browsers strip the "executable" permission
   from single files. The archive keeps it.
2. The person receiving it double-clicks the archive, extracts `LinuxCentre`
   anywhere (Desktop, Documents, a USB stick), and double-clicks it.
3. On first launch the app offers **Add to app menu**. That adds a launcher with an
   icon to their app grid and dock. Nothing is installed system-wide. If they move
   the file later, the launcher fixes itself the next time it's opened.

If double-clicking the file does nothing: right-click → **Properties** → turn on
**Executable as Program** (or **Allow executing file as program**), or right-click →
**Run as a Program**.

Settings that need administrator rights (fan control, charge limit, package cleanup,
updates, uninstalling system apps) open the normal password prompt **once**. After
that they stay unlocked until the app is closed.

## What it controls

| Section | What you can do |
|---|---|
| Overview | Live CPU, memory, storage, battery and temperature; quick toggles (Wi-Fi, Bluetooth, airplane, dark style, night light, do not disturb, power mode); lock, sleep, restart, shut down |
| Wi-Fi & network | Turn Wi-Fi on or off, scan, connect with a password, disconnect or forget networks, airplane mode, IP/DNS details, wired status, Wi-Fi hotspot |
| Bluetooth | Power, search, pair, connect, disconnect, forget; device battery levels |
| Display | Brightness, night light (schedule and warmth), connected screens |
| Sound | Output and microphone volume, mute, choose devices, alert sounds, over-amplification |
| Battery & power | Battery health and charge cycles, **charge limit** (kept after a reboot), power modes, CPU governor, turbo boost, screen-off and sleep timers, restart into BIOS/UEFI |
| Fans & temperature | Every sensor (CPU, cores, NVMe, GPU, Wi-Fi, motherboard), fan RPM, **manual fan speed** on hardware that allows it, ThinkPad fan levels, NVIDIA GPUs |
| Mouse & keyboard | Pointer and touchpad speed, tap to click, natural scrolling, left-handed mode, key repeat |
| Storage | Drives with mount and eject; an Android-style breakdown of your files (apps, images, videos, cache…); one-click cleanup (Trash, app cache, package cache, unused packages, old logs, old Snap versions, unused Flatpak runtimes, crash reports); largest folders and files; browse any folder and delete from inside the app (to Trash or permanently) |
| Apps | Every installed app with its icon, source (system, Flatpak, Snap, AppImage), size; open, uninstall (shows what else would be removed first), start at login |
| Default apps | Browser, email, files, music, videos, photos, PDF, text |
| Startup apps | Turn startup entries on or off, add or remove them |
| Appearance | Light or dark, accent colour, wallpaper gallery, text size, animations, hot corner, dock position, size and auto-hide |
| Privacy & notifications | Do not disturb, lock-screen notifications, auto lock, location, camera and microphone access, recent files, automatic Trash cleanup |
| Accessibility | Large text, pointer size, high contrast, reduced motion, zoom, screen reader, on-screen keyboard, sticky and bounce keys |
| Date & time | Time zone search, automatic time, manual time, 12/24-hour clock, seconds, weekday |
| Task manager | Live process list with CPU and memory, search, sort, end task or force stop |
| Services | systemd system and user services: start, stop, restart, enable at boot; failed services |
| Updates | Check and install updates for APT, DNF, Pacman, Zypper, Flatpak and Snap, with live progress and a restart prompt |
| About | Hardware and software summary, copy details, rename the computer |

Anything a desktop doesn't support is hidden rather than shown as a switch that does
nothing.

## Compatibility

- 64-bit x86 PCs running any distro from about 2021 onward (glibc 2.34+): Ubuntu
  22.04+, Debian 12+, Fedora 35+, Linux Mint 21+, Pop!_OS, Zorin, elementary, Arch,
  Manjaro, openSUSE Tumbleweed and others.
- Wayland and X11. On Wayland the app draws its own title bar; on X11 the window
  manager draws it.
- Desktop settings (appearance, mouse, night light, privacy…) work on GNOME, Ubuntu,
  Budgie, Cinnamon and other GNOME-based desktops. Hardware, storage, apps, network,
  Bluetooth, sound, power, services, processes and updates work on every desktop,
  including KDE.
- It relies on the standard tools every mainstream distro already ships:
  NetworkManager, BlueZ, PipeWire or PulseAudio, systemd, polkit and udisks.

Resolution and multi-monitor layout use compositor-specific protocols, so the Display
page links to the desktop's own panel for those.

## Build and run from source

`dist/` is not in the repository. After cloning, build the app yourself with the
steps below. Run every command in a terminal.

### 1. Install the prerequisites (once)

You need Go 1.21 or newer (the build script downloads the exact Go version it needs),
a C compiler, `pkg-config`, and the X11/Wayland/OpenGL development headers.

Debian, Ubuntu, Linux Mint, Pop!_OS:

```sh
sudo apt install golang-go gcc pkg-config git \
  libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev \
  libgles2-mesa-dev libegl1-mesa-dev libxcursor-dev libxfixes-dev
```

Fedora:

```sh
sudo dnf install golang gcc pkgconf-pkg-config git \
  wayland-devel libX11-devel libxkbcommon-x11-devel \
  mesa-libGLES-devel mesa-libEGL-devel libXcursor-devel libXfixes-devel
```

Arch, Manjaro:

```sh
sudo pacman -S --needed go gcc pkgconf git wayland libx11 libxkbcommon-x11 \
  mesa libxcursor libxfixes
```

On Debian or Ubuntu without root, you can skip the header packages:
`scripts/build.sh` then downloads them into `~/.cache/linux-centre-build`.

### 2. Get the code

```sh
git clone <this-repo-url> linux-centre
cd linux-centre
```

### 3. Build

Run this from the **repository root** (the folder that contains `go.mod`):

```sh
./scripts/build.sh
```

It creates:

- `dist/LinuxCentre`: the app, a single self-contained executable
- `dist/LinuxCentre.tar.gz`: the same file in an archive, for sharing

If you get `Permission denied`, run `chmod +x scripts/*.sh` first, or use
`bash scripts/build.sh`.

### 4. Run

From the repository root:

```sh
./dist/LinuxCentre
```

You can also double-click `dist/LinuxCentre` in your file manager. To add it to the
app menu, accept the prompt on first launch or run `./dist/LinuxCentre --install`.

### Quick run while developing

To run without producing `dist/`, use this from the repository root:

```sh
source scripts/env.sh
go run -tags "$GOTAGS" .
```

Run the tests with:

```sh
go test ./internal/...
```

### Developer flags

```sh
dist/LinuxCentre --snapshot ./shots [light|dark] [page]   # render pages to PNG off-screen
dist/LinuxCentre --install | --uninstall                  # add/remove the app-menu entry
go run ./cmd/probe [dir]                                  # print what the backend detects
```

## Project layout

```
main.go, app.go        window, custom title bar, sidebar, navigation, search
page_*.go              one file per settings page
pages_common.go        bindings between controls and desktop settings, grids, stat cards
internal/ui            theme (Inter font, light and dark palettes) and widgets
internal/sys           the machine: /proc, /sys, nmcli, bluetoothctl, wpctl, systemctl, …
                       exec.go holds the one-time-password root helper
assets/icon.svg        app icon (rasterised by cmd/mkicon at build time)
```

Built with [Gio](https://gioui.org): GPU-rendered, native Wayland and X11, no GTK or
Qt dependency. Inter is licensed under the SIL Open Font License (see
`internal/ui/fonts/OFL.txt`).
