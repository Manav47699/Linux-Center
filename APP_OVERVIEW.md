# Linux Centre: App Overview & Current Feature List

> Version 1.2.0. This is a snapshot of what the app does today. It was written so an
> AI research assistant can suggest the most valuable features to add next.

## What it is

**Linux Centre** is a free, open-source, all-in-one **system settings and control
app for desktop Linux**. It's for people who would rather click than type
commands. It puts jobs that normally need several apps plus a terminal into one
window with plain-language labels: battery health, fan control, cleanup, updates,
firewall, startup apps, GPU switching and more.

- **Tech stack:** Go + [Gio](https://gioui.org), an immediate-mode, GPU-rendered
  UI toolkit, plus godbus for D-Bus. It ships as **one self-contained binary
  (~13 MB, ~5 MB download)** with no GTK or Qt dependency.
- **Distribution:** a portable `.tar.gz` (x86_64 and aarch64). You extract it and
  double-click it. Nothing is installed system-wide. On first launch it offers
  "Add to app menu", which writes a `.desktop` launcher that repairs itself if the
  binary moves.
- **Platforms:** any glibc 2.31+ distro (2020 onwards). Ubuntu 20.04+, Debian 11+,
  Fedora, RHEL/Alma/Rocky 9, Mint, Pop!_OS, Zorin, elementary, Arch, Manjaro,
  EndeavourOS, openSUSE Leap/Tumbleweed, Void (glibc) and Fedora Atomic
  (Silverblue/Kinoite/Bazzite). It also covers ARM64 laptops and Raspberry Pi 4/5.
- **Display servers:** Wayland and X11. On Wayland the app draws its own title bar
  (client-side decorations).
- **Desktops:** hardware, network, Bluetooth, storage, apps, services, updates and
  the firewall work on any desktop. Look-and-feel settings work best on GNOME and
  GNOME-based desktops (Ubuntu, Budgie, Cinnamon, Pantheon). Dark mode and
  wallpaper also work on KDE Plasma. Settings the desktop doesn't support are
  **hidden** rather than shown as switches that do nothing.
- **Not supported:** musl distros such as Alpine. On systems without systemd, the
  services, sleep and keep-awake features don't work.

### Architecture

The app doesn't run its own daemon. It talks to the standard tools and services
that distros already ship:

| Area | Backend |
|---|---|
| Hardware info | `/proc`, `/sys/class/*` (power_supply, hwmon, backlight, drm, thermal), `lspci`, `lsblk` |
| Network | NetworkManager (`nmcli`), `rfkill` |
| Bluetooth | BlueZ (D-Bus) |
| Sound | PipeWire (`wpctl`) or PulseAudio (`pactl`) |
| Power | `power-profiles-daemon` (`powerprofilesctl`), sysfs charge thresholds, cpufreq governor and turbo, logind |
| Graphics | sysfs (Intel i915/xe clock limits, AMD `power_dpm_force_performance_level`), `nvidia-smi`, `prime-select`, `PrefersNonDefaultGPU` in .desktop files |
| Storage | udisks2 (`udisksctl`), `lsblk`, `gio trash` / `trash-put` |
| Packages | APT/dpkg, DNF/rpm, Pacman (+ paccache), Zypper, XBPS, rpm-ostree, Flatpak, Snap |
| Firmware | fwupd |
| Firewall | ufw or firewalld (`firewall-cmd`) |
| Services | systemd (`systemctl`, `journalctl`, `loginctl`) |
| Desktop settings | `gsettings` (GNOME family), `plasma-apply-colorscheme` / `plasma-apply-wallpaperimage` (KDE), `xdg-mime`, `xdg-settings`, `timedatectl` |

### Security model

- **Admin actions go through polkit (`pkexec`).** The first admin action shows the
  system's own password dialog. That starts a small root helper that runs only
  until the app closes, so you're asked once per session. The app never sees the
  password.
- **No user text is pasted unescaped into a root shell.** Package names, paths and
  ports are quoted or validated first.
- **Wi-Fi passwords go to NetworkManager on stdin,** not as command arguments,
  because arguments are visible in `/proc/<pid>/cmdline`.
- **"Delete permanently" can't remove system folders** (`/usr`, `/etc`, `/boot`,
  `/var/lib`, …) or the home folder itself, even through a symlink.
- **No telemetry, no accounts, and no network calls of its own.**

---

## Current features (by page)

