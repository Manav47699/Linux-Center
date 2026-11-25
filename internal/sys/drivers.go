package sys

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Additional drivers (mostly NVIDIA and Broadcom Wi-Fi). Each distro has
// its own recommended way; the vendor's .run installer is never used.
// ---------------------------------------------------------------------------

type DriverDevice struct {
	Vendor, Model string
	Options       []DriverOption
}

type DriverOption struct {
	Package     string
	Recommended bool
	Free        bool
	Installed   bool
	Note        string
}

type DriverSource string

const (
	DriversNone   DriverSource = ""
	DriversUbuntu DriverSource = "ubuntu-drivers"
	DriversFedora DriverSource = "rpmfusion"
	DriversArch   DriverSource = "pacman"
)

func DriverBackend() DriverSource {
	switch {
	case Has("ubuntu-drivers"):
		return DriversUbuntu
	case Has("dnf") && !Has("rpm-ostree"):
		return DriversFedora
	case Has("pacman"):
		return DriversArch
	}
	return DriversNone
}

// AdditionalDrivers lists hardware that has (or needs) an extra driver.
func AdditionalDrivers() ([]DriverDevice, error) {
	switch DriverBackend() {
	case DriversUbuntu:
		out, err := RunTimeout(60*time.Second, "ubuntu-drivers", "devices")
		if err != nil && out == "" {
			return nil, err
		}
		devs := parseUbuntuDrivers(out)
		for i := range devs {
			for j := range devs[i].Options {
				o := &devs[i].Options[j]
				st, _ := Run("dpkg-query", "-W", "-f=${Status}", o.Package)
				o.Installed = strings.Contains(st, "install ok installed")
			}
		}
		return devs, nil
	case DriversFedora:
		return fedoraDrivers(), nil
	case DriversArch:
		return archDrivers(), nil
	}
	return nil, errors.New("this distribution isn't supported for driver installs")
}

func parseUbuntuDrivers(out string) []DriverDevice {
	var res []DriverDevice
	var cur *DriverDevice
	for _, l := range strings.Split(out, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "== ") {
			if cur != nil && len(cur.Options) > 0 {
				res = append(res, *cur)
			}
			cur = &DriverDevice{}
			continue
		}
		if cur == nil {
			continue
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "vendor":
			cur.Vendor = v
		case "model":
			cur.Model = v
		case "driver":
			// "nvidia-driver-535 - distro non-free recommended"
			pkg, rest, _ := strings.Cut(v, " - ")
			o := DriverOption{Package: strings.TrimSpace(pkg), Recommended: strings.Contains(rest, "recommended"),
				Free: strings.Contains(rest, " free") && !strings.Contains(rest, "non-free")}
			if strings.Contains(rest, "builtin") {
				o.Note = "built in"
			}
			if strings.Contains(o.Package, "-server") {
				o.Note = "for servers"
			}
			cur.Options = append(cur.Options, o)
		}
	}
	if cur != nil && len(cur.Options) > 0 {
		res = append(res, *cur)
	}
	for i := range res {
		sort.SliceStable(res[i].Options, func(a, b int) bool { return res[i].Options[a].Recommended && !res[i].Options[b].Recommended })
	}
	return res
}

type pciDev struct {
	vendor, class, name, driver string
}

func pciDevices() []pciDev {
	var res []pciDev
	dirs, _ := filepath.Glob("/sys/bus/pci/devices/*")
	names := map[string]string{}
	if out, err := Run("lspci", "-mm"); err == nil {
		for _, l := range strings.Split(out, "\n") {
			f := splitQuoted(l)
			if len(f) >= 4 {
				names[f[0]] = f[2] + " " + f[3]
			}
		}
	}
	for _, d := range dirs {
		res = append(res, pciDev{
			vendor: ReadFile(d + "/vendor"),
			class:  ReadFile(d + "/class"),
			name:   names[strings.TrimPrefix(filepath.Base(d), "0000:")],
			driver: filepath.Base(readLink(d + "/driver")),
		})
	}
	return res
}

func nvidiaGPUs() []pciDev {
	var res []pciDev
	for _, d := range pciDevices() {
		if d.vendor == "0x10de" && strings.HasPrefix(d.class, "0x03") {
			res = append(res, d)
		}
	}
	return res
}

func broadcomWifi() []pciDev {
	var res []pciDev
	for _, d := range pciDevices() {
		if d.vendor == "0x14e4" && strings.HasPrefix(d.class, "0x0280") && (d.driver == "" || d.driver == ".") {
			res = append(res, d)
		}
	}
	return res
}

func rpmInstalled(pkg string) bool {
	_, err := Run("rpm", "-q", pkg)
	return err == nil
}

