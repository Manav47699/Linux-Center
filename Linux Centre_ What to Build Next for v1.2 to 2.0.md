# Linux Centre: What to Build Next (research for v1.2 → 2.0)

The most valuable next step for Linux Centre is a "trust and help" layer, not more toggles: drive health from udisks2, a redacted "get help" report, plain-language explanations of failed services and errors, and security and boot status. All of these use plumbing every distro already ships, need no root to read, and touch every user. Alongside that, the existing charge-limit feature should cover the vendors that don't use `charge_control_end_threshold` (Lenovo IdeaPad `charge_types`, Dell, Huawei, LG, Framework). That costs little and fixes the feature people are most likely to find "doesn't work on my laptop".

## TL;DR

- **Build the cheap, universal features first:** NVMe/ATA health through udisks2's D-Bus API (unprivileged, udisks2 2.10+), a redacted system report, a failed-unit and journal-error explainer, Secure Boot/LUKS/firmware-security status, VPN import with metered and DNS settings, keyboard backlight and lid actions. Each is S/M effort and reaches almost every user.
- **Fix the existing battery and fan features before adding new hardware pages.** Kernel 6.17 moved Lenovo IdeaPad conservation mode to `charge_types` (`Long_Life`). Dell needs `charge_types=Custom` plus start/stop thresholds. ASUS power limits moved to the mainline `asus-armoury` firmware-attributes driver in 6.19. Framework charge limiting through `cros_charge-control` is currently unreliable. A single "firmware-attributes + platform_profile class" backend covers ASUS, Lenovo Legion and others with one code path.
- **Leave the risky and fragile things alone.** Don't build undervolting, EC register pokes, forced Super I/O drivers, AMD voltage editing by default, partitioning, or Flatpak as the main package. Treat cross-compositor display layout as a 1.3/2.0 project with a mandatory "revert in 15 s" safety net. Gio currently has no AT-SPI (screen reader) support on Linux, so accessibility needs a plan of its own.

## Key Findings

1. **Kernel interfaces are converging, which suits a no-daemon app.** Three generic sysfs classes now cover most vendor knobs:
   - **`power_supply` attributes.** These are `charge_control_start/end_threshold`, `charge_behaviour` and the new `charge_types`.
   - **The `platform-profile` class.** Since Linux 6.14 several drivers can register handlers at once, and the legacy `/sys/firmware/acpi/platform_profile` only advertises the profiles common to all handlers.\[1\]\[2\]
   - **`/sys/class/firmware-attributes/*`.** ASUS (`asus-armoury`, mainline since 6.19) and Lenovo gaming hardware (`lenovo-wmi-other`) expose PPT power limits and similar tunables here, each with `current_value`, `min_value`, `max_value`, `default_value` and `display_name`.\[3\]\[4\] That self-describing format is ideal for a generic, safe UI with sliders bounded by firmware limits.
2. **Battery care is the single most fragmented area.**
   - **What works today.** TLP's vendor table is the best map available. ThinkPads offer start (0–99) and stop thresholds. Huawei uses its own `charge_control_thresholds` file. LG Gram has a fixed 80% `battery_care_limit`. Apple Silicon under Asahi supports only 80 or 100.\[5\]
   - **Lenovo IdeaPad/ThinkBook.** Only a fixed "conservation mode" exists. Since kernel 6.17 it's exposed as `charge_types` (`Standard`/`Long_Life`), and the old `conservation_mode` attribute logs a deprecation warning.\[6\]\[7\]
   - **Dell.** Needs `dell_laptop` (6.12+). The start threshold range is 50–95, the stop range 55–100, start must be ≤ stop − 5, and `charge_types` must be `Custom`. TLP's documentation says you "must remove a previously set BIOS Admin password" before thresholds can be set, though removing it temporarily is enough.
   - **ASUS.** TLP's documentation warns that "some ASUS laptops silently ignore stop threshold values other than 40, 60 or 80", and that ASUS laptops reset the charge thresholds at power-on.
   - **Framework.** TLP 1.11.0's documentation, citing TLP issue #814, says recent Framework EC firmware broke `cros_charge-control` (kernel 6.12+, "possibly 6.17 for Framework"). The driver also needs `probe_with_fwk_charge_control=1`, and "the only remaining viable option is currently to use framework_tool".
3. **Disk health needs no root and no smartctl.** udisks2 publishes cached SMART data to any user:\[8\]
   - **ATA:** `org.freedesktop.UDisks2.Drive.Ata`, with `SmartFailing`, `SmartNumBadSectors`, `SmartTemperature` and `SmartPowerOnSeconds`.\[9\]
   - **NVMe (udisks2 2.10+):** `org.freedesktop.UDisks2.NVMe.Controller`, with `SmartCriticalWarning`, `SmartPowerOnHours`, `SmartTemperature`, plus `SmartGetAttributes()` returning `percent_used`, `avail_spare` and `media_errors`.\[10\]\[11\]
   - **Gap:** udisks2 gives no SMART data for USB-bridged disks.\[12\]
4. **Display configuration is realistic but backend-specific.** GNOME exposes `org.gnome.Mutter.DisplayConfig` on the session bus. `GetCurrentState` returns a serial, monitors and logical monitors. `ApplyMonitorsConfig` takes that serial with method 0 (verify), 1 (temporary) or 2 (persistent), and rejects stale serials.\[13\] Mutter's method 1 gives a natural "keep these settings?" flow. Other desktops need `kscreen-doctor` (KDE), `wlr-randr` (wlroots compositors) and `xrandr` (X11).
5. **Gio has no Linux screen-reader support.** As of v0.10.3 (28 September 2026), Gio's `io/semantic` tree is wired only to Android (TalkBack).\[14\]\[15\] Gio's own sponsor page calls accessibility "Android-only right now".\[16\] A maintainer once said platform accessibility "is a requirement before Gio 1.0", but the 2021 AccessKit plan has no visible follow-through.\[17\] Linux Centre is therefore currently invisible to Orca, which matters for an app with an Accessibility settings section.
6. **Desktop share data is poor and contradictory.** Secondary sites quote both "GNOME 40% / KDE 25%" and the reverse.\[18\]\[19\] An Arch-user survey reports KDE 36%, Hyprland 26%, GNOME 10%, but that sample is heavily skewed.\[20\] Distro defaults are a better guide:
   - **GNOME:** Ubuntu, Fedora Workstation, Debian.
   - **KDE Plasma:** Kubuntu, openSUSE, Bazzite, Nobara, Steam Deck desktop mode, Fedora KDE.
   - **Cinnamon:** Linux Mint.
   - **Xfce:** MX Linux, Xubuntu.
   - **COSMIC:** Pop!_OS. System76's blog dates the Epoch 1 stable release to 11 December 2025.
   - **Tiling compositors:** a small but vocal group.

   Linux overall was 4.52% of Valve's April 2026 Steam Hardware & Software Survey (Windows 93.47%, macOS 2.01%), according to GamingOnLinux. Phoronix notes that was down from a record 5.33% in March.

## Top 25 Recommended Features (ranked)

Score = users (1–5) × pain (1–5) ÷ effort (S=1, M=2, L=3). All scores are judgement calls informed by forum frequency, not measured data.

