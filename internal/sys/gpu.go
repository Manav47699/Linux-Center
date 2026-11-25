package sys

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Graphics: live GPU readings and performance control.
//
// Intel (i915 and xe) exposes its clock limits in sysfs: raising the
// minimum frequency to the hardware maximum keeps the GPU at full speed
// whenever it is working, while RC6 still powers it down when idle. AMD
// exposes a forced performance level. NVIDIA is read through nvidia-smi
// and switched with prime-select where the distribution ships it.
//
// Laptops with two GPUs can also start individual apps on the dedicated
// one: GNOME and KDE honour PrefersNonDefaultGPU in an app's launcher.

type GPUKind int

const (
	GPUIntel GPUKind = iota
	GPUIntelXe
	GPUAMD
	GPUNvidia
	GPUOther
)

type GPUMode string

const (
	GPUSaver    GPUMode = "saver"
	GPUBalanced GPUMode = "balanced"
	GPUMax      GPUMode = "max"
	GPUCustom   GPUMode = "custom"
)

type GPU struct {
	Name       string
	Kind       GPUKind
	Driver     string
	Card       string // /sys/class/drm/cardN
	Integrated bool

	// Live readings (0 when unknown).
	CurMHz   int
	ReqMHz   int     // speed the driver asks for when active
	Busy     float64 // 0..1, -1 when unknown
	Idle     bool    // powered down (RC6 / runtime suspend)
	Throttle []string

	// Clock control (Intel). All in MHz.
	HwMin, HwMax, Efficient int
	Min, Max, Boost         int
	CanClock                bool

	// AMD forced performance level ("auto", "low", "high", ...).
	Level  string
	Levels []string

	// AMD board power limit and the most the card allows, in watts
	// (0 when unknown).
	PowerCapW, PowerCapMaxW float64

	Mode GPUMode
}

// GPUSampler turns RC6 residency into a busy percentage between calls.
type GPUSampler struct {
	last map[string][2]int64 // card -> {rc6 ms, wall ms}
}

func (s *GPUSampler) busy(card, rc6Path string) float64 {
	v, ok := ReadInt(rc6Path)
	if !ok {
		return -1
	}
	now := time.Now().UnixMilli()
	if s.last == nil {
		s.last = map[string][2]int64{}
	}
	prev, had := s.last[card]
	s.last[card] = [2]int64{v, now}
	if !had || now <= prev[1] {
		return -1
	}
	idle := float64(v-prev[0]) / float64(now-prev[1])
	return min(1, max(0, 1-idle))
}

// ReadGPUs lists the machine's GPUs with live readings.
func (s *GPUSampler) ReadGPUs() []GPU {
	names := gpuNamesByPCI()
	cards, _ := filepath.Glob("/sys/class/drm/card[0-9]*")
	var out []GPU
	for _, card := range cards {
		if strings.Contains(filepath.Base(card), "-") {
			continue // connectors like card1-eDP-1
		}
		dev := filepath.Join(card, "device")
		vendor := ReadFile(filepath.Join(dev, "vendor"))
		drv := filepath.Base(readLink(filepath.Join(dev, "driver")))
		g := GPU{Card: card, Driver: drv, Busy: -1}
		pci := filepath.Base(readLink(dev))
		g.Name = names[strings.TrimPrefix(pci, "0000:")]
		switch {
		case vendor == "0x8086" && drv == "xe":
			g.Kind = GPUIntelXe
			s.readXe(&g)
		case vendor == "0x8086":
			g.Kind = GPUIntel
			s.readI915(&g)
		case vendor == "0x1002":
			g.Kind = GPUAMD
			readAMD(&g)
		case vendor == "0x10de":
			g.Kind = GPUNvidia
		default:
			g.Kind = GPUOther
		}
		g.Integrated = g.Kind == GPUIntel || g.Kind == GPUIntelXe || (g.Kind == GPUAMD && !hasDedicatedAMD(dev))
		if g.Name == "" {
			g.Name = map[GPUKind]string{GPUIntel: "Intel graphics", GPUIntelXe: "Intel graphics", GPUAMD: "AMD graphics", GPUNvidia: "NVIDIA graphics"}[g.Kind]
		}
		if g.Name == "" {
			g.Name = "Graphics"
		}
		out = append(out, g)
	}
	// NVIDIA's proprietary driver doesn't always create a DRM card we can
	// read; fill in live data from nvidia-smi.
	if nv := ReadNvidia(); len(nv) > 0 {
		found := false
		for i := range out {
			if out[i].Kind == GPUNvidia {
				found = true
				out[i].Name = nv[0].Name
				out[i].Busy = float64(nv[0].UtilPct) / 100
			}
		}
		if !found {
			out = append(out, GPU{Name: nv[0].Name, Kind: GPUNvidia, Driver: "nvidia", Busy: float64(nv[0].UtilPct) / 100})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Integrated && !out[j].Integrated })
	return out
}

