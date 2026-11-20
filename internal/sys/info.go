package sys

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// DemoHostname, when set, replaces the computer's real name everywhere it
// is shown. Screenshots for documentation use it so they don't leak it.
var DemoHostname string

type SystemInfo struct {
	Hostname  string
	OS        string
	OSID      string
	Kernel    string
	Arch      string
	Desktop   string
	Session   string // wayland / x11
	Vendor    string
	Model     string
	BIOS      string
	CPU       string
	Cores     int
	GPUs      []string
	MemTotal  uint64
	SwapTotal uint64
	ShellVer  string
	BootTime  time.Time
	IsLaptop  bool
}

func LoadSystemInfo() SystemInfo {
	var s SystemInfo
	s.Hostname, _ = os.Hostname()
	if pretty := ReadFile("/etc/hostname"); pretty != "" && s.Hostname == "" {
		s.Hostname = pretty
	}
	if DemoHostname != "" {
		s.Hostname = DemoHostname
	}
	osr := OSRelease()
	s.OS = osr["PRETTY_NAME"]
	if s.OS == "" {
		s.OS = osr["NAME"]
	}
	s.OSID = osr["ID"]
	var u syscall.Utsname
	if syscall.Uname(&u) == nil {
		s.Kernel = cstr(u.Release[:])
	}
	s.Arch = runtime.GOARCH
	switch s.Arch {
	case "amd64":
		s.Arch = "64-bit (x86_64)"
	case "arm64":
		s.Arch = "64-bit (ARM)"
	}
	s.Desktop = DesktopName()
	s.Session = strings.ToLower(os.Getenv("XDG_SESSION_TYPE"))
	if s.Session == "" && os.Getenv("WAYLAND_DISPLAY") != "" {
		s.Session = "wayland"
	}
	s.Vendor = cleanDMI(ReadFile("/sys/class/dmi/id/sys_vendor"))
	s.Model = cleanDMI(ReadFile("/sys/class/dmi/id/product_name"))
	if v := cleanDMI(ReadFile("/sys/class/dmi/id/product_version")); v != "" && strings.EqualFold(s.Vendor, "LENOVO") {
		s.Model = v // Lenovo hides the marketing name in product_version.
	}
	s.BIOS = strings.TrimSpace(ReadFile("/sys/class/dmi/id/bios_vendor") + " " + ReadFile("/sys/class/dmi/id/bios_version"))
	ct := ReadFile("/sys/class/dmi/id/chassis_type")
	switch ct {
	case "8", "9", "10", "11", "14", "30", "31", "32":
		s.IsLaptop = true
	}
	if !s.IsLaptop {
		if m, _ := filepath.Glob("/sys/class/power_supply/BAT*"); len(m) > 0 {
			s.IsLaptop = true
		}
	}
	s.CPU, s.Cores = cpuModel()
	s.GPUs = gpus()
	mem := ReadMemInfo()
	s.MemTotal = mem.Total
	s.SwapTotal = mem.SwapTotal
	if up := Uptime(); up > 0 {
		s.BootTime = time.Now().Add(-up)
	}
	if Has("gnome-shell") && strings.Contains(strings.ToLower(s.Desktop), "gnome") {
		if v, err := Run("gnome-shell", "--version"); err == nil {
			s.ShellVer = strings.TrimPrefix(v, "GNOME Shell ")
		}
	}
	return s
}

func cstr(b []int8) string {
	var sb strings.Builder
	for _, c := range b {
		if c == 0 {
			break
		}
		sb.WriteByte(byte(c))
	}
	return sb.String()
}

func cleanDMI(s string) string {
	l := strings.ToLower(s)
	for _, junk := range []string{"to be filled", "system product name", "system manufacturer", "default string", "not applicable", "o.e.m.", "none"} {
		if strings.Contains(l, junk) {
			return ""
		}
	}
	return s
}

