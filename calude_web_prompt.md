# Research prompt for Claude (web, Research mode)

> Attach or paste `APP_OVERVIEW.md` along with this prompt.

---

I'm building **Linux Centre**, an open-source, all-in-one settings and system-control
app for desktop Linux, aimed at people who would rather click than use a terminal.
The attached `APP_OVERVIEW.md` describes its architecture, security model and every
feature it has today. Please research and recommend **the most valuable features to
add next**.

## Constraints to respect

- **Single portable binary** (Go + Gio, no GTK or Qt). It runs on any glibc 2.31+
  distro, x86_64 and aarch64, on both Wayland and X11.
- **No custom daemon.** It uses the plumbing distros already ship (sysfs/procfs,
  D-Bus, NetworkManager, BlueZ, PipeWire, systemd/logind, polkit, udisks2, fwupd,
  power-profiles-daemon, the package managers). If a feature needs an extra tool,
  say which one, how widely it's installed by default, and how the app should fall
  back when it's missing.
- **Root only through polkit**, with one prompt per session. Nothing unsafe or
  irreversible without a clear confirmation. No telemetry.
- **Distro- and desktop-agnostic.** A feature that only works on one distro or one
  desktop is less valuable unless that platform has a very large user base.
  Unsupported features are hidden, not greyed out.

## What to research

Cover each of these areas. For each one, find what users actually struggle with
(forums, Reddit r/linux4noobs and r/linuxquestions, Ask Ubuntu, distro bug
trackers, Arch Wiki pages that get visited a lot) and what competing tools already
do well.

1. **Laptop hardware:** vendor-specific kernel interfaces I don't use yet. Examples:
   `asus-wmi`/asusctl (charge limit, fan curves, keyboard RGB, MUX switch),
   `ideapad_laptop` (conservation mode), `dell-laptop`/`dell-smbios`,
   `hp-wmi`, `msi-ec`, `huawei-wmi`, Framework (`cros_ec`, `framework_laptop`
   module), System76 (`system76-power`), Tuxedo, Thinkpad extras (`thinkpad_acpi`
   charge start threshold, battery care), and `platform_profile`. Also cover
   keyboard backlight, touchpad/fingerprint (fprintd), webcam privacy switches,
   lid/power-button actions, s2idle vs deep sleep, and diagnosing sleep battery
   drain.
2. **Desktops and workstations:** RGB (OpenRGB), fan curves on motherboard Super
   I/O chips (`nct6775`, `it87`) and how to do them safely, AIO coolers
   (liquidctl), CPU power limits (RAPL, `amd_pstate` EPP, `intel_pstate` EPP),
   undervolting status, multi-GPU and eGPU, Wake-on-LAN, and RAM, disk and
   thermal health.
3. **Other devices:** Raspberry Pi and other ARM SBCs (overlays, `config.txt`,
   throttling flags from `vcgencmd`), ARM laptops (Snapdragon X, Apple Silicon via
   Asahi), handheld gaming PCs (Steam Deck, ROG Ally, Legion Go: TDP, controller
   and gyro settings), 2-in-1 and tablets (rotation lock, iio-sensor-proxy, stylus,
   on-screen keyboard), and mini PCs and home servers.
4. **Display:** resolution, refresh rate, VRR, HDR, fractional scaling and
   multi-monitor layout. Is there a realistic cross-compositor path (Mutter D-Bus
   `DisplayConfig`, KDE `kscreen-doctor`, wlr-output-management via `wlr-randr`,
   `xrandr` on X11)? Also cover DDC/CI external-monitor brightness (`ddcutil`) and
   colour profiles.
5. **Storage and data safety:** SMART and NVMe health (`smartctl`, udisks2 SMART
   D-Bus API), TRIM status, Btrfs/Snapper/Timeshift snapshots, simple backups,
   LUKS encryption status, swap and zram configuration, and managing Btrfs
   subvolumes or reclaiming space.
6. **System management gaps:** user accounts (AccountsService), printers and
   scanners (CUPS and IPP Everywhere), keyboard layouts and input methods (IBus
   and Fcitx), language and locale, VPN (WireGuard, OpenVPN, Tailscale via
   NetworkManager), proxy, DNS-over-TLS and per-connection metered settings,
   Secure Boot / MOK state, kernel management (multiple kernels, choosing a
   default boot entry in GRUB or systemd-boot), driver managers (Ubuntu
   `ubuntu-drivers`, NVIDIA driver installation, RPM Fusion), and boot-time
   analysis (`systemd-analyze blame`).
7. **Troubleshooting and diagnostics** for beginners: readable journal and
   kernel-log error summaries, "why is my fan loud / battery draining / Wi-Fi
   dropping" wizards, failed-unit explanations, hardware compatibility reports,
   and a shareable system-info report for asking for help on forums (with
   private data redacted).
8. **Desktop coverage:** the cheapest way to get past GNOME-only gsettings so KDE
   Plasma 6 (kwriteconfig6/D-Bus), Cinnamon, XFCE (xfconf), COSMIC and tiling
   Wayland compositors (Hyprland, Sway, niri) get real support. Rank these by how
   many users each desktop has.
9. **Gaming:** GameMode, MangoHud toggles, Steam/Proton helpers, controller
   support, and the CPU/GPU performance profile while a game is running.
10. **Distribution and UX:** packaging (Flatpak sandbox limits for a system tool
    like this, AUR, deb/rpm, AppImage), auto-update, tray icon or background mode
    (and whether that breaks the no-daemon rule), a CLI mode, i18n, and
    accessibility of a Gio UI (AT-SPI support status).

Also look at **competing and adjacent tools** and say what each does that I don't:
GNOME Settings, KDE System Settings, Linux Mint's tools, Ubuntu's apps,
Stacer, BleachBit, TLP / TLPUI, auto-cpufreq, CoreCtrl, GreenWithEnvy, LACT,
Mission Center, Resources, GNOME Disks, Timeshift, asusctl / ROG Control Center,
Slimbook Battery, Tuxedo Control Center, System76 Power, Framework tooling,
fwupd/GNOME Firmware, Windows 11 Settings, Lenovo Vantage, Armoury Crate and
macOS System Settings.

## What I want back

1. **Top 20 or more you feel recommended features**, ranked by *(number of users who benefit ×
   how painful the problem is today) ÷ implementation effort*, also look online for the things people are actually asking. For each one:
   - What it does, in one or two plain sentences
   - Who it helps (laptop, desktop, Pi, handheld, …) and roughly how common that hardware or setup is
   - **How it would work on Linux:** the exact sysfs paths, D-Bus interfaces, kernel modules or CLI tools, and the minimum kernel or package versions
   - Distro and desktop coverage, and the fallback when it's unsupported
   - Whether it needs root, and the safety risks (for example, things that could damage hardware or stop the system from booting) and how to reduce them
   - Effort estimate (S/M/L) and any well-licensed existing projects or libraries to learn from
2. **Quick wins:** small features (under a day each) that would make the app feel noticeably more complete.
3. **Things NOT to build**, with the reason: too risky, too niche, better left to the desktop, or likely to break on updates.
4. **Improvements to existing features** in the overview that are incomplete, fragile or missing common hardware. For example: charge limits on vendors that don't use `charge_control_end_threshold`, AMD GPU clock control, and fan control on desktops.
5. A short **suggested roadmap** with three releases: 1.2, 1.3 and 2.0.

Please cite sources (Arch Wiki, kernel docs, freedesktop specs, project repos,
forum threads) for the technical claims, and flag anything that is hardware-specific
or that you couldn't verify.
