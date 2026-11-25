package sys

import (
	"fmt"
	"os"
	"os/user"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// "Get help" report: a plain-text summary to paste into a forum post.
// ---------------------------------------------------------------------------

// BuildReport collects a system summary. version is Linux Centre's own.
// With redact set, names, addresses and identifiers that could point back
// to the user are masked.
func BuildReport(version string, redact bool) string {
	var b strings.Builder
	sec := func(title string) { fmt.Fprintf(&b, "\n## %s\n", title) }
	kv := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			fmt.Fprintf(&b, "%-18s %s\n", k+":", v)
		}
	}
	info := LoadSystemInfo()
	fmt.Fprintf(&b, "# System report (Linux Centre %s, %s)\n", version, time.Now().Format("2006-01-02"))

	sec("System")
	kv("OS", info.OS)
	kv("Kernel", info.Kernel)
	kv("Architecture", info.Arch)
	kv("Desktop", strings.TrimSpace(info.Desktop+" "+info.ShellVer))
	kv("Session", info.Session)
	kv("Model", strings.TrimSpace(info.Vendor+" "+info.Model))
	kv("Firmware", info.BIOS)
	kv("Processor", fmt.Sprintf("%s (%d threads)", info.CPU, info.Cores))
	kv("Memory", HumanBytes(info.MemTotal))
	kv("Swap", HumanBytes(info.SwapTotal))
	if up := Uptime(); up > 0 {
		kv("Uptime", up.Round(time.Minute).String())
	}

	if devs := pciDrivers(); len(devs) > 0 {
		sec("Graphics, network and audio devices")
		for _, d := range devs {
			fmt.Fprintf(&b, "- %s\n", d)
		}
	}

	if bat := ReadBattery(); bat.Present {
		sec("Battery")
		kv("Charge", fmt.Sprintf("%d%% (%s)", bat.Percent, bat.Status))
		if bat.HealthPercent > 0 {
			kv("Health", fmt.Sprintf("%d%% of design capacity", bat.HealthPercent))
		}
		if bat.Cycles > 0 {
			kv("Cycles", fmt.Sprint(bat.Cycles))
		}
		switch bat.Charge.Kind {
		case ChargeThreshold:
			kv("Charge limit", fmt.Sprintf("%d%% (%s)", bat.Charge.Limit, bat.Charge.backend))
		case ChargeCareMode:
			kv("Battery care", fmt.Sprintf("%v (%s)", bat.Charge.CareOn(), bat.Charge.backend))
		}
	}

	if hs, err := DriveHealths(); err == nil && len(hs) > 0 {
		sec("Drives")
		for _, h := range hs {
			state := map[HealthState]string{HealthGood: "healthy", HealthWearing: "wearing", HealthFailing: "FAILING"}[h.State]
			if state == "" {
				state = "health unknown"
			}
			line := fmt.Sprintf("- %s %s, %s", h.Title, HumanBytes(h.Size), state)
			if h.PercentUsed >= 0 {
				line += fmt.Sprintf(", %d%% life used", h.PercentUsed)
			}
			if h.Reason != "" {
				line += " (" + h.Reason + ")"
			}
			fmt.Fprintln(&b, line)
		}
	}

	sec("Security")
	kv("Secure Boot", map[SecureBoot]string{SecureBootOn: "on", SecureBootOff: "off", SecureBootNoUEFI: "legacy BIOS boot", SecureBootUnknown: "unknown"}[SecureBootState()])
	if e := DiskEncryption(); e.Known {
		kv("Encrypted root", fmt.Sprint(e.Root))
		if e.HomeSeparate {
			kv("Encrypted home", fmt.Sprint(e.Home))
		}
	}
	kv("Kernel lockdown", KernelLockdown())
	kv("Firmware (HSI)", HostSecurityID())
	if fw := ReadFirewall(); fw.Kind != FirewallNone {
		kv("Firewall", fmt.Sprintf("%s, enabled=%v", fw.Kind, fw.Enabled))
	} else {
		kv("Firewall", "none installed")
	}

	if t := KernelTaint(); len(t) > 0 {
		sec("Kernel taint")
		for _, s := range t {
			fmt.Fprintf(&b, "- %s\n", s)
		}
	}

	if bt, ok := ReadBootTimes(); ok {
		sec("Startup")
		kv("Total", bt.Total.Round(100*time.Millisecond).String())
		kv("Firmware", bt.Firmware.Round(100*time.Millisecond).String())
		kv("Loader", bt.Loader.Round(100*time.Millisecond).String())
		kv("Kernel", bt.Kernel.Round(100*time.Millisecond).String())
		kv("Userspace", bt.Userspace.Round(100*time.Millisecond).String())
		for _, u := range SlowestUnits(5) {
			fmt.Fprintf(&b, "- %-8s %s\n", u.Time.Round(10*time.Millisecond), u.Unit)
		}
	}

	if IsRaspberryPi() {
		if p := ReadPiThrottle(); p.Known {
			sec("Raspberry Pi")
			kv("Under-voltage", fmt.Sprintf("now=%v since boot=%v", p.UnderVoltNow, p.UnderVoltSeen))
			kv("Throttled", fmt.Sprintf("now=%v since boot=%v", p.ThrottledNow, p.ThrottledSeen))
			kv("Temperature", fmt.Sprintf("%.1f °C", p.TempC))
		}
	}

	sec("Failed services")
	failed := FailedUnits()
	if len(failed) == 0 {
		fmt.Fprintln(&b, "None")
	}
	for _, f := range failed {
		scope := ""
		if f.User {
			scope = " (user)"
		}
		fmt.Fprintf(&b, "- %s%s: %s\n", f.Unit, scope, f.Result)
	}

	if out, _ := Run("journalctl", "-b", "-p", "3", "--no-pager", "-o", "short-monotonic", "-n", "25", "-q"); out != "" {
		sec("Last errors this boot")
		b.WriteString("```\n" + out + "\n```\n")
	}

	if mods := loadedModules(); mods != "" {
		sec("Loaded kernel modules")
		b.WriteString(mods + "\n")
	}

	s := b.String()
	if redact {
		s = Redact(s)
	}
	return s
}

