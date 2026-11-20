package sys

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"time"
)

type PackageUpdate struct {
	Name    string
	Version string
	Source  string // "System", "Flatpak", "Snap", "Firmware"
}

// aptLock makes apt wait for an automatic update running in the background
// instead of failing straight away with "Could not get lock". Older apt
// versions ignore the unknown option.
const aptLock = "-o DPkg::Lock::Timeout=120 "

// IsImageBased reports whether the OS is an rpm-ostree image (Fedora
// Silverblue, Kinoite, Bazzite, ...), where dnf must not touch the system.
func IsImageBased() bool { return fileExists("/run/ostree-booted") && Has("rpm-ostree") }

// PackageManager returns the distro's native package manager.
func PackageManager() string {
	if IsImageBased() {
		return "rpm-ostree"
	}
	for _, pm := range []string{"apt-get", "dnf", "pacman", "zypper", "xbps-install"} {
		if Has(pm) {
			return pm
		}
	}
	return ""
}

func PackageManagerName() string {
	switch PackageManager() {
	case "apt-get":
		return "APT"
	case "dnf":
		return "DNF"
	case "pacman":
		return "Pacman"
	case "zypper":
		return "Zypper"
	case "xbps-install":
		return "XBPS"
	case "rpm-ostree":
		return "rpm-ostree"
	}
	return ""
}

// RefreshPackageLists downloads fresh metadata (needs root on most distros).
func RefreshPackageLists(onLine func(string)) error {
	if Has("fwupdmgr") {
		// Firmware metadata; fine to fail when offline or not allowed.
		RunTimeout(time.Minute, "fwupdmgr", "refresh", "--no-unreported-check")
	}
	switch PackageManager() {
	case "apt-get":
		return RunRootStream("apt-get "+aptLock+"update", onLine)
	case "zypper":
		return RunRootStream("zypper -n refresh", onLine)
	case "xbps-install":
		return RunRootStream("xbps-install -S", onLine)
	}
	return nil // dnf, checkupdates and rpm-ostree refresh on their own
}

// AvailableUpdates lists pending updates from every package source.
func AvailableUpdates() ([]PackageUpdate, error) {
	var ups []PackageUpdate
	var firstErr error
	switch PackageManager() {
	case "apt-get":
		out, err := RunTimeout(60*time.Second, "apt", "list", "--upgradable")
		if err != nil && out == "" {
			firstErr = err
		}
		ups = append(ups, parseAptUpgradable(out)...)
	case "dnf":
		// Exit code 100 means "updates available", so the error is ignored.
		out, _ := RunTimeout(3*time.Minute, "dnf", "-q", "check-update")
		ups = append(ups, parseDnfCheckUpdate(out)...)
	case "pacman":
		var out string
		if Has("checkupdates") {
			// Uses a private copy of the database, so it is always fresh.
			out, _ = RunTimeout(3*time.Minute, "checkupdates")
		} else {
			// Without pacman-contrib only the local database can be read;
			// it is as fresh as the last "pacman -Sy".
			out, _ = RunTimeout(time.Minute, "pacman", "-Qu")
		}
		ups = append(ups, parsePacmanUpdates(out)...)
	case "zypper":
		out, _ := RunTimeout(3*time.Minute, "zypper", "-q", "lu")
		for _, l := range strings.Split(out, "\n") {
			f := strings.Split(l, "|")
			if len(f) >= 5 && strings.TrimSpace(f[0]) == "v" {
				ups = append(ups, PackageUpdate{Name: strings.TrimSpace(f[2]), Version: strings.TrimSpace(f[4]), Source: "System"})
			}
		}
	case "xbps-install":
		// -n: dry run, -M: in-memory repo sync, so no root is needed.
		out, _ := RunTimeout(3*time.Minute, "xbps-install", "-Mun")
		for _, l := range strings.Split(out, "\n") {
			f := strings.Fields(l)
			if len(f) >= 2 && f[1] == "update" {
				name, ver := splitPkgver(f[0])
				ups = append(ups, PackageUpdate{Name: name, Version: ver, Source: "System"})
			}
		}
	case "rpm-ostree":
		out, err := RunTimeout(3*time.Minute, "rpm-ostree", "upgrade", "--check")
		if err == nil && strings.Contains(out, "AvailableUpdate") {
			ver := ""
			for _, l := range strings.Split(out, "\n") {
				if k, v, ok := strings.Cut(strings.TrimSpace(l), ":"); ok && k == "Version" {
					ver = strings.TrimSpace(v)
				}
			}
			ups = append(ups, PackageUpdate{Name: "New system image", Version: ver, Source: "System"})
		}
	}
	if Has("flatpak") {
		out, err := RunTimeout(2*time.Minute, "flatpak", "remote-ls", "--updates", "--columns=name,application,version")
		if err == nil {
			for _, l := range strings.Split(out, "\n") {
				f := strings.Split(l, "\t")
				if len(f) >= 2 && f[0] != "" {
					u := PackageUpdate{Name: f[0], Source: "Flatpak"}
					if len(f) >= 3 {
						u.Version = f[2]
					}
					ups = append(ups, u)
				}
			}
		}
	}
	if Has("snap") {
		out, err := RunTimeout(time.Minute, "snap", "refresh", "--list")
		if err == nil {
			lines := strings.Split(out, "\n")
			for _, l := range lines[min(1, len(lines)):] {
				f := strings.Fields(l)
				if len(f) >= 2 {
					ups = append(ups, PackageUpdate{Name: f[0], Version: f[1], Source: "Snap"})
				}
			}
		}
	}
	ups = append(ups, FirmwareUpdates()...)
	return ups, firstErr
}

