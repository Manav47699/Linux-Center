package sys

import (
	"errors"
	"strings"
	"time"
)

type PackageUpdate struct {
	Name    string
	Version string
	Source  string // "System", "Flatpak", "Snap"
}

// PackageManager returns the distro's native package manager.
func PackageManager() string {
	for _, pm := range []string{"apt-get", "dnf", "pacman", "zypper"} {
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
	}
	return ""
}

// RefreshPackageLists downloads fresh metadata (needs root on most distros).
func RefreshPackageLists(onLine func(string)) error {
	switch PackageManager() {
	case "apt-get":
		return RunRootStream("apt-get update", onLine)
	case "zypper":
		return RunRootStream("zypper -n refresh", onLine)
	}
	return nil // dnf and checkupdates refresh on their own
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
	case "dnf":
		out, _ := RunTimeout(3*time.Minute, "dnf", "-q", "check-update")
		for _, l := range strings.Split(out, "\n") {
			f := strings.Fields(l)
			if len(f) == 3 && strings.Contains(f[0], ".") && !strings.HasPrefix(l, " ") {
				ups = append(ups, PackageUpdate{Name: f[0][:strings.LastIndex(f[0], ".")], Version: f[1], Source: "System"})
			}
		}
	case "pacman":
		if Has("checkupdates") {
			out, _ := RunTimeout(3*time.Minute, "checkupdates")
			for _, l := range strings.Split(out, "\n") {
				f := strings.Fields(l)
				if len(f) >= 4 {
					ups = append(ups, PackageUpdate{Name: f[0], Version: f[3], Source: "System"})
				}
			}
		}
	case "zypper":
		out, _ := RunTimeout(3*time.Minute, "zypper", "-q", "lu")
		for _, l := range strings.Split(out, "\n") {
			f := strings.Split(l, "|")
			if len(f) >= 5 && strings.TrimSpace(f[0]) == "v" {
				ups = append(ups, PackageUpdate{Name: strings.TrimSpace(f[2]), Version: strings.TrimSpace(f[4]), Source: "System"})
			}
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
			for _, l := range strings.Split(out, "\n")[1:] {
				f := strings.Fields(l)
				if len(f) >= 2 {
					ups = append(ups, PackageUpdate{Name: f[0], Version: f[1], Source: "Snap"})
				}
			}
		}
	}
	return ups, firstErr
}

// InstallUpdates upgrades everything, streaming the package manager's output.
func InstallUpdates(onLine func(string)) error {
	var script string
	switch PackageManager() {
	case "apt-get":
		script = "DEBIAN_FRONTEND=noninteractive apt-get -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold full-upgrade"
	case "dnf":
		script = "dnf -y upgrade"
	case "pacman":
		script = "pacman -Syu --noconfirm"
	case "zypper":
		script = "zypper -n update"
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