// pciDrivers returns "Device name [driver]" for display, network and audio
// controllers, from lspci -k.
func pciDrivers() []string {
	if !Has("lspci") {
		return nil
	}
	out, err := Run("lspci", "-k")
	if err != nil {
		return nil
	}
	return parseLspciK(out)
}

func parseLspciK(out string) []string {
	var res []string
	var cur string
	interesting := false
	flush := func(driver string) {
		if cur != "" && interesting {
			if driver == "" {
				driver = "no driver"
			}
			res = append(res, fmt.Sprintf("%s [%s]", cur, driver))
		}
		cur = ""
	}
	for _, l := range strings.Split(out, "\n") {
		if l == "" {
			continue
		}
		if l[0] != '\t' && l[0] != ' ' {
			flush("")
			// "00:02.0 VGA compatible controller: Intel ..." → drop the bus id.
			if i := strings.IndexByte(l, ' '); i > 0 {
				l = l[i+1:]
			}
			low := strings.ToLower(l)
			interesting = strings.Contains(low, "vga") || strings.Contains(low, "3d controller") ||
				strings.Contains(low, "display controller") || strings.Contains(low, "network") ||
				strings.Contains(low, "ethernet") || strings.Contains(low, "audio")
			cur = l
			continue
		}
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "Kernel driver in use:") {
			flush(strings.TrimSpace(strings.TrimPrefix(t, "Kernel driver in use:")))
		}
	}
	flush("")
	return res
}

func loadedModules() string {
	data := ReadFile("/proc/modules")
	if data == "" {
		return ""
	}
	var names []string
	for _, l := range strings.Split(data, "\n") {
		if f := strings.Fields(l); len(f) > 0 {
			names = append(names, f[0])
		}
	}
	sort.Strings(names)
	return strings.Join(names, " ")
}

var (
	reMAC  = regexp.MustCompile(`(?i)\b([0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b`)
	reIPv4 = regexp.MustCompile(`\b(\d{1,3}\.){3}\d{1,3}\b`)
	reIPv6 = regexp.MustCompile(`(?i)\b[0-9a-f]{1,4}(?::[0-9a-f]{0,4}){2,7}\b`)
	reUUID = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	reHex  = regexp.MustCompile(`(?i)\b[0-9a-f]{32}\b`) // machine and boot ids
)

// Redact masks things that identify the user or their network.
func Redact(s string) string {
	repl := map[string]string{}
	if h, _ := os.Hostname(); len(h) > 1 {
		repl[h] = "[hostname]"
	}
	if u, err := user.Current(); err == nil {
		if u.HomeDir != "" && u.HomeDir != "/" {
			repl[u.HomeDir] = "~"
		}
		if len(u.Username) > 1 {
			repl[u.Username] = "[user]"
		}
		if n := strings.Split(u.Name, ",")[0]; len(n) > 2 {
			repl[n] = "[user]"
		}
	}
	for _, ssid := range SavedWifi() {
		if len(ssid) > 2 {
			repl[ssid] = "[wifi]"
		}
	}
	// Longest first so "/home/alice" wins over "alice".
	keys := make([]string, 0, len(repl))
	for k := range repl {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	for _, k := range keys {
		s = replaceWord(s, k, repl[k])
	}
	s = reUUID.ReplaceAllString(s, "[uuid]")
	s = reMAC.ReplaceAllString(s, "[mac]")
	s = reHex.ReplaceAllString(s, "[id]")
	s = reIPv4.ReplaceAllStringFunc(s, func(ip string) string {
		if strings.HasPrefix(ip, "127.") || ip == "0.0.0.0" {
			return ip
		}
		return "[ip]"
	})
	s = reIPv6.ReplaceAllStringFunc(s, func(ip string) string {
		// Times like 12:34:56 also match; real addresses have letters or
		// more than three groups.
		if strings.Count(ip, ":") < 3 && !strings.Contains(ip, "::") && !strings.ContainsAny(strings.ToLower(ip), "abcdef") {
			return ip
		}
		return "[ip]"
	})
	return s
}

// replaceWord replaces old only where it isn't part of a longer word, so a
// user called "al" doesn't turn "ACPI table" into "ACPI t[user]e".
func replaceWord(s, old, new string) string {
	if strings.HasPrefix(old, "/") {
		return strings.ReplaceAll(s, old, new)
	}
	re, err := regexp.Compile(`(^|[^\pL\pN_])` + regexp.QuoteMeta(old) + `($|[^\pL\pN_])`)
	if err != nil {
		return strings.ReplaceAll(s, old, new)
	}
	// Run twice: adjacent matches share their separator.
	for i := 0; i < 2; i++ {
		s = re.ReplaceAllString(s, "${1}"+strings.ReplaceAll(new, "$", "$$")+"${2}")
	}
	return s
}