func readLink(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return ""
	}
	return r
}

func hasDedicatedAMD(dev string) bool {
	// An AMD GPU with its own VRAM larger than 2 GiB is a dedicated card.
	v, ok := ReadInt(filepath.Join(dev, "mem_info_vram_total"))
	return ok && v > 2<<30
}

func gpuNamesByPCI() map[string]string {
	m := map[string]string{}
	if !Has("lspci") {
		return m
	}
	s, err := Run("lspci", "-mm")
	if err != nil {
		return m
	}
	for _, line := range strings.Split(s, "\n") {
		slot, _, _ := strings.Cut(line, " ")
		f := splitQuoted(line)
		if len(f) < 3 {
			continue
		}
		class := f[0]
		if !strings.Contains(class, "VGA") && !strings.Contains(class, "3D") && !strings.Contains(class, "Display") {
			continue
		}
		name := f[2]
		if i := strings.Index(name, "["); i >= 0 {
			if j := strings.Index(name[i:], "]"); j > 0 {
				name = name[i+1 : i+j]
			}
		}
		m[slot] = strings.TrimSpace(shortVendor(f[1]) + " " + name)
	}
	return m
}

func readMHz(p string) int {
	v, _ := ReadInt(p)
	return int(v)
}

func (s *GPUSampler) readI915(g *GPU) {
	c := g.Card
	g.HwMin, g.HwMax, g.Efficient = readMHz(c+"/gt_RPn_freq_mhz"), readMHz(c+"/gt_RP0_freq_mhz"), readMHz(c+"/gt_RP1_freq_mhz")
	g.Min, g.Max, g.Boost = readMHz(c+"/gt_min_freq_mhz"), readMHz(c+"/gt_max_freq_mhz"), readMHz(c+"/gt_boost_freq_mhz")
	g.CurMHz = readMHz(c + "/gt_act_freq_mhz")
	g.ReqMHz = readMHz(c + "/gt_cur_freq_mhz")
	g.CanClock = g.HwMax > 0
	gt := c + "/gt/gt0"
	g.Busy = s.busy(c, gt+"/rc6_residency_ms")
	g.Idle = g.CurMHz == 0 && g.Busy < 0.02
	for _, r := range []struct{ file, label string }{
		{"throttle_reason_thermal", "too hot"}, {"throttle_reason_prochot", "too hot"},
		{"throttle_reason_pl1", "power limit"}, {"throttle_reason_pl2", "power limit"},
		{"throttle_reason_pl4", "power limit"}, {"throttle_reason_vr_tdc", "power delivery"},
		{"throttle_reason_ratl", "running average limit"},
	} {
		if ReadFile(gt+"/"+r.file) == "1" && !contains(g.Throttle, r.label) {
			g.Throttle = append(g.Throttle, r.label)
		}
	}
	g.Mode = clockMode(*g)
}

func (s *GPUSampler) readXe(g *GPU) {
	freqs, _ := filepath.Glob(g.Card + "/device/tile0/gt0/freq0")
	if len(freqs) == 0 {
		return
	}
	f := freqs[0]
	g.HwMin, g.HwMax, g.Efficient = readMHz(f+"/rpn_freq"), readMHz(f+"/rp0_freq"), readMHz(f+"/rpe_freq")
	g.Min, g.Max = readMHz(f+"/min_freq"), readMHz(f+"/max_freq")
	g.Boost = g.Max
	g.CurMHz = readMHz(f + "/act_freq")
	g.ReqMHz = readMHz(f + "/cur_freq")
	g.CanClock = g.HwMax > 0
	g.Busy = s.busy(g.Card, g.Card+"/device/tile0/gt0/gtidle/idle_residency_ms")
	g.Idle = g.CurMHz == 0
	if ReadFile(f+"/throttle/status") == "1" {
		g.Throttle = append(g.Throttle, "power or heat limit")
	}
	g.Mode = clockMode(*g)
}