func parseAptUpgradable(out string) []PackageUpdate {
	var ups []PackageUpdate
	for _, l := range strings.Split(out, "\n") {
		// name/suite version arch [upgradable from: x]
		if !strings.Contains(l, "[upgradable") {
			continue
		}
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		ups = append(ups, PackageUpdate{Name: strings.SplitN(f[0], "/", 2)[0], Version: f[1], Source: "System"})
	}
	return ups
}

func parseDnfCheckUpdate(out string) []PackageUpdate {
	var ups []PackageUpdate
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, " ") || strings.HasPrefix(l, "Obsoleting") {
			continue
		}
		f := strings.Fields(l)
		if len(f) == 3 {
			dot := strings.LastIndex(f[0], ".")
			if dot <= 0 {
				continue
			}
			ups = append(ups, PackageUpdate{Name: f[0][:dot], Version: f[1], Source: "System"})
		}
	}
	return ups
}

func parsePacmanUpdates(out string) []PackageUpdate {
	var ups []PackageUpdate
	for _, l := range strings.Split(out, "\n") {
		// "name old -> new", optionally followed by "[ignored]".
		f := strings.Fields(l)
		if len(f) >= 4 && f[2] == "->" {
			ups = append(ups, PackageUpdate{Name: f[0], Version: f[3], Source: "System"})
		}
	}
	return ups
}

// splitPkgver splits an XBPS "name-1.2.3_1" into name and version.
func splitPkgver(s string) (string, string) {
	i := strings.LastIndex(s, "-")
	if i <= 0 {
		return s, ""
	}
	return s[:i], s[i+1:]
}

// InstallUpdates upgrades every package source except firmware, streaming
// the package managers' output. Firmware has its own button because
// flashing it is a different kind of decision.
func InstallUpdates(onLine func(string)) error {
	var script string
	switch PackageManager() {
	case "apt-get":
		script = "DEBIAN_FRONTEND=noninteractive apt-get -y " + aptLock + "-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold full-upgrade"
	case "dnf":
		script = "dnf -y upgrade"
	case "pacman":
		script = "pacman -Syu --noconfirm"
	case "zypper":
		script = "zypper -n update"
	case "xbps-install":
		// xbps has to update itself first when a new version is out.
		script = "xbps-install -Syu xbps && xbps-install -yu"
	case "rpm-ostree":
		script = "rpm-ostree upgrade"
	}
	if Has("snap") {
		if script != "" {
			script += " && "
		}
		script += "snap refresh"
	}
	var err error
	if script != "" {
		err = RunRootStream(script, onLine)
		if errors.Is(err, ErrAuthCancelled) {
			return err
		}
	}
	if Has("flatpak") {
		onLine("")
		onLine("Updating Flatpak apps…")
		if e := runUserStream(onLine, "flatpak", "update", "-y", "--noninteractive"); e != nil && err == nil {
			err = e
		}
	}
	return err
}

func runUserStream(onLine func(string), name string, args ...string) error {
	script := Quote(name)
	for _, a := range args {
		script += " " + Quote(a)
	}
	return runShellStream(script, onLine)
}

// RebootRequired reports whether installed updates need a restart.
func RebootRequired() bool {
	// Debian and Ubuntu.
	if fileExists("/run/reboot-required") || fileExists("/var/run/reboot-required") {
		return true
	}
	// rpm-ostree stages the new image for the next boot.
	if IsImageBased() {
		if out, err := Run("rpm-ostree", "status", "--json"); err == nil {
			var st struct {
				Deployments []struct {
					Booted bool `json:"booted"`
					Staged bool `json:"staged"`
				} `json:"deployments"`
			}
			if json.Unmarshal([]byte(out), &st) == nil {
				for _, d := range st.Deployments {
					if d.Staged {
						return true
					}
				}
			}
		}
		return false
	}
	// Arch, Fedora, openSUSE and others remove the running kernel's modules
	// when a new kernel is installed; until a restart, plugging in a new
	// device may fail.
	if rel := ReadFile("/proc/sys/kernel/osrelease"); rel != "" {
		for _, base := range []string{"/usr/lib/modules", "/lib/modules"} {
			if dirExists(base) {
				return !dirExists(filepath.Join(base, rel))
			}
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Firmware (fwupd / LVFS)
// ---------------------------------------------------------------------------

// HasFirmwareUpdater reports whether fwupd is installed.
func HasFirmwareUpdater() bool { return Has("fwupdmgr") }

// FirmwareUpdates lists devices with newer firmware on the LVFS.
func FirmwareUpdates() []PackageUpdate {
	if !Has("fwupdmgr") {
		return nil
	}
	out, _ := RunTimeout(90*time.Second, "fwupdmgr", "get-updates", "--json", "--no-unreported-check", "--no-metadata-check")
	return parseFwupd(out)
}

func parseFwupd(out string) []PackageUpdate {
	i := strings.Index(out, "{")
	if i < 0 {
		return nil
	}
	var d struct {
		Devices []struct {
			Name     string
			Releases []struct{ Version string }
		}
	}
	if json.Unmarshal([]byte(out[i:]), &d) != nil {
		return nil
	}
	var ups []PackageUpdate
	for _, dev := range d.Devices {
		if len(dev.Releases) == 0 {
			continue
		}
		ups = append(ups, PackageUpdate{Name: dev.Name, Version: dev.Releases[0].Version, Source: "Firmware"})
	}
	return ups
}

// InstallFirmware flashes every pending firmware update. fwupd asks for
// permission through polkit itself and refuses on low battery.
func InstallFirmware(onLine func(string)) error {
	return runUserStream(onLine, "fwupdmgr", "update", "--assume-yes", "--no-reboot-check", "--no-unreported-check")
}