### App-wide
- Sidebar navigation with a **settings search** (Ctrl+F / type to search, Esc to clear)
- Light and dark themes that follow the system or can be set manually; a custom accent palette; the Inter font
- Toast notifications, confirmation dialogs for destructive actions, and async work so the UI never freezes
- **Add to / Remove from app menu** (self-repairing launcher), plus `--install` / `--uninstall` flags
- **Command line**: `status`, `get`/`set` for charge limit, power mode, governor, brightness, keyboard backlight, Wi-Fi and sleep mode
- **Desktops other than GNOME**: Cinnamon keys are used automatically; KDE and Xfce get translated settings, and GNOME-only switches are hidden
- **Packages**: nfpm config for .deb/.rpm (built in CI), AUR PKGBUILD, polkit policy
- **Sidebar badge** on Health & security when services have failed, and an **Overview banner** for failed services, failing drives or Raspberry Pi under-voltage
- Developer flags: `--snapshot <dir> [light|dark] [page]` renders pages to PNG with the hostname hidden (`LC_SNAP_HEIGHT` for tall pages); `--report [--no-redact]` prints a help report; `--version`; `cmd/probe` prints what the backend detects

### 🏠 Overview
- Live **CPU** usage, **memory** and swap, **storage**, **battery** (charging state, %), **CPU temperature**, uptime, and network **upload/download** speed
- **Quick settings:** Wi-Fi, Bluetooth, Airplane mode, Dark style, Night light, Do not disturb, **Keep awake** (held while the app is open; uses both a systemd-logind inhibitor and the desktop's idle inhibitor), Power mode (Power saver / Balanced / Performance)
- Session buttons: Lock, Sleep, Restart, Shut down

### 📶 Wi-Fi & network
- Scan, connect (with password and a show-password option), disconnect, and forget networks; saved and secured indicators
- Connection details: IP address, router, DNS server, hardware (MAC) address
- Wired (Ethernet) status, including "cable unplugged"
- **Wi-Fi hotspot** with a custom name and password (8+ characters), started and stopped with one click
- Airplane mode (turns off all radios)
- **Metered connection** switch for the current Wi-Fi network
- **Wake-on-LAN** switch for wired connections whose card supports it
- **VPN**: import WireGuard `.conf` or OpenVPN `.ovpn` files (desktop portal file picker), connect, disconnect, remove

### 🔵 Bluetooth
- Search for nearby devices, pair, connect, disconnect, forget
- **Device battery levels**
- Detects when Bluetooth is blocked by airplane mode or a hardware switch

### 🛡️ Firewall
- Detects **ufw or firewalld** and turns it on or off
- Shows the incoming-connection policy and the current rules, and removes rules
- Allows a port or range in (`22`, `8080/tcp`, `6000-6010/udp`, validated) or a preset: **SSH**, **KDE Connect / GSConnect**, **web server (80/443)**

### 🖥️ Display
- Screen brightness (sysfs backlight or brightnessctl)
- **Night light** with warmth control and a sunset-to-sunrise schedule
- Lists connected screens; for resolution and arrangement it links to the desktop's own panel

- **Resolution, refresh rate, scale, arrangement, main screen, screen on/off** through Mutter's DisplayConfig (GNOME), kscreen-doctor (KDE), wlr-randr (wlroots) or xrandr (X11); GNOME configs are verified before applying, and every change reverts after 15 seconds unless kept
- **External monitor brightness** over DDC/CI (ddcutil), with one-click install and setup of i2c access
- **Rotation lock** on devices with an accelerometer

### 🖨️ Printers
- Lists CUPS printers with state, default, queue and job cancelling; pause/resume, test page, remove
- Finds network (DNS-SD) and USB printers and adds them driverless (`lpadmin -m everywhere`), or by IP address
- Finds scanners with SANE on request, with a sane-airscan hint

### 🔊 Sound
- Output and input device selection, volume, mute, microphone level
- Over-amplification (volume above 100%)
- Alert sounds on/off
- Works with PipeWire or PulseAudio

### 🖱️ Mouse & keyboard
- **Keyboard layouts**: add (searchable list of all xkb layouts), reorder, remove; GNOME, Cinnamon/MATE, KDE and Xfce backends; copy to the login screen (localectl); input-method hint for CJK
- Mouse: pointer speed, left-handed mode
- Touchpad: speed, tap to click, two-finger and natural scrolling, disable while typing (palm rejection), turn off when a mouse is connected
- Keyboard: key repeat on/off, repeat delay and speed

### 🔋 Battery & power
- **Battery health:** maximum capacity versus design capacity, **charge cycles**, charging rate, power draw
- **Charge limit** using whichever backend the laptop has: generic `charge_control_end/start_threshold` (ThinkPad, ASUS with 40/60/80 values, MSI, Framework, Apple Silicon 80/100), Dell (`charge_types=Custom` + thresholds), Huawei's `charge_control_thresholds`, and an on/off **battery care mode** for Lenovo IdeaPad/ThinkBook (`charge_types` Long_Life on 6.17+, or legacy `conservation_mode`) and LG Gram (`battery_care_limit`)
- The limit is **re-applied at boot and after every resume** by a small systemd unit, and **read back** after setting so a model that ignores the value says so
- **While plugged in**: Normal / Pause charging / Run on battery via `charge_behaviour` where available
- **Sleep & hibernate**: switch between s2idle and deep sleep (try first, keep after a successful wake), battery drain per hour asleep (journal + UPower history), sleep failures, devices allowed to wake the computer, swap and zram size, and why hibernate isn't offered
- **Keep processor settings after restart** (governor, energy preference, turbo)
- Power mode through the PowerProfiles D-Bus API (power-profiles-daemon or tuned-ppd), falling back to the kernel's `platform_profile`
- **CPU energy preference** (EPP) for intel_pstate / amd-pstate-epp, shown read-only when Power mode, the performance governor or amd-pstate dynamic EPP manages it
- **CPU governor** (resets on reboot) and **turbo boost** toggle
- **Keyboard backlight** slider (UPower, no password)
- **Lid and power button**: what closing the lid does on battery, plugged in and with a screen connected, and what the power button does (logind drop-in, or GNOME's own setting when GNOME handles the button). "Do nothing" isn't offered on battery
- Screen-off and sleep timers (separate values for battery and plugged in)
- Show battery percentage in the top bar
- Session: Lock, Log out, Sleep, **Hibernate** (when available), Restart, Shut down, **Restart into BIOS/UEFI**

### 💻 Laptop features (shown only when present)
- LG Gram: Fn lock, USB charging while off, reader mode, silent fan
- Lenovo IdeaPad/Legion: Fn lock, camera switch, always-on USB; Legion power limits via `lenovo-wmi-other`
- ASUS: panel overdrive, mini-LED, dGPU off, GPU MUX (asus-wmi), and power limits / MUX via `asus-armoury` firmware attributes (bounded by firmware min/max, with "Default")
- MSI (msi-ec): Cooler Boost, camera, performance and fan modes; Huawei Fn lock
- Warns when asusctl, System76 Power or Tuxedo Control Center is also managing them

### 🎮 Graphics
- Detects integrated and dedicated GPUs (Intel i915/xe, AMD amdgpu, NVIDIA)
- Live **GPU load** and **clock speed**
- **Performance modes:** Battery saver / Balanced / Maximum performance, plus a **custom clock range** (Intel) with an option to keep it after restart
- **NVIDIA PRIME** mode switching (On demand / NVIDIA always / Built-in only) via `prime-select`
- **"Run this app on the dedicated GPU"**: picks apps and sets `PrefersNonDefaultGPU` in their launchers
- **GPU power limit** slider for AMD (hwmon `power1_cap`) and NVIDIA (`nvidia-smi -pl`), within firmware limits, resets on restart
- **Gaming**: GameMode status and active games, global MangoHud toggle, Steam launch-option hint, one-click install

### 🌡️ Fans & temperature
- **Every hwmon/thermal sensor** with friendly names: CPU package and cores (Intel coretemp, AMD k10temp Tctl/Tdie), GPU edge and hotspot, NVMe, hard drives, Wi-Fi adapter, chipset, motherboard (Super I/O), battery, and ASUS/Dell/ThinkPad embedded controllers
- Per-core CPU frequency, average clock, utilisation, power draw
- Fan RPM, and **manual fan speed** where the hardware exposes PWM, with return to automatic
- **ThinkPad fan levels** (thinkpad_acpi)

### 💾 Storage
- **Drives:** list, mount, eject/safely remove (udisks)
- **Android-style breakdown** of the home folder: Apps & games, Images, Videos, Music & audio, Documents, Archives & installers, Code & dev files, Cache, Trash, Other
- **One-click cleanup** with sizes shown per item: package cache, unused/orphaned packages, unused Flatpak runtimes, old Snap versions, old pacman package versions, old system logs (keeps the newest 100 MB of journal), crash reports, old thumbnail cache, app cache, Trash
- **Drive health** from udisks2 (no root, no smartmontools): Healthy / Wearing / Failing, NVMe life used and spare, bad sectors, power-on time, temperature, a **quick self-test**, and a note for USB drives that hide their health
- **Largest files** and **largest folders**
- A file browser with open, open in Files, move to Trash, and delete permanently (system paths protected)

### 📦 Apps
- Every installed app from **system packages, Flatpak, Snap and AppImage**, with size and install source
- Search, open, inspect details (package name, launcher file), "open when you log in"
- **Uninstall that shows what else will be removed before it runs**

### 🚀 Startup apps
- List, add and remove login (autostart) apps
- Optionally show hidden system components and background services

### 📂 Default apps
- Pick the default app for web links, email, music, video, images, PDFs and more (xdg-mime / xdg-settings)

### 🎨 Appearance (Personalise)
- App theme (Follow system / Light / Dark) and the desktop's light or dark style
- **Accent colour**
- **Wallpaper** picker (GNOME and KDE)
- Dock: position, icon size, auto-hide, panel mode (GNOME / Ubuntu Dock / Dash-to-Dock)
- Hot corner, animations on/off, text size

### 🔒 Privacy & notifications
- Automatic screen lock with a delay, and lock when the screen turns off
- Notifications: Do not disturb, show on lock screen
- App access: camera, microphone, location services
- Housekeeping: remember recent files, empty Trash automatically, delete old temp files (with an age setting)
- **Accessibility:** high contrast, text size, pointer size, reduce motion, zoom, screen reader, on-screen keyboard, locate pointer, sticky keys, bounce keys

### 👥 Users
- Accounts via AccountsService: add (password now or at first login), remove (keep or delete files), full name, administrator/standard, password (hashed in-process with SHA-512 crypt), picture, automatic login
- Never removes the current user or the last administrator
- **Fingerprint**: enrol with live guidance, delete, turn fingerprint login on/off via pam-auth-update or authselect

### 🕐 Date & time
- Time zone search, automatic network time (NTP) with sync status
- Set the date and time by hand
- Clock format (24h or AM/PM) and showing the weekday, date and seconds in the top bar

### 🩺 Health & security
- **Problems**: failed system and user services explained in plain words ("It kept failing, so the system stopped trying"), with Try again, Show log and Dismiss
- **Errors since startup**: this boot's error-level journal entries grouped by program, with plain-language hints and a "usually harmless" label for common noise (ACPI firmware bugs, keyring messages, etc.)
- **Security**: Secure Boot state, disk encryption (LUKS) for the system and home folders, firewall status (links to the Firewall page), firmware security level (fwupd HSI) and kernel taint explained
- **Startup**: total startup time split into firmware / loader / kernel / system, the five slowest services, and a one-click "Turn off" for network-wait services
- **Raspberry Pi**: under-voltage and throttling now and since boot, SoC temperature
- **Help report**: a forum-ready summary (system, drivers in use, battery, drives, security, startup, failed services, recent errors, loaded modules) with personal details hidden by default; copy or save as a file

### ⚙️ System
- **Task manager:** processes with CPU and memory use, search by name or PID, show all users, end task, force stop
- **Services:** systemd system and user services, filtered by running/failed/all, with start, stop, restart and enable at boot
- **Restore points** on the Updates page: Timeshift or Snapper status, list, "Create one now"; restoring is left to the tool
- **Drivers & kernels:** additional drivers via ubuntu-drivers, RPM Fusion (akmod-nvidia, broadcom-wl) or pacman (nvidia-open-dkms), with live install log and Secure Boot/MOK guidance; installed kernels with "Use next time" (one-shot boot via grub-reboot or bootctl)
- **Updates:** checks and installs updates from **every package source** (APT, DNF, Pacman, Zypper, XBPS, rpm-ostree, Flatpak, Snap), shows progress, flags when a restart is needed, and handles **firmware updates through fwupd**
- **About:** hardware and software summary (model, CPU, GPU, memory, disk, OS, kernel, desktop, windowing system, firmware), copy details, **rename the computer** (hostname), unlock admin actions for the session

---

## Known gaps / limitations today
- No translations yet (all text is English and written inline)
- No tray icon or background notifications; alerts only show while the app is open
- No desktop fan curves (only manual fan speed and ThinkPad levels)
- No screen-reader support: Gio, the UI toolkit, has no AT-SPI support on Linux
- KDE/Xfce: mouse and touchpad options, power timeouts and notifications aren't translated yet
- Fan control only works where the kernel exposes writable PWM or thinkpad_acpi