func fedoraDrivers() []DriverDevice {
	var res []DriverDevice
	for _, g := range nvidiaGPUs() {
		res = append(res, DriverDevice{Vendor: "NVIDIA", Model: g.name, Options: []DriverOption{
			{Package: "akmod-nvidia", Recommended: true, Installed: rpmInstalled("akmod-nvidia"), Note: "from RPM Fusion; builds itself for each new kernel"},
		}})
	}
	for _, w := range broadcomWifi() {
		res = append(res, DriverDevice{Vendor: "Broadcom", Model: w.name, Options: []DriverOption{
			{Package: "broadcom-wl", Recommended: true, Installed: rpmInstalled("broadcom-wl"), Note: "from RPM Fusion"},
		}})
	}
	return res
}

func pacmanInstalled(pkg string) bool {
	_, err := Run("pacman", "-Q", pkg)
	return err == nil
}

func archDrivers() []DriverDevice {
	var res []DriverDevice
	for _, g := range nvidiaGPUs() {
		res = append(res, DriverDevice{Vendor: "NVIDIA", Model: g.name, Options: []DriverOption{
			{Package: "nvidia-open-dkms", Recommended: true, Installed: pacmanInstalled("nvidia-open-dkms") || pacmanInstalled("nvidia-open"),
				Note: "for GeForce GTX 16-series, RTX and newer. Older cards need nvidia-580xx from the AUR"},
		}})
	}
	for _, w := range broadcomWifi() {
		res = append(res, DriverDevice{Vendor: "Broadcom", Model: w.name, Options: []DriverOption{
			{Package: "broadcom-wl-dkms", Recommended: true, Installed: pacmanInstalled("broadcom-wl-dkms")},
		}})
	}
	return res
}

var validPkg = regexp.MustCompile(`^[a-z0-9][a-z0-9.+_:-]*$`)

// InstallDriver installs a driver package, streaming progress lines.
func InstallDriver(pkg string, onLine func(string)) error {
	if !validPkg.MatchString(pkg) {
		return errors.New("invalid package name")
	}
	var script string
	switch DriverBackend() {
	case DriversUbuntu:
		script = "apt-get update -q && apt-get install -y " + pkg
	case DriversFedora:
		script = `set -e
if ! dnf repolist --enabled 2>/dev/null | grep -q rpmfusion-nonfree; then
  v=$(rpm -E %fedora)
  dnf install -y https://mirrors.rpmfusion.org/free/fedora/rpmfusion-free-release-$v.noarch.rpm https://mirrors.rpmfusion.org/nonfree/fedora/rpmfusion-nonfree-release-$v.noarch.rpm
fi
dnf install -y ` + pkg
		if pkg == "akmod-nvidia" {
			// Build the module now rather than on the next boot.
			script += "\nakmods --force || true"
		}
	case DriversArch:
		script = "pacman -S --needed --noconfirm linux-headers " + pkg
		if out, _ := Run("pacman", "-Qq", "linux-lts"); strings.TrimSpace(out) == "linux-lts" {
			script = "pacman -S --needed --noconfirm linux-headers linux-lts-headers " + pkg
		}
	default:
		return errors.New("driver installs aren't supported on this distribution")
	}
	return RunRootStream(script, onLine)
}

// RemoveDriver goes back to the open-source driver.
func RemoveDriver(pkg string) error {
	if !validPkg.MatchString(pkg) {
		return errors.New("invalid package name")
	}
	var script string
	switch DriverBackend() {
	case DriversUbuntu:
		script = "apt-get remove -y " + pkg + " && apt-get autoremove -y"
	case DriversFedora:
		script = "dnf remove -y " + pkg
	case DriversArch:
		script = "pacman -Rns --noconfirm " + pkg
	default:
		return errors.New("not supported")
	}
	_, err := RunRoot(script)
	return err
}

// ---------------------------------------------------------------------------
// Kernels and boot entries
// ---------------------------------------------------------------------------

type Kernel struct {
	Version string // "6.17.0-35-generic" or "linux-lts" on Arch
	Running bool
}

// LoadKernelRelease returns `uname -r`.
func LoadKernelRelease() string {
	return strings.TrimSpace(ReadFile("/proc/sys/kernel/osrelease"))
}

func InstalledKernels() []Kernel {
	running := LoadKernelRelease()
	seen := map[string]bool{}
	var res []Kernel
	add := func(v string) {
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		res = append(res, Kernel{Version: v, Running: v == running})
	}
	files, _ := filepath.Glob("/boot/vmlinuz-*")
	for _, f := range files {
		v := strings.TrimPrefix(filepath.Base(f), "vmlinuz-")
		if strings.Contains(v, "rescue") {
			continue
		}
		add(v)
	}
	// Fedora/Arch with unified layout: /usr/lib/modules/<ver>/vmlinuz.
	if len(res) == 0 {
		mods, _ := filepath.Glob("/usr/lib/modules/*/vmlinuz")
		for _, m := range mods {
			add(filepath.Base(filepath.Dir(m)))
		}
	}
	sort.SliceStable(res, func(i, j int) bool { return versionLess(res[j].Version, res[i].Version) })
	return res
}

