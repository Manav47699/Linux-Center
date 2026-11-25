<div align="center">

<img src="assets/icon.png" width="96" alt="Linux Centre icon">

# Linux Centre

**One app for all the settings you'd normally need five apps and a terminal for.**

![Linux](https://img.shields.io/badge/Linux-any%20distro-1793D1?logo=linux&logoColor=white)
![Wayland and X11](https://img.shields.io/badge/Wayland%20%26%20X11-supported-4c6ef5)
![Go](https://img.shields.io/badge/built%20with-Go%20%2B%20Gio-00ADD8?logo=go&logoColor=white)
![Size](https://img.shields.io/badge/download-~5%20MB-success)

<img src="docs/screenshots/overview-light.png" width="860" alt="Linux Centre overview page">

</div>

---

## Why I made this

When I switched to Linux, the thing that annoyed me most wasn't the terminal. It
was that every small job lived in a different place. Battery health in one app,
fans and temperatures in another (or nowhere), startup apps in a third, and "free
up space" turned into a Google search that ended in `sudo apt autoremove`.

So I started building the settings app I wished I'd had on day one: one window,
plain words, and nothing that asks you to copy and paste commands. It turned into a
much bigger learning project than I expected. I ended up reading a lot about
`/sys`, polkit, D-Bus, NetworkManager and how every distro does things slightly
differently. I've written some of what I learned further down.

It's still a personal project, so expect rough edges. If something breaks on your
machine, please open an issue and tell me your distro and desktop. That really
helps.

## What it can do

| | |
|---|---|
| 🏠 **Overview** | Live CPU, memory, storage, battery and temperature, plus quick toggles: Wi-Fi, Bluetooth, airplane mode, dark style, night light, do not disturb, **keep awake** and power mode |
| 📶 **Wi-Fi & network** | Scan, connect, forget networks, IP/DNS details, wired status, a one-click **Wi-Fi hotspot**, **metered connections**, **Wake-on-LAN** and **VPN import** (WireGuard `.conf`, OpenVPN `.ovpn`) *(new)* |
| 🔵 **Bluetooth** | Pair, connect and forget devices, and see their battery levels |
| 🛡️ **Firewall** | Turn ufw or firewalld on or off, see what's allowed in, open a port or a common app (SSH, KDE Connect) in one click |
| 🖥️ **Display & sound** | Brightness, night light, **resolution, refresh rate, scaling and arrangement** with a 15-second "keep these settings?" safety net (GNOME, KDE, wlroots, X11), **external monitor brightness** (DDC/CI), rotation lock, volume, input/output device, over-amplification |
| 🖨️ **Printers** *(new)* | Finds network and USB printers and adds them without drivers (IPP Everywhere), default printer, test page, print queue, scanners |
| 🔋 **Battery & power** | Battery health and charge cycles, a **charge limit** that survives reboots and sleep (now on Lenovo IdeaPad, Dell, Huawei, LG Gram and Apple Silicon too), pause charging, power modes, CPU energy preference, governor and turbo (optionally **kept after restart**), **keyboard backlight**, **lid and power-button actions**, **sleep mode and battery drain while asleep**, what can wake the computer, swap and why hibernate isn't offered, restart into BIOS |
| 🎮 **Graphics** | GPU load and clocks, performance modes, NVIDIA PRIME, "run this app on the dedicated GPU", **GPU power limit** (AMD, NVIDIA), GameMode and MangoHud |
| 💻 **Laptop features** *(new)* | Vendor switches from mainline drivers: Fn lock, USB charging while off, camera switch, reader mode, fan modes, GPU MUX, and power limits on ASUS ROG/TUF and Lenovo Legion (firmware-attributes). Hidden on computers without them |
| ⌨️ **Mouse & keyboard** | Pointer and touchpad options, key repeat, **keyboard layouts** (GNOME, KDE, Cinnamon, Xfce) and the login-screen layout |
| 🌡️ **Fans & temperature** | Every sensor the kernel exposes, fan RPM, **manual fan speed** where the hardware allows it, ThinkPad fan levels |
| 💾 **Storage** | Drives (mount and eject), **drive health** for SSDs and hard drives *(new)*, an Android-style breakdown of what's eating your space, **one-click cleanup**, largest files and folders, and a file browser with delete |
| 📦 **Apps** | Every installed app (system packages, Flatpak, Snap, AppImage) with size, and an uninstall that **shows what else gets removed first** |
| 🚀 **Startup & default apps** | What opens at login, which app opens links, music, PDFs… |
| 🎨 **Personalise** | Light/dark, accent colour, wallpapers, dock, hot corner, privacy, accessibility, date and time |
| 🩺 **Health & security** *(new)* | Failed services explained in plain words (with *Try again* and *Show log*), this boot's errors with "usually harmless" labels, Secure Boot, disk encryption, firewall and firmware security status, what slows down startup, Raspberry Pi power warnings, and a **help report** for forums with personal details hidden |
| 👥 **Users** *(new)* | Add and remove accounts, administrator or standard, passwords, pictures, automatic login, and **fingerprint** enrolment |
| ⚙️ **System** | Task manager, systemd services, **updates for every package source** (including **firmware updates** via fwupd) with **restore points** (Timeshift, Snapper), **drivers & kernels** (NVIDIA and Broadcom drivers, start an older kernel once), and an About page |

Anything your desktop doesn't support is hidden instead of showing a switch that
does nothing.

## Screenshots

<table>
  <tr>
    <td><img src="docs/screenshots/overview-dark.png" alt="Overview in dark mode"></td>
    <td><img src="docs/screenshots/storage.png" alt="Storage breakdown and cleanup"></td>
  </tr>
  <tr>
    <td align="center"><sub>Overview, dark mode</sub></td>
    <td align="center"><sub>Storage breakdown and one-click cleanup</sub></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/battery.png" alt="Battery health and charge limit"></td>
    <td><img src="docs/screenshots/firewall.png" alt="Firewall page"></td>
  </tr>
  <tr>
    <td align="center"><sub>Battery health and charge limit</sub></td>
    <td align="center"><sub>The new firewall page</sub></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/fans.png" alt="Fans and temperature sensors"></td>
    <td><img src="docs/screenshots/updates.png" alt="Updates page"></td>
  </tr>
  <tr>
    <td align="center"><sub>Every temperature sensor in one place</sub></td>
    <td align="center"><sub>Updates from APT, DNF, Pacman, Flatpak, Snap and more</sub></td>
  </tr>
</table>

## Getting it

### Download (easiest)

1. Grab `LinuxCentre-x86_64.tar.gz` (most PCs) or `LinuxCentre-aarch64.tar.gz`
   (ARM laptops, Raspberry Pi 4/5) from the
   [Releases](../../releases) page.
2. Double-click the archive and extract `LinuxCentre` anywhere you like: Desktop,
   Documents, a USB stick.
3. Double-click `LinuxCentre`. On first launch it offers **Add to app menu**,
   which puts it in your app grid with an icon. Nothing gets installed
   system-wide, and if you move the file later the launcher fixes itself.

> **Double-click does nothing?** Right-click the file → **Properties** → turn on
> **Allow executing file as program**, or run `chmod +x LinuxCentre` once.

I ship it as a `.tar.gz` on purpose. Browsers, Google Drive and Dropbox strip the
"executable" bit from single files, but an archive keeps it.

### Build it yourself

You need Go (the build script fetches the exact version it wants), a C compiler,
`pkg-config` and the Wayland/X11/OpenGL development headers.

<details>
<summary><b>Debian, Ubuntu, Linux Mint, Pop!_OS, Zorin, elementary</b></summary>

```sh
sudo apt install golang-go gcc pkg-config git \
  libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev \
  libgles2-mesa-dev libegl1-mesa-dev libxcursor-dev libxfixes-dev
```

No root? You can skip the header packages; `scripts/build.sh` will download them
into `~/.cache/linux-centre-build` for you.
</details>

<details>
<summary><b>Fedora, RHEL, AlmaLinux, Rocky</b></summary>

```sh
sudo dnf install golang gcc pkgconf-pkg-config git \
  wayland-devel libX11-devel libxkbcommon-x11-devel \
  mesa-libGLES-devel mesa-libEGL-devel libXcursor-devel libXfixes-devel
```
</details>

<details>
<summary><b>Arch, Manjaro, EndeavourOS</b></summary>

```sh
sudo pacman -S --needed go gcc pkgconf git wayland libx11 libxkbcommon-x11 \
  mesa libxcursor libxfixes
```
</details>

<details>
<summary><b>openSUSE</b></summary>

```sh
sudo zypper install go gcc pkgconf git wayland-devel libX11-devel \
  libxkbcommon-x11-devel Mesa-libGLESv2-devel Mesa-libEGL-devel \
  libXcursor-devel libXfixes-devel
```
</details>

<details>
<summary><b>Void Linux</b></summary>

```sh
sudo xbps-install go gcc pkg-config git wayland-devel libX11-devel \
  libxkbcommon-devel MesaLib-devel libXcursor-devel libXfixes-devel
```
</details>

Then:

```sh
git clone https://github.com/Manav47699/Linux-Center.git
cd Linux-Center
./scripts/build.sh          # runs the tests, then builds
./dist/LinuxCentre          # start it
```

`build.sh` leaves you with `dist/LinuxCentre` (the app) and
`dist/LinuxCentre.tar.gz` (the same thing, ready to share). If you get
`Permission denied`, run `bash scripts/build.sh` instead.

While hacking on it I mostly use:

```sh
source scripts/env.sh
go run -tags "$GOTAGS" .        # run without building dist/
go test ./internal/...          # unit tests
```

## Will it work on my computer?

Short answer: almost certainly, if it's a normal desktop Linux install from the
last five years or so.

| | Supported |
|---|---|
| **CPU** | x86_64 and ARM64 (aarch64) |
| **Distros** | Anything with glibc 2.31+ (2020 onwards): Ubuntu 20.04+, Debian 11+, Fedora, RHEL/Alma/Rocky 9, Linux Mint 20+, Pop!_OS, Zorin, elementary, Arch, Manjaro, EndeavourOS, openSUSE Leap and Tumbleweed, Void (glibc), Fedora Silverblue/Kinoite/Bazzite, and others |
| **Display** | Wayland and X11. On Wayland the app draws its own title bar |
| **Package managers** | APT, DNF, Pacman, Zypper, XBPS and rpm-ostree, plus Flatpak, Snap and fwupd (firmware) |
| **Desktops** | Hardware, network, Bluetooth, storage, apps, services, updates and the firewall work everywhere. Desktop settings work best on GNOME and its relatives (Ubuntu, Budgie, Pantheon); Cinnamon uses its own settings keys; on KDE Plasma and Xfce the settings that have an equivalent (night light, key repeat, cursor size, screen lock, animations, text size, keyboard layouts) are translated and the rest are hidden |

It talks to the standard plumbing that mainstream distros already ship:
NetworkManager, BlueZ, PipeWire or PulseAudio, systemd, polkit and udisks. If one of
those is missing, the related page just tells you instead of crashing.

**Not supported:** Alpine and other musl-based distros (the binary needs glibc),
and distros without systemd will lose the services, sleep and keep-awake features.
Screen resolution and multi-monitor layout depend on the compositor, so the
Display page sends you to your desktop's own panel for those.

## Is it safe?

This app can do admin things (fan control, charge limit, package cleanup,
updates, firewall), so I spent a lot of time on this part. In short:

- **Your password goes to polkit, never to the app.** The first admin action shows
  the system's normal password dialog. That starts a tiny helper that stays alive
  only until you close Linux Centre, so you're asked once per session, not once per
  click.
- **No user text is pasted into a root shell.** Package names, file paths and
  ports are quoted or validated first. Ports, for example, must look like `22`,
  `8080/tcp` or `6000-6010/udp`.
- **Wi-Fi passwords never show up in the process list.** They're handed to
  NetworkManager on standard input rather than as command arguments, which any
  user on the machine could read.
- **"Delete permanently" won't touch the OS.** System folders (`/usr`, `/etc`,
  `/boot`, `/var/lib`…) and your home folder itself are blocked, even if you
  reach them through a symlink.
- **Help reports stay on your computer.** The report hides your name, computer
  name, network names and addresses by default, and shows you every line
  before you copy or save it. Nothing is uploaded.
- **It doesn't phone home.** No telemetry, no accounts, no network calls of its
  own. The only network traffic is what your package managers do when you
  press *Check for updates*.

If you find a security problem, please open an issue (or contact me privately if
it's serious) and I'll fix it as fast as I can.

## Things I learned building this

Some of these took me embarrassingly long to figure out:

- **`/sys` is amazing.** Battery health, fan speeds, CPU frequency, GPU clocks and
  backlight brightness are all just files you can read. Most "system monitor" apps
  are a nice face on top of `/sys/class/...`.
- **Every distro is the same and different.** APT, DNF and Pacman all do the same
  job but print completely different output, so each needs its own parser. Those
  parsers have unit tests now, because they broke more than once.
- **Firmware forgets your charge limit on every boot.** The fix is a tiny systemd
  unit that writes the value again at startup.
- **Command-line arguments are public.** Anyone on the machine can read them from
  `/proc/<pid>/cmdline`, which is why passwords should never be passed as
  arguments. I didn't know this when I started.
- **Gio is a really nice GUI toolkit for Go.** It's immediate-mode and
  GPU-rendered, and it means the whole app is one ~13 MB file with no GTK or Qt
  dependency.

## How the code is laid out

```
main.go, app.go        window, title bar, sidebar, navigation and search
page_*.go              one file per page (page_firewall.go, page_storage.go, …)
pages_common.go        glue between switches/sliders and desktop settings
internal/ui            theme (Inter font, light/dark palettes) and widgets
internal/sys           everything that touches the machine: /proc, /sys, nmcli,
                       bluetoothctl, wpctl, systemctl, ufw, fwupd, D-Bus…
                       exec.go holds the one-password-per-session root helper
assets/icon.svg        the app icon (rasterised by cmd/mkicon at build time)
.github/workflows      CI: tests plus x86_64 and ARM64 release builds
```

Handy developer flags:

```sh
./dist/LinuxCentre --snapshot ./shots [light|dark] [page]   # render pages to PNG (hides your hostname)
./dist/LinuxCentre --install | --uninstall                  # add/remove the app-menu entry
./dist/LinuxCentre --report [--no-redact]                   # print a help report (personal details hidden by default)
./dist/LinuxCentre status | get <setting> | set <setting> <value>   # command-line mode; `help` lists settings
./dist/LinuxCentre --version
go run ./cmd/probe                                          # print what the backend detects
```

## Packages

`packaging/` has an [nfpm](https://nfpm.goreleaser.com) config for `.deb` and
`.rpm` (CI builds them on every tag), a `PKGBUILD` for an AUR `linux-centre-bin`
package, and a polkit policy so the password prompt says "Linux Centre" when the
app is installed system-wide.

## Releasing (note to self)

Pushing a tag like `v1.2.0` makes GitHub Actions build both architectures inside
Ubuntu 20.04 (so the binaries only need glibc 2.31) and attach them to a new
release automatically.

## Credits

- Built with [Gio](https://gioui.org) and [godbus](https://github.com/godbus/dbus).
- Icons are Google's [Material Design icons](https://fonts.google.com/icons).
- Font: [Inter](https://rsms.me/inter/), under the SIL Open Font License (see
  `internal/ui/fonts/OFL.txt`).

<div align="center">
<sub>Made on Linux, for people who'd rather click than type commands. 🐧</sub>
</div>