func readAMD(g *GPU) {
	dev := g.Card + "/device"
	if v, ok := ReadInt(dev + "/gpu_busy_percent"); ok {
		g.Busy = float64(v) / 100
	}
	for _, l := range strings.Split(ReadFile(dev+"/pp_dpm_sclk"), "\n") {
		if strings.HasSuffix(strings.TrimSpace(l), "*") {
			for _, f := range strings.Fields(l) {
				if strings.HasSuffix(strings.ToLower(f), "mhz") {
					g.CurMHz, _ = strconv.Atoi(strings.TrimSuffix(strings.ToLower(f), "mhz"))
				}
			}
		}
	}
	if hw := firstGlob(dev + "/hwmon/hwmon*/power1_cap"); hw != "" {
		if v, ok := ReadInt(hw); ok {
			g.PowerCapW = float64(v) / 1e6
		}
		if v, ok := ReadInt(hw + "_max"); ok {
			g.PowerCapMaxW = float64(v) / 1e6
		}
	}
	g.Level = ReadFile(dev + "/power_dpm_force_performance_level")
	if g.Level != "" {
		g.Levels = []string{"low", "auto", "high"}
	}
	g.Idle = ReadFile(dev+"/power/runtime_status") == "suspended"
	switch g.Level {
	case "low":
		g.Mode = GPUSaver
	case "auto":
		g.Mode = GPUBalanced
	case "high":
		g.Mode = GPUMax
	default:
		g.Mode = GPUCustom
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// saverMax is the clock ceiling used by the battery saver mode: about
// half the hardware maximum, never below the efficient frequency.
func saverMax(g GPU) int {
	v := g.HwMax / 2 / 50 * 50
	return max(v, g.Efficient, g.HwMin)
}

func clockMode(g GPU) GPUMode {
	switch {
	case g.HwMax == 0:
		return GPUCustom
	case g.Min >= g.HwMax && g.Max >= g.HwMax:
		return GPUMax
	case g.Min <= g.HwMin && g.Max >= g.HwMax:
		return GPUBalanced
	case g.Min <= g.HwMin && g.Max == saverMax(g):
		return GPUSaver
	}
	return GPUCustom
}

// ClockTargets returns the min/max clocks a mode uses on this GPU.
func ClockTargets(g GPU, m GPUMode) (lo, hi int) {
	switch m {
	case GPUMax:
		return g.HwMax, g.HwMax
	case GPUSaver:
		return g.HwMin, saverMax(g)
	}
	return g.HwMin, g.HwMax
}

// gpuScript builds the shell commands that apply a clock range. The max is
// first raised to the hardware limit so the kernel never sees min > max
// while values change.
func gpuScript(g GPU, m GPUMode, lo, hi int) (string, error) {
	if hi < lo {
		lo, hi = hi, lo
	}
	q := Quote
	switch g.Kind {
	case GPUIntel:
		c := g.Card
		lines := []string{
			fmt.Sprintf("echo %d > %s", g.HwMax, q(c+"/gt_max_freq_mhz")),
			fmt.Sprintf("echo %d > %s", g.HwMax, q(c+"/gt_boost_freq_mhz")),
			fmt.Sprintf("echo %d > %s", lo, q(c+"/gt_min_freq_mhz")),
			fmt.Sprintf("echo %d > %s", hi, q(c+"/gt_max_freq_mhz")),
			fmt.Sprintf("echo %d > %s", hi, q(c+"/gt_boost_freq_mhz")),
		}
		gt := c + "/gt/gt0"
		if fileExists(gt + "/slpc_ignore_eff_freq") {
			v := 0
			if m == GPUMax {
				v = 1 // ramp straight past the "efficient" clock
			}
			lines = append(lines, fmt.Sprintf("{ echo %d > %s 2>/dev/null || true; }", v, q(gt+"/slpc_ignore_eff_freq")))
		}
		if fileExists(gt + "/slpc_power_profile") {
			prof := "base"
			if m == GPUSaver {
				prof = "power_saving"
			}
			lines = append(lines, fmt.Sprintf("{ echo %s > %s 2>/dev/null || true; }", prof, q(gt+"/slpc_power_profile")))
		}
		return strings.Join(lines, " && "), nil
	case GPUIntelXe:
		f := g.Card + "/device/tile0/gt0/freq0"
		return strings.Join([]string{
			fmt.Sprintf("echo %d > %s", g.HwMax, q(f+"/max_freq")),
			fmt.Sprintf("echo %d > %s", lo, q(f+"/min_freq")),
			fmt.Sprintf("echo %d > %s", hi, q(f+"/max_freq")),
		}, " && "), nil
	case GPUAMD:
		lvl := map[GPUMode]string{GPUSaver: "low", GPUBalanced: "auto", GPUMax: "high"}[m]
		if lvl == "" {
			return "", errors.New("custom clocks are not supported on this GPU")
		}
		return fmt.Sprintf("echo %s > %s", lvl, q(g.Card+"/device/power_dpm_force_performance_level")), nil
	}
	return "", errors.New("this GPU's speed can't be changed from here")
}

const gpuUnit = "/etc/systemd/system/linux-centre-gpu.service"

// SetGPUMode applies a mode (or, with GPUCustom, the lo..hi clock range).
// With keep, a small systemd unit re-applies it at every boot; without it
// the setting lasts until the next restart.
func SetGPUMode(g GPU, m GPUMode, lo, hi int, keep bool) error {
	if m != GPUCustom {
		lo, hi = ClockTargets(g, m)
	}
	script, err := gpuScript(g, m, lo, hi)
	if err != nil {
		return err
	}
	if keep && m != GPUBalanced {
		unit := fmt.Sprintf(`[Unit]
Description=GPU performance mode (set by Linux Centre)
After=multi-user.target

[Service]
Type=oneshot
ExecStart=/bin/sh -c %s

[Install]
WantedBy=multi-user.target
`, systemdQuote(script))
		script += fmt.Sprintf(" && cat > %s <<'LCEOF'\n%sLCEOF\nsystemctl daemon-reload && systemctl enable linux-centre-gpu.service", gpuUnit, unit)
	} else {
		script += fmt.Sprintf("; systemctl disable linux-centre-gpu.service 2>/dev/null; rm -f %s; systemctl daemon-reload; true", gpuUnit)
	}
	_, err = RunRoot(script)
	return err
}

// systemdQuote wraps a shell script for an ExecStart= line.
func systemdQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, `%`, `%%`)
	return `"` + s + `"`
}