| # | Feature | Users | Pain | Effort | Score |
|---|---|---|---|---|---|
| 1 | Drive health (SMART/NVMe) | 5 | 3 | S | 15 |
| 2 | "Get help" redacted system report | 5 | 3 | S | 15 |
| 3 | VPN import + metered + private DNS + proxy | 4 | 3 | S | 12 |
| 4 | Problem explainer (failed units, errors, crashes) | 5 | 4 | M | 10 |
| 5 | Security status (Secure Boot, encryption, firmware security) | 5 | 2 | S | 10 |
| 6 | Startup speed (boot-time analysis) | 5 | 2 | S | 10 |
| 7 | Keyboard backlight | 4 | 2 | S | 8 |
| 8 | Lid / power-button / docked actions | 4 | 2 | S | 8 |
| 9 | CPU energy preference (EPP) + live package power | 4 | 2 | S | 8 |
| 10 | Sleep doctor (s2idle vs deep, drain, wake sources) | 4 | 4 | M | 8 |
| 11 | Printers & scanners | 4 | 4 | M | 8 |
| 12 | Vendor laptop hub (firmware-attributes, profiles, MUX, Fn-lock) | 3 | 4 | M | 6 |
| 13 | External monitor brightness (DDC/CI) | 3 | 4 | M | 6 |
| 14 | Snapshots (Timeshift/Snapper) status & create | 3 | 4 | M | 6 |
| 15 | Keyboard layouts & input methods | 4 | 3 | M | 6 |
| 16 | Raspberry Pi health panel | 2 | 3 | S | 6 |
| 17 | 2-in-1: rotation lock, sensors, OSK | 2 | 3 | S | 6 |
| 18 | Display layout, refresh, scaling, VRR | 5 | 3 | L | 5 |
| 19 | Driver manager (NVIDIA etc.) | 3 | 5 | L | 5 |
| 20 | Swap/zram + hibernate readiness | 3 | 3 | M | 4.5 |
| 21 | Boot entries & kernels | 3 | 3 | M | 4.5 |
| 22 | Wake-on-LAN | 2 | 2 | S | 4 |
| 23 | Gaming status (GameMode, MangoHud) | 2 | 2 | S | 4 |
| 24 | User accounts | 3 | 2 | M | 3 |
| 25 | Fingerprint enrolment | 2 | 3 | M | 3 |

### 1. Drive health (SMART / NVMe)
- **What:** Shows "Healthy / Wearing / Failing" per drive, with NVMe life used, spare capacity, power-on hours, temperature and bad sectors. Offers a short self-test.
- **Who:** Every desktop and laptop. NVMe dominates current laptops.
- **How:** Use godbus against udisks2.
  - **Reading:** For ATA, read `Drive.Ata` properties (`SmartSupported`, `SmartFailing`, `SmartNumBadSectors`, `SmartPowerOnSeconds`, `SmartTemperature`). For NVMe (udisks2 2.10+), read `NVMe.Controller` properties and call `SmartGetAttributes()` for `percent_used`, `avail_spare`, `spare_thresh` and `media_errors`.\[9\]\[11\]
  - **Freshness and sleep:** Check `SmartUpdated` (0 means "not read yet"). Pass `nowakeup` so you don't spin up sleeping HDDs. The relevant properties emit change signals, so subscribe instead of polling.\[9\]\[12\]
  - **Self-test:** `SmartSelftestStart` uses polkit through udisks2, not your own helper.
- **Coverage/fallback:** Works on any distro with udisks2 (all mainstream desktops). If udisks2 is too old for NVMe, fall back to reading `smartctl -j -a` through the root helper when smartmontools is installed. Otherwise hide the panel. For USB-bridged disks, show "Health not available over USB".\[12\]
- **Root/risk:** Reading needs no root. A self-test is safe. Never offer "sanitize" or secure-erase here.
- **Effort:** S. Learn from GNOME Disks and the udisks2 D-Bus XML (LGPL).

### 2. "Get help" redacted system report
- **What:** One button builds a forum-ready text report and offers "Copy" and "Save". It masks private data. It includes:
  - distro, kernel, desktop and session type
  - CPU/GPU and the driver in use, plus `lspci -k` driver bindings
  - failed units and the last boot's error lines
  - battery/charge state, firmware version and Secure Boot state