// versionLess compares dotted/dashed version strings numerically.
func versionLess(a, b string) bool {
	split := func(s string) []string {
		return regexp.MustCompile(`[.\-+_]`).Split(s, -1)
	}
	pa, pb := split(a), split(b)
	for i := 0; i < len(pa) && i < len(pb); i++ {
		var na, nb int
		_, ea := fmt.Sscanf(pa[i], "%d", &na)
		_, eb := fmt.Sscanf(pb[i], "%d", &nb)
		if ea == nil && eb == nil && na != nb {
			return na < nb
		}
		if (ea != nil || eb != nil) && pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return len(pa) < len(pb)
}

type BootLoader string

const (
	BootGRUB        BootLoader = "grub"
	BootSystemdBoot BootLoader = "systemd-boot"
	BootUnknown     BootLoader = ""
)

func DetectBootLoader() BootLoader {
	if Has("bootctl") {
		if out, err := Run("bootctl", "is-installed"); err == nil && strings.TrimSpace(out) == "yes" {
			return BootSystemdBoot
		}
	}
	if Has("grub-reboot") || Has("grub2-reboot") {
		return BootGRUB
	}
	return BootUnknown
}

// BootOnce makes the next start (only) use the given kernel. Later starts
// go back to the normal default, so a bad choice fixes itself.
func BootOnce(version string) error {
	switch DetectBootLoader() {
	case BootSystemdBoot:
		out, err := Run("bootctl", "list", "--json=short", "--no-pager")
		if err != nil {
			return err
		}
		id := findBootctlEntry(out, version)
		if id == "" {
			return errors.New("couldn't find a boot entry for " + version)
		}
		_, err = RunRoot("bootctl set-oneshot " + Quote(id))
		return err
	case BootGRUB:
		cfg, reboot := "/boot/grub/grub.cfg", "grub-reboot"
		if !Has("grub-reboot") {
			cfg, reboot = "/boot/grub2/grub.cfg", "grub2-reboot"
		}
		// Fedora-style BLS entries are files named after the entry id.
		if entries, _ := RunRoot("ls /boot/loader/entries 2>/dev/null"); strings.Contains(entries, ".conf") {
			for _, e := range strings.Fields(entries) {
				if strings.Contains(e, version) && !strings.Contains(e, "rescue") {
					_, err := RunRoot(reboot + " " + Quote(strings.TrimSuffix(e, ".conf")))
					return err
				}
			}
		}
		text, err := RunRoot("cat " + cfg)
		if err != nil {
			return err
		}
		id := findGrubEntry(text, version)
		if id == "" {
			return errors.New("couldn't find a boot menu entry for " + version)
		}
		_, err = RunRoot(reboot + " " + Quote(id))
		return err
	}
	return errors.New("this boot loader isn't supported")
}

var grubEntryRe = regexp.MustCompile(`^\s*(menuentry|submenu)\s+'([^']*)'.*\$menuentry_id_option\s+'([^']*)'`)

// findGrubEntry returns "submenu-id>entry-id" for the normal (not
// recovery) entry of a kernel version.
func findGrubEntry(cfg, version string) string {
	var stack []string // ids of open submenus
	depth := 0
	var subDepth []int
	for _, l := range strings.Split(cfg, "\n") {
		t := strings.TrimSpace(l)
		if m := grubEntryRe.FindStringSubmatch(l); m != nil {
			if m[1] == "submenu" {
				stack = append(stack, m[3])
				subDepth = append(subDepth, depth)
			} else if strings.Contains(m[2], version) && !strings.Contains(strings.ToLower(m[2]), "recovery") {
				return strings.Join(append(append([]string{}, stack...), m[3]), ">")
			}
		}
		depth += strings.Count(t, "{") - strings.Count(t, "}")
		for len(subDepth) > 0 && depth <= subDepth[len(subDepth)-1] {
			stack, subDepth = stack[:len(stack)-1], subDepth[:len(subDepth)-1]
		}
	}
	return ""
}

func findBootctlEntry(jsonOut, version string) string {
	var entries []struct {
		ID      string `json:"id"`
		Version string `json:"version"`
		Title   string `json:"title"`
	}
	if json.Unmarshal([]byte(jsonOut), &entries) != nil {
		return ""
	}
	for _, e := range entries {
		if strings.Contains(e.Version, version) || strings.Contains(e.ID, version) {
			return e.ID
		}
	}
	return ""
}

// PendingRestartKernel reports a newer installed kernel that isn't running
// yet (an update that needs a restart).
func PendingRestartKernel(ks []Kernel) string {
	if len(ks) == 0 || ks[0].Running {
		return ""
	}
	return ks[0].Version
}