// GPUModeKept reports whether a mode is re-applied at boot.
func GPUModeKept() bool { return fileExists(gpuUnit) }

// ---------------------------------------------------------------------------
// Dual-GPU laptops
// ---------------------------------------------------------------------------

// HasDedicatedGPU reports whether apps can be offloaded to a second GPU.
func HasDedicatedGPU(gpus []GPU) bool {
	n := 0
	for _, g := range gpus {
		if !g.Integrated {
			n++
		}
	}
	return n > 0 && len(gpus) > 1
}

// PrimeMode returns the NVIDIA PRIME profile ("on-demand", "nvidia",
// "intel") on systems that ship prime-select, or "".
func PrimeMode() string {
	if !Has("prime-select") {
		return ""
	}
	out, err := Run("prime-select", "query")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func SetPrimeMode(mode string) error {
	switch mode {
	case "on-demand", "nvidia", "intel":
	default:
		return errors.New("unknown graphics mode")
	}
	_, err := RunRoot("prime-select " + mode)
	return err
}

const gpuMarker = "X-LinuxCentre-PrefersGPU=true"

// AppPrefersDedicatedGPU reports whether an app's launcher asks for the
// dedicated GPU.
func AppPrefersDedicatedGPU(e DesktopEntry) bool {
	b, err := os.ReadFile(e.Path)
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(l) == "PrefersNonDefaultGPU=true" {
			return true
		}
	}
	return false
}

// SetAppDedicatedGPU makes an app start on the dedicated GPU (or stop).
// It writes a per-user copy of the launcher, which overrides the system
// one; the copy is removed again when switching back.
func SetAppDedicatedGPU(e DesktopEntry, on bool) error {
	home, _ := os.UserHomeDir()
	userDir := filepath.Join(home, ".local/share/applications")
	dst := filepath.Join(userDir, e.ID)
	b, err := os.ReadFile(e.Path)
	if err != nil {
		return err
	}
	text := string(b)
	if !on {
		if strings.Contains(text, gpuMarker) && e.Path == dst {
			return os.Remove(dst)
		}
		text = setDesktopKey(text, "PrefersNonDefaultGPU", "")
		return os.WriteFile(dst, []byte(text), 0o644)
	}
	text = setDesktopKey(text, "PrefersNonDefaultGPU", "true")
	if e.Path != dst {
		text = setDesktopKey(text, "X-LinuxCentre-PrefersGPU", "true")
	}
	if err := os.MkdirAll(userDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, []byte(text), 0o644)
}

// setDesktopKey sets (or with an empty value removes) a key in the
// [Desktop Entry] group, leaving other groups (actions) untouched.
func setDesktopKey(text, key, value string) string {
	lines := strings.Split(text, "\n")
	var out []string
	inMain, done := false, false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") {
			if inMain && !done && value != "" {
				out = append(out, key+"="+value)
				done = true
			}
			inMain = t == "[Desktop Entry]"
		}
		if inMain && strings.HasPrefix(t, key+"=") {
			if value != "" && !done {
				out = append(out, key+"="+value)
				done = true
			}
			continue
		}
		out = append(out, l)
	}
	if inMain && !done && value != "" {
		// [Desktop Entry] was the last group; keep the trailing newline.
		if n := len(out); n > 0 && out[n-1] == "" {
			out = append(out[:n-1], key+"="+value, "")
		} else {
			out = append(out, key+"="+value)
		}
	}
	return strings.Join(out, "\n")
}