- **Who:** Every beginner asking for help on forums. Linux Mint's System Reports and `inxi` are the reference points.
- **How:** Reuse the About and probe backends you already have. Add `journalctl -b -p 3 --no-pager -o short-monotonic | tail`, `systemctl --failed`, `/sys/class/dmi/id/*` and `lsmod`.
- **Redaction:** Mask the hostname, user name and home paths, MAC addresses, serial numbers (`product_serial`, `board_serial` are root-only anyway), IP addresses, Wi-Fi SSIDs and UUIDs.
- **Coverage/fallback:** Universal. Sections whose source is missing are simply omitted.
- **Root/risk:** None needed. The risk is privacy leakage, so show the full text before copying and default to redaction ON.
- **Effort:** S. The `inxi -Fxz` filter is a good redaction reference (GPL, learn from it, don't copy).

### 3. VPN import, metered connections, private DNS and proxy
- **What:** Import a WireGuard `.conf` or OpenVPN `.ovpn` file with one click. Toggle "Metered" per connection. Set custom DNS. Set a system proxy.
- **Who:** Most laptop users. VPN import is a top beginner question because GNOME's VPN UI depends on plugins.
- **How:**
  - **Import:** `nmcli connection import type wireguard file X.conf`, or `type openvpn` (needs `NetworkManager-openvpn`).
  - **Metered:** `nmcli connection modify <id> connection.metered yes|no|unknown`.
  - **DNS:** `ipv4.dns` plus `ipv4.ignore-auto-dns yes`.
  - **Encrypted DNS:** Detect systemd-resolved and offer DNS-over-TLS through `connection.dns-over-tls`.
  - **Proxy:** GNOME `org.gnome.system.proxy`; KDE `kioslaverc` through `kwriteconfig6`.
  - **Tailscale:** Detect it and show its status (`tailscale status --json`). Don't manage it.
- **Coverage/fallback:** Requires NetworkManager, as your network page already does. Hide the OpenVPN import if the plugin is absent, with a "needs package X" hint.
- **Root/risk:** NetworkManager's own polkit rules handle this, so no helper is needed. Keys go to NetworkManager, never to your logs.
- **Effort:** S–M.

### 4. Problem explainer: failed units, errors, crashes
- **What:** A "Problems" page that turns `systemctl --failed`, the current boot's priority-≤3 journal lines and `coredumpctl list` into plain-language cards ("Bluetooth service failed to start — Restart / Show details / Ignore").
- **Who:** Everyone, especially after updates.
- **How:**
  - **Unit state:** systemd D-Bus `org.freedesktop.systemd1.Manager.ListUnitsFiltered(["failed"])` plus each unit's `Result` and `ExecMainStatus`.
  - **Errors:** `journalctl -b -p 3 -o json` (reading the system journal needs the `adm`/`systemd-journal` group or the root helper). Group lines by `SYSLOG_IDENTIFIER` and deduplicate.
  - **Plain language:** A small bundled rules table maps known patterns to explanations. Examples: firmware load failures, `ACPI BIOS Error` (usually harmless), `nvidia` taint, `i915 GPU HANG`, `amdgpu ring timeout` and Wi-Fi firmware crashes.
- **Coverage/fallback:** systemd distros only, consistent with your current scope. Hide the page without systemd.
- **Root/risk:** Read-only. Mark known-harmless messages as such to avoid alarming users.
- **Effort:** M. The rules table is the ongoing cost, so keep it data-driven and community-editable.

### 5. Security status: Secure Boot, disk encryption, firmware security
- **What:** A single card: "Secure Boot: On/Off", "Disk encryption: Home/root encrypted (LUKS2) / not encrypted", "Firmware security level (HSI)", "Firewall", "Updates pending".
- **Who:** Everyone. Windows 11's "Device security" page is the model.
- **How:**
  - **Secure Boot:** `mokutil --sb-state`, or read the `SecureBoot-8be4df61-…` efivar directly (the 5th byte is the state).
  - **Encryption:** `lsblk -o NAME,FSTYPE,TYPE` (`crypto_LUKS`, `TYPE=crypt`) and udisks2 `Encrypted` interfaces.
  - **Firmware security:** fwupd's Host Security ID through `fwupdmgr security --json` or the fwupd D-Bus interface.
  - **Updates:** Reuse your firewall and update backends.
- **Coverage/fallback:** Legacy BIOS systems get "Secure Boot: not applicable". HSI is hidden on non-x86 or old fwupd.
- **Root/risk:** Read-only. Don't offer "enable Secure Boot" or MOK enrolment in-app: it ends in the firmware UI and can stop the system from booting with unsigned DKMS modules (NVIDIA). Link to instructions instead.
- **Effort:** S.

### 6. Startup speed (boot-time analysis)
- **What:** "Your PC took 38 s to start: firmware 9 s, loader 2 s, kernel 3 s, system 24 s. Slowest: NetworkManager-wait-online (15 s) — usually safe to disable."
- **Who:** Everyone. "Boot slow" threads almost always end at `systemd-analyze blame`.
- **How:** Read `FirmwareTimestampMonotonic`, `LoaderTimestampMonotonic` and similar properties from `org.freedesktop.systemd1.Manager`, or run `systemd-analyze time` and `blame`. Keep a curated list of "safe to disable" waits (`*-wait-online`, `plymouth-quit-wait`) and link to your Services page.
- **Root/risk:** Read-only. Disabling units goes through your existing service toggle, with a confirmation.
- **Effort:** S.

### 7. Keyboard backlight
- **What:** A brightness slider and "turn off after idle" where supported.
- **Who:** Most mid- and high-end laptops.
- **How:** UPower `org.freedesktop.UPower.KbdBacklight` (`GetBrightness`, `SetBrightness`, `GetMaxBrightness`), which needs no root and is used by GNOME and KDE. Fall back to `/sys/class/leds/*::kbd_backlight/brightness` through the root helper. Vendor RGB zones (ASUS Aura via `asusctl`, Tuxedo, System76) are separate and out of scope until 2.0.
- **Coverage/fallback:** Any laptop with a kernel LED driver (thinkpad_acpi, asus-wmi, dell-laptop, ideapad, msi-ec…). Hide it otherwise.
- **Root/risk:** None through UPower. Safe.
- **Effort:** S.

### 8. Lid, power-button and docked actions
- **What:** "When I close the lid: Sleep / Do nothing / Lock / Hibernate," separately for battery, charger and docked; plus "Power button: …".
- **Who:** All laptops. "Don't sleep when lid closed with external monitor" is a perennial question.
- **How:**
  - **logind:** Write a drop-in `/etc/systemd/logind.conf.d/50-linux-centre.conf` with `HandleLidSwitch=`, `HandleLidSwitchExternalPower=`, `HandleLidSwitchDocked=` and `HandlePowerKey=`, then `systemctl kill -s HUP systemd-logind` (or reload).
  - **GNOME/KDE:** These hold `handle-lid-switch` inhibitors and use their own settings, so write the desktop setting instead (GNOME `org.gnome.settings-daemon.plugins.power`; KDE PowerDevil `kwriteconfig6`).
- **Root/risk:** The root helper is needed for logind. It's low risk, but never default the lid action to "ignore" on battery (overheating in a bag).
- **Effort:** S.

### 9. CPU energy preference (EPP) and live package power
- **What:** A "CPU energy bias" selector (Power save ↔ Performance) for `intel_pstate`/`amd-pstate-epp`, plus a live "CPU package power: 7.3 W" from RAPL.
- **Who:** Most 2019+ Intel and AMD Zen 2+ systems.
- **How:**
  - **Options:** Read `/sys/devices/system/cpu/cpu*/cpufreq/energy_performance_available_preferences`; write `energy_performance_preference` on all policies.\[21\]\[22\]
  - **Dynamic EPP:** Check `/sys/devices/system/cpu/amd_pstate/status`. Newer kernels add an amd-pstate "dynamic EPP" mode that changes EPP on AC/battery events and blocks manual writes while enabled.\[23\]\[24\] Detect `dynamic_epp` and show "Managed automatically".
  - **Live power:** `/sys/class/powercap/intel-rapl:0/energy_uj` (Intel and AMD) is root-only since the 2020 PLATYPUS fix, so read it through the helper.
- **Coverage/fallback:** If power-profiles-daemon or tuned-ppd is running, they own EPP. Show EPP read-only and explain that "Power mode" controls it, so you don't fight the daemon.
- **Root/risk:** Writes need root, but EPP is a hint and safe. Don't expose RAPL *limit* writes (see "Not to build").
- **Effort:** S. Kernel `amd-pstate.rst` and the Arch Wiki "CPU frequency scaling" page are the references.

### 10. Sleep doctor
- **What:** Explains why the battery dropped 20% overnight. It shows the current sleep mode (s2idle vs deep), offers to switch if firmware supports deep, measures drain per suspend, and lists devices allowed to wake the PC.
- **Who:** Laptops, a very common complaint. Modern AMD laptops and Framework often have only s2idle, and "AMD discontinued [deep]" according to a Framework community answer.\[25\]
- **How:**
  - **Mode:** Read `/sys/power/mem_sleep` (bracketed = active). Persist through `/etc/systemd/sleep.conf.d/…` with `MemorySleepMode=deep`, per the Arch Wiki.\[26\]
  - **Drain:** The app isn't running during sleep. Instead, compare battery level (`energy_now`/`charge_now`) across each sleep using the journal's `PM: suspend entry/exit` timestamps and UPower's history in `/var/lib/upower/history-*`.
  - **Diagnostics:** On Intel, show `/sys/kernel/debug/pmc_core/slp_s0_residency_usec` (root). On AMD, read the `amd_pmc` s0ix stats. Read `/sys/power/suspend_stats/*` for failures. Show `/proc/acpi/wakeup` with toggles (the toggle doesn't survive reboot without a udev rule or unit).
- **Coverage/fallback:** Show only the parts that exist. Hardware-specific: residency counters exist only on Intel PMC and AMD PMC platforms.
- **Root/risk:** Changing `mem_sleep` can cause failed resume on some firmware, so apply it for one test sleep first and persist only after a successful resume.
- **Effort:** M. AMD's `amd_s2idle.py` test script is a good learning source (unverified licence; check before reuse).

### 11. Printers and scanners
- **What:** Lists printers, adds network printers found automatically, sets the default, shows the queue, cancels jobs, prints a test page. Lists scanners.
- **Who:** Home and office desktop users. "Printer not found" is a staple Ask Ubuntu topic.
- **How:**
  - **Discovery:** CUPS on `localhost:631` using IPP (Go IPP libraries exist), or `lpstat -e -v`/`lpadmin`. Find network printers with Avahi D-Bus (`_ipp._tcp`, `_ipps._tcp`).
  - **Adding:** Create driverless IPP Everywhere queues with `lpadmin -p NAME -v ipp://… -m everywhere -E`.
  - **Scanners:** Detect `sane-airscan`/`scanimage -L`.
- **Coverage/fallback:** Any distro with CUPS. Hide the page if `cupsd` isn't installed and offer "Install printing support" through your package backend.
- **Root/risk:** `lpadmin` needs the `lpadmin` group or root. Low risk.
- **Effort:** M. Reference: `system-config-printer` (GPL) and GNOME Settings' printers panel.

### 12. Vendor laptop hub
- **What:** One "Laptop features" page auto-built from whatever the kernel exposes. It covers power limits, performance profile per handler, GPU MUX, Fn-lock, camera kill switch, USB charging while off, Cooler Boost and panel overdrive.
- **Who:** Gaming and vendor-specific laptops (ASUS ROG/TUF, Lenovo Legion/IdeaPad, MSI, Dell, HP). Hardware-specific by nature.
- **How:**
  - **Generic layer:** Enumerate `/sys/class/firmware-attributes/*/attributes/*`. Each attribute has `type`, `current_value`, `min_value`, `max_value`, `default_value` and `display_name`. This covers `asus-armoury` (mainline 6.19: `ppt_*`, `nv_*`, GPU MUX) and `lenovo-wmi-other` (`ppt_pl1_spl`, `ppt_pl2_sppt`, `ppt_pl3_fppt`, `cpu_temp`, plus hwmon `fanX_target`).\[4\]\[27\]\[28\]
  - **Profiles:** Enumerate `/sys/class/platform-profile/platform-profile-*/{name,choices,profile}` (6.14+) to show per-driver profiles when power-profiles-daemon isn't installed.\[2\]
  - **ideapad_laptop:** `fn_lock`, `camera_power`, `usb_charging`.
  - **msi-ec:** `/sys/devices/platform/msi-ec/shift_mode`, `cooler_boost` and `fan_mode` are out-of-tree. Per the project README, only battery thresholds have been mainline since 6.4.
  - **Optional daemons:** Detect `asusd` (`asusctl`) and `system76-power` on D-Bus and defer to them when present.
- **Coverage/fallback:** Show only the attributes present. Mark values that are "read-only on this model".
- **Root/risk:**
  - **Write bounds:** Writes need root. Always clamp to `min/max`, offer "Restore default" (`default_value`) and re-read after writing.
  - **ASUS PPT:** A May 2026 patch series reports that some ASUS BIOSes silently ignore PPT writes unless a custom fan curve is active and proposes a `requires_fan_curve` attribute (not yet confirmed merged).\[29\]\[30\]
  - **Lenovo:** A February 2026 report showed `lenovo-wmi-other` values reading 0 on a Legion 7 16IAX1. Always verify by reading back.\[31\]
  - **MUX:** Switching requires a reboot.\[4\] Use a confirmation dialog, and never switch MUX while an external display is the only output.
- **Effort:** M for the generic firmware-attributes UI, L if you add per-vendor extras. Learn from `asusctl` (MPL-2.0) and TLP's vendor plugins (GPL).

### 13. External monitor brightness (DDC/CI)
- **What:** Brightness and contrast sliders for desktop monitors over the cable, next to the laptop backlight slider.
- **Who:** Desktop users with external monitors. Hardware-specific: the monitor must support DDC/CI and have it enabled in its on-screen menu.
- **How:**
  - **Tooling:** `ddcutil detect --brief`, `getvcp 10`, `setvcp 10 N`. VCP 0x10 is brightness, 0x12 contrast, 0x60 input source.\[32\]\[33\]
  - **Setup:** Needs the `i2c-dev` module and access to `/dev/i2c-*`. ddcutil 2.0+ ships `60-ddcutil-i2c.rules` using `TAG+="uaccess"`, but Fedora 40+ and openSUSE Aeon need the group rule uncommented.\[32\]\[34\]\[35\]
  - **Guided setup:** A "Set up" button runs through the root helper. It writes `/etc/modules-load.d/i2c-dev.conf` and loads the module.\[36\]
- **Coverage/fallback:** ddcutil isn't installed by default on most distros, so offer installation through the package backend. Hide the feature when there are no external displays. Throttle writes (DDC is slow; debounce slider moves to roughly 300 ms).
- **Root/risk:** Normal use is unprivileged after setup. Excessive writes can make some monitors lock up until power-cycled (hardware-specific). Don't expose arbitrary VCP codes.
- **Effort:** M. Learn from `gnome-display-brightness-ddcutil` and ddcutil's own docs (GPL).

### 14. Snapshots: Timeshift / Snapper status and "Create restore point"
- **What:** Shows whether system snapshots are configured, when the last one was taken and how much space they use. Offers "Create restore point now" and a link to the full tool.
- **Who:** Users on Btrfs (Fedora, openSUSE, Garuda, CachyOS defaults) and Mint (Timeshift is Mint's default snapshot tool).
- **How:** Detect Snapper (`snapper -c root list --jsonout`, or its D-Bus service `org.opensuse.Snapper`) and Timeshift (`timeshift --list`, `/etc/timeshift/timeshift.json`). Read the filesystem type with `findmnt -no FSTYPE /`. Show Btrfs usage with `btrfs filesystem usage -b /`.
- **Coverage/fallback:** Hide the page when neither tool is present. On Btrfs without either, suggest installing Snapper or Timeshift through the package backend.
- **Root/risk:** Creating a snapshot is safe. Do **not** implement restore or rollback in-app: restore semantics differ (Snapper rollback vs Timeshift rsync/btrfs) and a wrong restore can stop the system from booting. Hand off to the tool.
- **Effort:** M.

### 15. Keyboard layouts and input methods
- **What:** Add or remove layouts, set the switch shortcut, set the system (login screen) layout, and enable IBus or Fcitx5 for CJK.
- **Who:** Every non-US-English user.
- **How:**
  - **GNOME family:** `org.gnome.desktop.input-sources sources` (`[('xkb','de'),('ibus','mozc-jp')]`).
  - **KDE:** `kxkbrc` through `kwriteconfig6 --file kxkbrc --group Layout --key LayoutList`, then the D-Bus reconfigure call.
  - **Cinnamon:** `org.cinnamon.desktop.input-sources` / libgnomekbd keys.
  - **Xfce:** `xfconf-query -c keyboard-layout`.
  - **System-wide:** `localectl set-x11-keymap` (root, via the `org.freedesktop.locale1` polkit action). The layout list comes from `/usr/share/X11/xkb/rules/evdev.xml`.
- **Coverage/fallback:** Per-desktop backends. On tiling compositors, show the config snippet instead.
- **Root/risk:** Only the system layout needs root. Always keep at least one Latin layout so the user can type a password.
- **Effort:** M.

### 16. Raspberry Pi health panel
- **What:** "Power supply OK / Under-voltage detected now / Under-voltage happened since boot", throttling flags, SoC temperature and clock, plus read-only `config.txt` overlays.
- **Who:** Pi 4/5 owners (you already support them).
- **How:**
  - **Throttle flags:** `vcgencmd get_throttled`. Per the Raspberry Pi documentation, bits 0/1/2/3 mean under-voltage / ARM frequency capped / throttled / soft temperature limit right now, and bits 16–19 mean the same has occurred since boot.
  - **Config:** Read `/boot/firmware/config.txt` (Bookworm+) or `/boot/config.txt`.
  - **Temperature and clock:** `vcgencmd measure_temp` and `measure_clock arm`.
- **Coverage/fallback:** Raspberry Pi OS and distros shipping `vcgencmd`. Elsewhere, read `/sys/devices/platform/soc/soc:firmware/get_throttled` if present (Ubuntu on Pi; unverified on every image) and hide the panel otherwise.
- **Root/risk:** Read-only in 1.2. A later `dtoverlay` editor must back up `config.txt`, since a bad edit can stop the Pi from booting.
- **Effort:** S.

### 17. 2-in-1 and tablet: rotation lock, sensors, on-screen keyboard
- **What:** Rotation lock toggle, "Auto-brightness" toggle, tablet-mode status and an on-screen keyboard toggle.
- **Who:** Convertibles (Yoga, Spectre x360, Surface under linux-surface), handhelds.
- **How:**
  - **Sensors:** iio-sensor-proxy D-Bus `net.hadess.SensorProxy` (`HasAccelerometer`, `HasAmbientLight`).
  - **GNOME:** `org.gnome.settings-daemon.peripherals.touchscreen orientation-lock`.
  - **KDE:** KScreen auto-rotate per output via `kscreen-doctor output.X.rotation`.
- **Coverage/fallback:** Hide without an accelerometer.
- **Root/risk:** None.
- **Effort:** S.

### 18. Display: resolution, refresh rate, scaling, VRR, layout
- **What:** Replaces the "open your desktop's panel" link with a real page.
- **Who:** Everyone, but GNOME and KDE users already have good panels. The real gain is for Xfce, tiling compositors, and a consistent UI.
- **How:**
  - **GNOME:** `org.gnome.Mutter.DisplayConfig.GetCurrentState`, then `ApplyMonitorsConfig(serial, method, logical_monitors, props)`. Use method 1 (temporary) first and method 2 to persist after the user confirms.\[13\]\[37\] VRR and HDR properties exist on recent Mutter, so gate them by property presence.
  - **KDE:** `kscreen-doctor -j` (JSON) and `kscreen-doctor output.HDMI-A-1.mode.1920x1080@60 output.X.scale.1.25 output.X.vrrpolicy.automatic`.
  - **wlroots (Sway, Hyprland, river):** `wlr-randr` (wlr-output-management). Hyprland also offers `hyprctl keyword monitor`; niri offers `niri msg output`.
  - **X11:** `xrandr`.
- **Coverage/fallback:** Hide controls a backend doesn't support. Cinnamon and Xfce on X11 use xrandr, but their own daemons may override it on hotplug.
- **Root/risk:** None, but a wrong mode can leave a black screen. **Always** use a 15-second "Keep these settings?" auto-revert, and never persist before the user confirms.
- **Effort:** L (four backends, persistence differs per desktop). Learn from `gnome-monitor-config`, `gnome-randr-rust` and `wdisplays`.

### 19. Driver manager
- **What:** "Recommended drivers" for NVIDIA GPUs and Broadcom Wi-Fi, with one-click install.
- **Who:** NVIDIA owners, the most painful first-week problem on Linux.
- **How:**
  - **Ubuntu/Mint/Pop:** `ubuntu-drivers list --gpgpu` / `ubuntu-drivers install`.
  - **Fedora:** enable RPM Fusion, install `akmod-nvidia`.
  - **Arch:** `nvidia-open` or `nvidia` packages.
  - **openSUSE:** NVIDIA repository.
  - **Detection:** `lspci -nn` PCI IDs plus the in-use driver (`lspci -k`).
- **Coverage/fallback:** Per-distro recipes. Hide the page where no recipe exists.
- **Root/risk:**
  - **Secure Boot:** On Secure Boot systems, an unsigned module needs MOK enrolment at next boot. Detect this and warn clearly.
  - **Build check:** Always check the kernel headers and DKMS/akmod build result before reboot.
  - **Never do:** Never use the NVIDIA `.run` installer.
- **Effort:** L.

### 20. Swap, zram and hibernate readiness
- **What:** Shows the swap type and size (zram, partition, file). Lets the user resize zram. Explains why "Hibernate" isn't offered.
- **Who:** Low-RAM machines, and users wanting hibernate.
- **How:**
  - **Reading:** `swapon --show=NAME,TYPE,SIZE,USED,PRIO --bytes`, `zramctl` and `/sys/block/zram0/{disksize,comp_algorithm}`.
  - **Configuring zram:** Edit `/etc/systemd/zram-generator.conf` (zram-size, compression-algorithm), which Fedora uses by default.
  - **Hibernate readiness:** Check that swap ≥ RAM, that `resume=` is set or systemd's automatic resume detection applies, whether swap is encrypted, and Secure Boot lockdown (`/sys/kernel/security/lockdown`, which blocks hibernation in integrity mode).
- **Root/risk:** Root is needed. Never create or resize swap partitions. A swapfile on Btrfs needs special handling (`btrfs filesystem mkswapfile`).
- **Effort:** M.

### 21. Boot entries and kernels
- **What:** Lists installed kernels and boot entries, sets the default entry, offers "boot the previous kernel next time only", and removes old kernels safely.
- **Who:** Users bitten by a bad kernel update.
- **How:**
  - **systemd-boot:** `bootctl list --json=short`, `bootctl set-default`, `bootctl set-oneshot`.
  - **GRUB:** `grub-set-default`/`grub-reboot` (or `grub2-*` on Fedora/openSUSE), which require `GRUB_DEFAULT=saved`.
  - **Fedora:** `grubby --default-kernel`.
  - **Kernel removal:** Through the package manager only, never the newest or running kernel.
- **Root/risk:** Root is needed, and there's real boot risk. Never edit `grub.cfg` directly, always keep two kernels, and prefer "one-shot" over "set default".
- **Effort:** M.

### 22. Wake-on-LAN
- **What:** "Allow this PC to be woken over the network" toggle, with the MAC shown.
- **Who:** Desktops, home servers and mini PCs.
- **How:** `nmcli connection modify <wired> 802-3-ethernet.wake-on-lan magic`. Check support with `ethtool <if>` ("Supports Wake-on: g"). The BIOS must also allow it, so show that hint.
- **Root/risk:** Through NetworkManager polkit. Safe.
- **Effort:** S.

### 23. Gaming status
- **What:** Shows whether GameMode is installed and active, and helps enable MangoHud.
- **Who:** Gamers. Linux was 4.52% of Valve's April 2026 Steam survey, down from a record 5.33% in March.
- **How:**
  - **GameMode:** D-Bus `com.feralinteractive.GameMode` (`ClientCount`).
  - **MangoHud:** Either set `MANGOHUD=1` in `~/.config/environment.d/` (global, so warn that it affects all Vulkan apps), or use per-game Steam launch options, which you can't safely edit while Steam runs. Treat Steam integration as guidance only.
- **Root/risk:** None.
- **Effort:** S.

### 24. User accounts
- **What:** Add, remove and rename users, change account type (admin/standard), set an avatar, enable auto-login.
- **Who:** Shared family PCs.
- **How:** AccountsService D-Bus `org.freedesktop.Accounts` (`CreateUser`, `DeleteUser`, `User.SetAccountType`, `SetIconFile`, `SetAutomaticLogin`), which uses its own polkit actions and is present on GNOME, KDE, Cinnamon and Mint.
- **Root/risk:** Never allow removing the last admin or the current user. Confirm before deleting home folders.
- **Effort:** M.

### 25. Fingerprint enrolment
- **What:** Enrol, list and delete fingerprints for login and sudo.
- **Who:** Business laptops (ThinkPad, Dell Latitude, Framework) with supported readers. Hardware-specific: many Goodix/Elan readers lack libfprint drivers.
- **How:** fprintd D-Bus `net.reactivated.Fprint.Manager.GetDefaultDevice`, `Device.Claim`/`EnrollStart`/`ListEnrolledFingers`. Enabling PAM is distro-specific (`authselect enable-feature with-fingerprint` on Fedora, `pam-auth-update` on Debian/Ubuntu).
- **Root/risk:** Editing PAM can lock users out, so only use the distro tools and never hand-edit `/etc/pam.d`.
- **Effort:** M.

## Quick Wins (under a day each)

- **Battery extras:** Show `charge_behaviour` (`auto`/`inhibit-charge`/`force-discharge`) where present, with a "Charge to 100% once" button for ThinkPad, cros-ec and Dell.
- **Charge-limit verification:** Re-read the threshold 5 seconds after writing and show "Your laptop ignored this value" (ASUS models that accept only 40/60/80).\[5\]
- **Hardware security summary:** Secure Boot and LUKS read-only lines in About (feature 5, first half).
- **Boot time:** A "Startup took N s" line in About with a "Details" link (feature 6).
- **Failed-services badge:** A red dot on the System page when `systemctl --failed` isn't empty.
- **NVMe wear line:** Under each drive in Storage (`percent_used`).
- **Metered toggle:** On the Wi-Fi details sheet.
- **Pi under-voltage banner:** On Overview when `get_throttled` bit 0 or 16 is set.
- **Kernel taint explanation:** Read `/proc/sys/kernel/tainted` and decode the bits (proprietary module, out-of-tree, overdrive) into the help report.
- **AMD GPU power cap:** A read-only display of `hwmon/power1_cap` and `power1_cap_max`.
- **Platform profile visibility:** When power-profiles-daemon is absent, show `/sys/firmware/acpi/platform_profile` choices as the Power mode backend.

## Things NOT to Build

| Idea | Why not |
|---|---|
| CPU undervolting (Intel MSR 0x150, AMD Curve Optimizer) | Intel locks it on most CPUs since the Plundervolt mitigations; needs `msr` writes, often blocked by kernel lockdown under Secure Boot; unstable values cause silent data corruption. At most, show "Undervolting: locked/unavailable". |
| Raw EC register writes (`ec_sys write_support=1`, `acpi_call`) | Vendor-, model- and firmware-specific; a wrong byte can disable fans or brick charging. Only use mainline or well-maintained driver attributes. |
| Forcing Super I/O drivers (`it87 force_id`, `acpi_enforce_resources=lax`) | The ACPI firmware may access the same chip at the same time; out-of-tree `it87` builds break on kernel updates. Support `nct6775`/`it87` only when already loaded with writable `pwmX_enable`. |
| AMD GPU voltage/clock editing by default (`pp_od_clk_voltage`) | Needs a kernel parameter (`amdgpu.ppfeaturemask` overdrive bit 0x4000). The Arch Wiki warns that setting all bits "may enable unstable features" and that wrong values "might instantly cause fatal hardware damage"; kernels 6.13+ log that overdrive should be disabled before reporting bugs.\[38\]\[39\] Leave this to LACT/CoreCtrl; offer only power-cap and performance-level controls. |
| RAPL power-limit writes (`constraint_*_power_limit_uw`) | Firmware and EC often override them; on some laptops they interact badly with thermal daemons (thermald). Use vendor firmware-attributes PPT instead, which have firmware-provided min/max. |
| RGB lighting (OpenRGB-style) | Many controllers sit on SMBus/i2c, which risks writing to SPD/RAM EEPROM, a known way to brick RAM RGB. Detect OpenRGB and link to it. |
| Partitioning, resizing, formatting system disks | High data-loss risk; GNOME Disks and KDE Partition Manager already do it well. Keep "format removable drive" at most. |
| Snapshot restore/rollback in-app | Restore semantics differ per tool and a wrong restore can stop the system from booting; hand off to Timeshift/Snapper. |
| Secure Boot key or MOK management | Ends in firmware UI anyway; mistakes stop the system from booting. |
| Hand-editing GRUB/kernel command lines generally | Distro-specific regeneration (`update-grub`, `grub2-mkconfig`, `grubby`, `kernelstub`, UKIs); one bad edit stops the system from booting. |
| Flatpak as the primary package | A Flatpak can't use `pkexec` or reach host sysfs/systemd without `--talk-name=org.freedesktop.Flatpak` and host-spawn, which Flathub review treats as a sandbox escape. The result would be a worse app that still needs the host. |
| A custom root daemon for scheduled tasks or notifications | Violates your rule; the systemd user units and polkit model already cover persistence. |

## Improvements to Existing Features

**1. Charge limits for vendors that don't use `charge_control_end_threshold`** (top priority). Implement a backend chain in this order:

| Backend | Detect | Write | Notes |
|---|---|---|---|
| Generic numeric | `BAT*/charge_control_end_threshold` (+ `_start_`) | value | ThinkPad start 0–99; some ASUS accept only 40/60/80; read back |
| `charge_types` (6.17+) | `BAT*/charge_types` lists `Long_Life` | `Long_Life` / `Standard` | Lenovo IdeaPad/ThinkBook "conservation mode" (fixed ~60–80%, model-dependent, can't be read in Linux). After hibernate the driver can report "both [Fast] and [Long_Life] are enabled" and refuse reads; re-write `Long_Life` after resume. Rapid Charge (`Fast`) support was queued for 6.19 and is mutually exclusive with conservation. |
| Legacy IdeaPad | `…/VPC2004:00/conservation_mode` | 0/1 | Kernels < 6.17; deprecated |
| Dell | `charge_types` contains `Custom` | set `Custom`, then start (50–95) / end (55–100), start ≤ end − 5 | `dell_laptop`, 6.12+; fails if BIOS admin password set, so explain that |
| Huawei | `/sys/devices/platform/huawei-wmi/charge_control_thresholds` | `"start end"` | MateBooks |
| LG Gram | `/sys/devices/platform/lg-laptop/battery_care_limit` | 80/100 | fixed values |
| MSI | msi-ec `power_supply` thresholds (mainline since 6.4) | value | EC-firmware allow-list\[40\]\[41\] |
| Apple (Asahi) | `macsmc-battery/charge_control_end_threshold` | 80/100 | start is forced |
| Framework | `cros_charge-control` loaded | value | Needs `probe_with_fwk_charge_control=1` and conflicts with `framework_tool`; TLP reports that recent EC firmware broke it. Show "Set the limit in BIOS setup (Framework)" when unreliable. Treat this as unverified per model. |

Also re-apply on resume (ASUS and Huawei reset on power-on or resume, per TLP), and show "fixed by firmware" when the hardware only offers on/off.\[5\] UPower now has `ChargeThresholdSupported`/`EnableChargeThreshold` with `charge_types` support.\[7\]\[42\] Using it where available keeps you consistent with GNOME and KDE.

**2. Fan control on desktops.**
- **When `nct6775` is loaded:** Show a fan-curve editor for `pwmX_auto_point*` where present, or a software curve applied by a small systemd unit ("fan curve service") that you generate. That isn't a custom daemon in spirit, but say so clearly in the UI and keep it optional.
- **Safety:** Clamp the minimum PWM at 20–30%, add a "100% if any sensor > 90 °C" failsafe, and always restore `pwmX_enable=2` (automatic) on uninstall.
- **Mapping:** Label "which fan is which" through a guided spin-up test.
- **AIO coolers:** Detect `liquidctl` and show status. Don't drive pumps.
- **Laptops with firmware fan profiles:** `lenovo-wmi-other` exposes `fanX_target`, `asus-wmi` exposes `pwmN_auto_point` fan curves, and `msi-ec` has `fan_mode`.\[27\]\[40\]

**3. AMD GPU control.** Beyond `power_dpm_force_performance_level`:
- Add a power cap slider (`hwmon/power1_cap` within `power1_cap_min/max`).
- Add `pp_power_profile_mode` (3D_FULL_SCREEN, POWER_SAVING, COMPUTE…).
- On RDNA3+ cards, add fan-curve control via `gpu_od/fan_ctrl/fan_curve` when present.
- Clock or voltage overdrive should only be an "advanced, I accept the risk" toggle that explains the kernel parameter, never auto-set. LACT reports that RX 9000 cards need kernel 6.14+.\[39\]
- NVIDIA: `nvidia-smi -pl` power limit (root, within the reported min/max).

**4. Power mode backend.** Fedora and some others ship `tuned-ppd` instead of power-profiles-daemon, so make sure your detection treats the `net.hadess.PowerProfiles`/`org.freedesktop.UPower.PowerProfiles` D-Bus name as the contract, not the binary name. With multiple platform-profile handlers (6.14+), show the per-handler class entries for transparency.\[2\]

**5. CPU governor persistence.** It currently resets on reboot. Persist it through the same small systemd unit as the charge limit. Hide the governor entirely on `intel_pstate`/`amd-pstate-epp` active mode (only `performance`/`powersave` exist there) in favour of EPP (feature 9).

**6. Desktop coverage for look-and-feel.** This is the cheapest path past GNOME-only gsettings, ranked by likely user base:
1. **GNOME family:** Already done.
2. **KDE Plasma 6:** Highest value next. Covers Kubuntu, openSUSE, Fedora KDE, Bazzite and the SteamOS desktop.
   - **Settings:** `kwriteconfig6`/`kreadconfig6` on `kdeglobals` and `kwinrc`.
   - **Applying:** `plasma-apply-colorscheme`, `plasma-apply-lookandfeel` and `qdbus6 org.kde.KWin /KWin reconfigure`.
   - **Night light:** `kwinrc [NightColor]`.
3. **Cinnamon:** The same gsettings mechanism with `org.cinnamon.*` schemas (`org.cinnamon.desktop.interface`, `org.cinnamon.theme`). Mostly a key-mapping table, so very cheap for Mint's large user base.
4. **Xfce:** `xfconf-query -c xsettings -p /Net/ThemeName`, `-c xfwm4`, `-c xfce4-power-manager`. Cheap.
5. **COSMIC:** Config lives in per-component versioned files under `~/.config/cosmic/` (structure from memory, unverified). Wait for API stability; Epoch 1 point releases were still frequent through 2026.\[43\]\[44\]
6. **Hyprland/Sway/niri:** Don't edit their config files. Offer runtime-only changes (`hyprctl keyword`, `swaymsg`, `niri msg`) and "copy this line into your config" helpers. Expose hardware pages fully, which is what these users want from you.

KDE Plasma 6.8 shipped in October 2026 as Wayland-only (Heise: it "logs its users exclusively into a Wayland session"). GNOME's own "What's New for Developers in GNOME 49" says the dedicated X11 session "has been disabled by default" (it can still be enabled as a build option), and the X11 code was removed in GNOME 50. Prioritise Wayland paths.

**7. Accessibility of the app itself.** Gio has no AT-SPI output on Linux.\[16\] Options:
- **(a)** Implement a minimal AT-SPI2 bridge over D-Bus with godbus, mapping Gio's `semantic` tree (Button, CheckBox, Switch, Editor, labels) to `org.a11y.atspi.Accessible`/`Action`.\[15\] This is L effort but the only Go-native path.
- **(b)** Contribute that bridge upstream to Gio.
- **(c)** At minimum: full keyboard navigation, visible focus rings, honouring the system text-scale and high-contrast settings, and saying honestly in the README that screen readers aren't supported yet.

**8. Hibernate.** Show *why* it's unavailable (no swap, swap smaller than RAM, Secure Boot lockdown, encrypted swap without resume) instead of just hiding it.

## Competing and Adjacent Tools: What They Do That Linux Centre Doesn't

| Tool | Notable capability you lack |
|---|---|
| GNOME Settings | Display layout/scaling/HDR, printers, users, keyboard layouts and input sources, online accounts, sharing (RDP, file sharing), device security (HSI) page |
| KDE System Settings | Per-display VRR/HDR/ICC profiles, kscreen layouts, KDE Connect, fine-grained energy profiles (PowerDevil), keyboard layouts per app |
| Linux Mint tools | Driver Manager, System Reports (crash and info reports), Timeshift integration, update policy levels, kernel selection in Update Manager |
| Ubuntu | `ubuntu-drivers`, Livepatch status, Pro/ESM status, "Software & Updates" repository and kernel options |
| Stacer / BleachBit | Deep app-specific cleaners (BleachBit); you already cover cleanup, so skip the rest |
| TLP / TLPUI, auto-cpufreq | Per-AC/battery profiles, USB/PCIe runtime PM, the widest charge-threshold vendor coverage (copy their table, not their daemon) |
| CoreCtrl, LACT, GreenWithEnvy | GPU fan curves, power caps, overclock/undervolt profiles, per-app profiles |
| Mission Center, Resources | Per-process GPU/disk/network usage, per-app (cgroup) grouping, GPU engine graphs |
| GNOME Disks, Timeshift | SMART details and self-tests, partitioning, benchmarking, image creation; scheduled snapshots and restore |
| asusctl / ROG Control Center | Aura RGB, fan curves, PPT sliders, MUX, AniMe Matrix, per-profile settings |
| Slimbook Battery, Tuxedo Control Center, System76 Power | Vendor profiles bundling CPU/GPU/fan/charging; Tuxedo fan tables; System76 graphics switching and charge thresholds |
| Framework tooling (`framework_tool`) | Native Framework charge limit, LED and EC info (the reliable path today) |
| GNOME Firmware / fwupd | Downgrade/reinstall firmware, HSI security report |
| Windows 11 Settings | Display, printers, accounts, VPN, storage health, troubleshooters, device security, recovery points |
| Lenovo Vantage, Armoury Crate | Battery conservation/rapid charge, performance modes, fan/PPT, GPU mode, warranty and driver updates |
| macOS System Settings | Unified battery health and "optimised charging", display arrangement, printers, users, privacy permissions per app |

## Distribution and UX

- **Packaging:** Keep the portable tarball as the primary format. Add an AUR `-bin` package, and `.deb`/`.rpm` built with GoReleaser/nfpm (same binary, plus a polkit policy file so the prompt says "Linux Centre" instead of a generic pkexec message). AppImage adds little over your tarball. Skip Flatpak (see "Not to build").
- **Auto-update:** The "no network calls" promise matters. Make update checks opt-in, check a signed release manifest, and let distro packages update through their own manager.
- **Tray/background mode:** An opt-in user-session process using StatusNotifierItem over D-Bus doesn't violate the no-*root*-daemon rule, but it is a background process, so label it as such. GNOME needs the AppIndicator extension (Ubuntu ships it; Fedora doesn't). Use it for charge-limit reminders, SMART warnings and failed-unit alerts.
- **CLI mode:** `linux-centre get battery.charge-limit`, `set power.mode balanced`, `report --redact`. This is cheap given your existing backends and useful for forum helpers.
- **i18n:** Use gettext-style catalogs (e.g. `golang.org/x/text/message` or go-i18n) with Weblate. Plain-language strings are the product, so start early.

## Suggested Roadmap

**1.2: "Trust & battery" (4–6 weeks)**
- Charge-limit backend chain (`charge_types`, Dell, Huawei, LG, Framework fallback, read-back verification, resume re-apply)
- Drive health (udisks2), Security status, Startup time, failed-services badge
- "Get help" redacted report and `--report` CLI flag
- Keyboard backlight (UPower), lid/power-button actions, Wake-on-LAN, metered and VPN import
- EPP selector + package power; Pi health panel; quick wins list

**1.3: "Hardware breadth" (8–10 weeks)**
- Vendor laptop hub (firmware-attributes generic UI, platform-profile class, ideapad/msi-ec extras, MUX with confirmation)
- Sleep doctor; DDC/CI brightness with guided setup
- AMD GPU power cap and profile mode; desktop fan curves for writable `nct6775`/`it87` with failsafes
- KDE Plasma 6, Cinnamon and Xfce look-and-feel backends; keyboard layouts and input methods
- Printers (CUPS/IPP Everywhere); snapshots status + "create restore point"
- deb/rpm/AUR packages; translations infrastructure

**2.0: "Full settings replacement" (a quarter or more)**
- Display layout/refresh/scaling/VRR across Mutter, KScreen, wlroots and X11 with auto-revert
- Driver manager (Ubuntu family, Fedora + RPM Fusion, Arch, openSUSE)
- User accounts, fingerprint enrolment, boot entries and kernels, swap/zram and hibernate readiness
- Problem explainer with community-maintained rules
- Optional tray/notification mode; full CLI
- AT-SPI accessibility bridge (or upstream Gio contribution)

## Caveats

- **Kernel versions:** Kernel-version claims come from the Arch Wiki (asus-armoury in 6.19), TLP documentation (charge_types 6.17, dell_laptop 6.12, cros_charge-control), the platform_profile pull request for 6.14 and patch archives. Some 2026 items are **patch series, not confirmed merges**: the ASUS PPT "requires_fan_curve" gating, amd-pstate dynamic EPP and Legion Go fan patches. Detect features at runtime instead of hard-coding versions.
- **Interfaces not re-verified here:** AccountsService, fprintd, CUPS/lpadmin, iio-sensor-proxy, Snapper/Timeshift CLIs, fwupd HSI JSON, NetworkManager `dns-over-tls`, COSMIC config paths and `kscreen-doctor` syntax come from well-known documentation that wasn't re-fetched. Test them against current releases.
- **Hardware-specific behaviour (verify per model):** ASUS threshold quirks, Lenovo fixed conservation level, Dell BIOS-password block, Framework EC firmware breakage, `lenovo-wmi-other` reading 0, DDC/CI monitor support, s2idle residency counters, and RX 9000 overdrive requirements.
- **Market-share data:** Desktop shares are weak, and secondary sources contradict each other.\[18\]\[19\] The desktop ranking above is based on distro defaults, not measured usage.
- **Gio accessibility:** Based on Gio's own statements (Android-only) and the absence of accessibility work through v0.10.3.\[15\]\[16\] A newer unpublished change can't be ruled out.

## Sources

1. [Platform Profile Selection (e.g. /sys/firmware/acpi/platform\_profile) — The Linux Kernel documentation](https://docs.kernel.org/userspace-api/sysfs-platform_profile.html)
2. [\[GIT PULL\] platform-drivers-x86 for v6.14-1 — Linux x86 Platform Driver Development](https://www.spinics.net/lists/platform-driver-x86/msg50551.html)
3. [asusctl - ArchWiki](https://wiki.archlinux.org/title/Asusctl)
4. [ASUS Armoury driver — Grokipedia](https://grokipedia.com/page/ASUS_Armoury_driver)
5. [Battery Care Vendor Specifics — TLP 1.11.0 documentation](https://linrunner.de/tlp/settings/bc-vendors.html)
6. [Battery charge limit: "Apply to Hardware" falsely reports success when no writable sysfs threshold exists (Lenovo IdeaPad uses charge\_types/Long\_Life) · Issue #3278 · duxlabs-dev/dux-shell · GitHub](https://github.com/duxlabs-dev/dux-shell/issues/3278)
7. [Jelly's blog](https://vdwaa.nl/charge-types-api-upower.html)
8. [feat(sysinfo): Linux disk SMART health through udisks2 (#1631) by mgradwohl · Pull Request #1679 · mgradwohl/tasksmack · GitHub](https://github.com/mgradwohl/tasksmack/pull/1679)
9. [org.freedesktop.UDisks2.Drive.Ata: UDisks Reference Manual](https://storaged.org/doc/udisks2-api/latest/gdbus-org.freedesktop.UDisks2.Drive.Ata.html)
10. [org.freedesktop.UDisks2.NVMe.Controller: UDisks Reference Manual](https://storaged.org/doc/udisks2-api/latest/gdbus-org.freedesktop.UDisks2.NVMe.Controller.html)
11. [\[FEAT\] PhysicalDisk: opt-in drive health (NVMe wear / available spare / SMART critical warning) · Issue #2726 · fastfetch-cli/fastfetch · GitHub](https://github.com/fastfetch-cli/fastfetch/issues/2726)
12. [Revisit SMART failure notifications · Issue #726 · starlit-os/krytis · GitHub](https://github.com/starlit-os/krytis/issues/726)
13. [Forcing external display only on Ubuntu login - Lukasz Kups](https://lukaszkups.net/notes/forcing-external-display-only-on-ubuntu-login/)
14. [Accessible immediate-mode GUIs - Brainstorming - Ziggit](https://ziggit.dev/t/accessible-immediate-mode-guis/12210)
15. [semantic package - gioui.org/io/semantic - Go Packages](https://pkg.go.dev/gioui.org/io/semantic)
16. [Sponsor @gioui on GitHub Sponsors · GitHub](https://github.com/sponsors/gioui)
17. <https://lobste.rs/s/unfzzz/gui_with_gio>
18. [Linux desktop environments are dying, and KDE and GNOME killed them](https://www.howtogeek.com/linux-des-are-experiencing-an-extinction-event-kde-gnome-are-to-blame/)
19. [Linux desktop environments are dying, and KDE and GNOME killed them](https://tech.yahoo.com/computing/articles/linux-desktop-environments-dying-kde-153016320.html)
20. [Wayland vs Xorg Adoption Trends Statistics 2026](https://commandlinux.com/statistics/wayland-vs-xorg-adoption-trends/)
21. [CPU frequency scaling - ArchWiki](https://wiki.archlinux.org/title/CPU_frequency_scaling)
22. [GitHub - Hekel1989/amdpstate-configuration: AMD P-State and AMD P-State EPP Scaling Driver Configuration Guide · GitHub](https://github.com/Hekel1989/amdpstate-configuration)
23. [amd-pstate CPU Performance Scaling Driver — The Linux Kernel documentation](https://docs.kernel.org/admin-guide/pm/amd-pstate.html)
24. [\[PATCH v6 1/5\] cpufreq/amd-pstate: Add dynamic energy performance preference](https://lkml.iu.edu/hypermail/linux/kernel/2603.3/11247.html)
25. [Framework 16 s2idle and deep standby - Linux - Framework Community](https://community.frame.work/t/framework-16-s2idle-and-deep-standby/50704)
26. [Power management/Suspend and hibernate - ArchWiki](https://wiki.archlinux.org/title/Power_management/Suspend_and_hibernate)
27. [Kernel](https://www.kernel.org/doc/Documentation/wmi/devices/lenovo-wmi-other.rst)
28. [\[PATCH v13 0/7\] lenovo-wmi: Add fixes and enhancement](https://ratatoskr.run/platform-driver-x86/2026/05/9001908/t)
29. [\[PATCH 0/2\] asus-armoury: gate PPT writes on...](https://ratatoskr.run/platform-driver-x86/2026/05/8994040/t)
30. [\[PATCH v3 0/1\] asus-armoury: gate PPT writes...](https://ratatoskr.run/platform-driver-x86/2026/05/17001397/t)
31. [Report: lenovo\_wmi\_other FW attributes always read 0](https://ratatoskr.run/platform-driver-x86/2026/02/14878753/t)
32. [GitHub - daitj/gnome-display-brightness-ddcutil: Display brightness slider for gnome shell using ddcutil backend · GitHub](https://github.com/daitj/gnome-display-brightness-ddcutil)
33. [GitHub - unpins/ddcutil: ddcutil as a single self-contained binary · GitHub](https://github.com/unpins/ddcutil)
34. [GitHub - Tim-van-Oudheusden/gnome-display-brightness-ddcutil: GNOME Shell extension: brightness sliders for your external monitors, using ddcutil · GitHub](https://github.com/Tim-van-Oudheusden/gnome-display-brightness-ddcutil)
35. [How to enable ddc brightness control? (i2c permissions) - Help - NixOS Discourse](https://discourse.nixos.org/t/how-to-enable-ddc-brightness-control-i2c-permissions/20800)
36. [DDC/CI monitor control on Linux](https://blog.tcharles.fr/ddc-ci-screen-control-on-linux/)
37. [gnome-randr - crates.io: Rust Package Registry](https://crates.io/crates/gnome-randr)
38. [AMDGPU - ArchWiki](https://wiki.archlinux.org/title/AMDGPU)
39. [The Ultimate Guide to GPU Overclocking on Linux: NVIDIA, AMD](https://www.heatware.net/linux/how-to-overclock-gpu/)
40. [GitHub - MControlSuite/msi-ec: Linux module (driver) to expose msi laptops features · GitHub](https://github.com/BeardOverflow/msi-ec)
41. [msi-ec/msi-ec.c at main · MControlSuite/msi-ec · GitHub](https://github.com/BeardOverflow/msi-ec/blob/main/msi-ec.c)
42. [Charge threshold toggle hidden on charge\_types-only laptops (e.g. Lenovo ideapad conservation mode) · Issue #3 · AROICE-HQ/omarchy-battery · GitHub](https://github.com/AROICE-HQ/omarchy-battery/issues/3)
43. [System76 Blog](https://blog.system76.com/post/cosmic-1-0-8-released/)
44. [What Is COSMIC Desktop and Should You Switch to It?](https://www.fosslinux.com/162319/cosmic-desktop-what-it-is-should-you-switch.htm)