func OSRelease() map[string]string {
	m := map[string]string{}
	for _, p := range []string{"/etc/os-release", "/usr/lib/os-release"} {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			k, v, ok := strings.Cut(sc.Text(), "=")
			if ok {
				m[k] = strings.Trim(v, `"'`)
			}
		}
		f.Close()
		break
	}
	return m
}

func DesktopName() string {
	d := os.Getenv("XDG_CURRENT_DESKTOP")
	if d == "" {
		d = os.Getenv("DESKTOP_SESSION")
	}
	parts := strings.Split(d, ":")
	// "ubuntu:GNOME" -> "GNOME"
	name := parts[len(parts)-1]
	switch strings.ToUpper(name) {
	case "KDE":
		return "KDE Plasma"
	case "X-CINNAMON", "CINNAMON":
		return "Cinnamon"
	}
	return name
}

// IsGNOMELike is true for desktops that use org.gnome.* settings.
func IsGNOMELike() bool {
	d := strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP"))
	return strings.Contains(d, "GNOME") || strings.Contains(d, "UNITY") || strings.Contains(d, "BUDGIE") || strings.Contains(d, "PANTHEON")
}

func IsKDE() bool { return strings.Contains(strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP")), "KDE") }

func cpuModel() (string, int) {
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return "", runtime.NumCPU()
	}
	defer f.Close()
	model := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if k == "model name" || k == "Model" || k == "Hardware" {
			model = strings.TrimSpace(v)
			break
		}
	}
	r := strings.NewReplacer("(R)", "", "(TM)", "", "(tm)", "", " CPU", "", "  ", " ")
	model = r.Replace(model)
	if i := strings.Index(model, " @ "); i > 0 {
		model = model[:i]
	}
	return strings.TrimSpace(model), runtime.NumCPU()
}

func gpus() []string {
	var out []string
	if Has("lspci") {
		if s, err := Run("lspci", "-mm"); err == nil {
			for _, line := range strings.Split(s, "\n") {
				f := splitQuoted(line)
				if len(f) < 3 {
					continue
				}
				class := f[0]
				if !strings.Contains(class, "VGA") && !strings.Contains(class, "3D") && !strings.Contains(class, "Display") {
					continue
				}
				vendor := shortVendor(f[1])
				name := f[2]
				if i := strings.Index(name, "["); i >= 0 {
					if j := strings.Index(name[i:], "]"); j > 0 {
						name = name[i+1 : i+j]
					}
				}
				out = append(out, strings.TrimSpace(vendor+" "+name))
			}
		}
	}
	return out
}

func shortVendor(v string) string {
	l := strings.ToLower(v)
	switch {
	case strings.Contains(l, "intel"):
		return "Intel"
	case strings.Contains(l, "nvidia"):
		return "NVIDIA"
	case strings.Contains(l, "amd"), strings.Contains(l, "ati"):
		return "AMD"
	}
	return v
}

func splitQuoted(s string) []string {
	var out []string
	var cur strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '"':
			if in {
				out = append(out, cur.String())
				cur.Reset()
			}
			in = !in
		case in:
			cur.WriteRune(r)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Live statistics
// ---------------------------------------------------------------------------

type MemInfo struct {
	Total, Available, Cached, SwapTotal, SwapFree uint64 // bytes
}

func (m MemInfo) Used() uint64 { return m.Total - m.Available }

func ReadMemInfo() MemInfo {
	var m MemInfo
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return m
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(fields[1], 10, 64)
		v *= 1024
		switch fields[0] {
		case "MemTotal:":
			m.Total = v
		case "MemAvailable:":
			m.Available = v
		case "Cached:":
			m.Cached = v
		case "SwapTotal:":
			m.SwapTotal = v
		case "SwapFree:":
			m.SwapFree = v
		}
	}
	return m
}

func Uptime() time.Duration {
	s := ReadFile("/proc/uptime")
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return time.Duration(v * float64(time.Second))
}

// CPUSampler computes utilisation from successive /proc/stat reads.
type CPUSampler struct {
	prevTotal, prevIdle []uint64
}

// Sample returns total utilisation (0..1) followed by one value per core.
func (c *CPUSampler) Sample() (float64, []float64) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, nil
	}
	defer f.Close()
	var totals, idles []uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "cpu") {
			break
		}
		fields := strings.Fields(line)[1:]
		var total, idle uint64
		for i, x := range fields {
			v, _ := strconv.ParseUint(x, 10, 64)
			if i >= 8 { // guest time is already included in user
				break
			}
			total += v
			if i == 3 || i == 4 {
				idle += v
			}
		}
		totals = append(totals, total)
		idles = append(idles, idle)
	}
	usage := make([]float64, len(totals))
	if len(c.prevTotal) == len(totals) {
		for i := range totals {
			// Counters can go backwards when a CPU is taken offline.
			if totals[i] <= c.prevTotal[i] || idles[i] < c.prevIdle[i] {
				continue
			}
			dt := float64(totals[i] - c.prevTotal[i])
			di := float64(idles[i] - c.prevIdle[i])
			if dt > 0 {
				usage[i] = clamp01((dt - di) / dt)
			}
		}
	}
	c.prevTotal, c.prevIdle = totals, idles
	if len(usage) == 0 {
		return 0, nil
	}
	return usage[0], usage[1:]
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// CPUFreqs returns current core frequencies in MHz.
func CPUFreqs() []int {
	paths, _ := filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*/cpufreq/scaling_cur_freq")
	sort.Slice(paths, func(i, j int) bool { return cpuIndex(paths[i]) < cpuIndex(paths[j]) })
	var out []int
	for _, p := range paths {
		if v, ok := ReadInt(p); ok {
			out = append(out, int(v/1000))
		}
	}
	return out
}

func cpuIndex(p string) int {
	s := strings.TrimPrefix(filepath.Base(filepath.Dir(filepath.Dir(p))), "cpu")
	n, _ := strconv.Atoi(s)
	return n
}

// NetSampler reports aggregate throughput across physical interfaces.
type NetSampler struct {
	prevRx, prevTx uint64
	prevAt         time.Time
}

func (n *NetSampler) Sample() (rxPerSec, txPerSec float64) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	var rx, tx uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		name, rest, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "lo" || strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "br-") || strings.HasPrefix(name, "virbr") {
			continue
		}
		f := strings.Fields(rest)
		if len(f) < 9 {
			continue
		}
		r, _ := strconv.ParseUint(f[0], 10, 64)
		t, _ := strconv.ParseUint(f[8], 10, 64)
		rx += r
		tx += t
	}
	now := time.Now()
	if !n.prevAt.IsZero() && rx >= n.prevRx && tx >= n.prevTx {
		dt := now.Sub(n.prevAt).Seconds()
		if dt > 0 {
			rxPerSec = float64(rx-n.prevRx) / dt
			txPerSec = float64(tx-n.prevTx) / dt
		}
	}
	n.prevRx, n.prevTx, n.prevAt = rx, tx, now
	return
}

// ---------------------------------------------------------------------------
// Formatting helpers shared by the UI
// ---------------------------------------------------------------------------

func HumanBytes(b uint64) string {
	const unit = 1000
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit && exp < 5; n /= unit {
		div *= unit
		exp++
	}
	v := float64(b) / float64(div)
	suffix := "kMGTPE"[exp]
	if suffix == 'k' {
		return fmt.Sprintf("%.0f kB", v)
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f %cB", v, suffix)
	}
	return fmt.Sprintf("%.1f %cB", v, suffix)
}

func HumanRate(bps float64) string {
	if bps < 1000 {
		return fmt.Sprintf("%.0f B/s", bps)
	}
	return HumanBytes(uint64(bps)) + "/s"
}

func HumanDuration(d time.Duration) string {
	d = d.Round(time.Minute)
	days := int(d.Hours()) / 24
	h := int(d.Hours()) % 24
	m := int(d.Minutes()) % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, h)
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	default:
		return fmt.Sprintf("%dm", m)
	}
}
