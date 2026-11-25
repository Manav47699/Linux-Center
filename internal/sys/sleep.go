package sys

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Sleep mode: s2idle ("modern standby") versus deep (S3).
// ---------------------------------------------------------------------------

// MemSleep returns the active mode and the ones firmware offers, from
// /sys/power/mem_sleep ("[s2idle] deep").
func MemSleep() (current string, available []string) {
	return parseBracketList(ReadFile("/sys/power/mem_sleep"))
}

func parseBracketList(s string) (current string, all []string) {
	for _, f := range strings.Fields(s) {
		v := strings.Trim(f, "[]")
		if v != f {
			current = v
		}
		all = append(all, v)
	}
	return
}

const sleepUnit = "/etc/systemd/system/linux-centre-sleep-mode.service"

// SetMemSleep switches the sleep mode for this session. With keep set, a
// boot-time unit makes it permanent. The UI only offers keep after a
// successful sleep and wake in the new mode, because some firmware can't
// resume from deep sleep.
func SetMemSleep(mode string, keep bool) error {
	_, avail := MemSleep()
	ok := false
	for _, a := range avail {
		ok = ok || a == mode
	}
	if !ok {
		return errors.New("this computer doesn't offer that sleep mode")
	}
	script := "echo " + mode + " > /sys/power/mem_sleep"
	if keep {
		unit := fmt.Sprintf(`[Unit]
Description=Sleep mode (set by Linux Centre)

[Service]
Type=oneshot
ExecStart=/bin/sh -c "echo %s > /sys/power/mem_sleep"

[Install]
WantedBy=multi-user.target
`, mode)
		script += fmt.Sprintf("\ncat > %s <<'LCEOF'\n%sLCEOF\nsystemctl daemon-reload && systemctl enable linux-centre-sleep-mode.service", sleepUnit, unit)
	} else {
		script += fmt.Sprintf("\nsystemctl disable linux-centre-sleep-mode.service 2>/dev/null; rm -f %s; systemctl daemon-reload", sleepUnit)
	}
	_, err := RunRoot(script)
	return err
}

func SleepModeKept() bool { return fileExists(sleepUnit) }

// SuspendStats are the kernel's counters since boot.
type SuspendStats struct {
	Success, Fail int
	LastFailedDev string
}

func ReadSuspendStats() SuspendStats {
	var s SuspendStats
	if v, ok := ReadInt("/sys/power/suspend_stats/success"); ok {
		s.Success = int(v)
	}
	if v, ok := ReadInt("/sys/power/suspend_stats/fail"); ok {
		s.Fail = int(v)
	}
	s.LastFailedDev = ReadFile("/sys/power/suspend_stats/last_failed_dev")
	return s
}

// ---------------------------------------------------------------------------
// Battery drain while asleep, from the journal (when the computer slept)
// and UPower's charge history (what the battery level was).
// ---------------------------------------------------------------------------

type SleepDrain struct {
	Start, End time.Time
	FromPct    float64
	ToPct      float64
}

func (d SleepDrain) Hours() float64 { return d.End.Sub(d.Start).Hours() }

// PerHour is the percentage lost per hour asleep.
func (d SleepDrain) PerHour() float64 {
	if d.Hours() <= 0 {
		return 0
	}
	return (d.FromPct - d.ToPct) / d.Hours()
}

// RecentSleepDrain looks at sleeps of at least an hour in the last
// two weeks.
func RecentSleepDrain() []SleepDrain {
	// Filtering on the identifier uses the journal's index, which is fast;
	// a text search across two weeks can take half a minute.
	out, err := RunTimeout(20*time.Second, "journalctl", "--since=-14d", "-o", "short-unix", "--no-pager", "-q", "-t", "systemd-sleep")
	if err != nil && out == "" {
		return nil
	}
	periods := parseSleepPeriods(out)
	hist := readChargeHistory()
	var res []SleepDrain
	for _, p := range periods {
		if p[1].Sub(p[0]) < time.Hour { // battery readings are whole percent; shorter is noise
			continue
		}
		from, ok1 := chargeAt(hist, p[0], false)
		to, ok2 := chargeAt(hist, p[1], true)
		if ok1 && ok2 && from >= to {
			res = append(res, SleepDrain{Start: p[0], End: p[1], FromPct: from, ToPct: to})
		}
	}
	return res
}

// parseSleepPeriods pairs "going to sleep" and "woke up" lines.
func parseSleepPeriods(out string) [][2]time.Time {
	var res [][2]time.Time
	var start time.Time
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		sec, err := strconv.ParseFloat(f[0], 64)
		if err != nil {
			continue
		}
		t := time.Unix(int64(sec), 0)
		switch {
		case strings.Contains(l, "suspend entry") || strings.Contains(l, "Entering sleep state") || strings.Contains(l, "Performing sleep operation"):
			if start.IsZero() {
				start = t
			}
		case strings.Contains(l, "suspend exit") || strings.Contains(l, "returned from sleep"):
			if !start.IsZero() {
				res = append(res, [2]time.Time{start, t})
				start = time.Time{}
			}
		}
	}
	return res
}

type chargePoint struct {
	t   time.Time
	pct float64
}

// readChargeHistory reads UPower's history-charge-*.dat for the laptop
// battery (the largest file; peripherals have their own).
func readChargeHistory() []chargePoint {
	files, _ := filepath.Glob("/var/lib/upower/history-charge-*.dat")
	best, size := "", int64(0)
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && st.Size() > size && !strings.Contains(f, "generic_id") {
			best, size = f, st.Size()
		}
	}
	if best == "" {
		return nil
	}
	fh, err := os.Open(best)
	if err != nil {
		return nil
	}
	defer fh.Close()
	return parseChargeHistory(bufio.NewScanner(fh))
}

func parseChargeHistory(sc *bufio.Scanner) []chargePoint {
	var pts []chargePoint
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 {
			continue
		}
		ts, err1 := strconv.ParseInt(f[0], 10, 64)
		pct, err2 := strconv.ParseFloat(f[1], 64)
		if err1 != nil || err2 != nil {
			continue
		}
		pts = append(pts, chargePoint{time.Unix(ts, 0), pct})
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].t.Before(pts[j].t) })
	return pts
}

// chargeAt finds the reading just before t (after=false) or just after t
// (after=true), within two hours.
func chargeAt(pts []chargePoint, t time.Time, after bool) (float64, bool) {
	i := sort.Search(len(pts), func(i int) bool { return !pts[i].t.Before(t) })
	if after {
		if i < len(pts) && pts[i].t.Sub(t) < 2*time.Hour {
			return pts[i].pct, true
		}
		return 0, false
	}
	if i > 0 && t.Sub(pts[i-1].t) < 2*time.Hour {
		return pts[i-1].pct, true
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// Devices allowed to wake the computer (/proc/acpi/wakeup)
// ---------------------------------------------------------------------------

type WakeDevice struct {
	Name    string // ACPI name, e.g. XHC
	Title   string // friendly
	Enabled bool
}

var wakeNames = map[string]string{
	"XHC": "USB ports", "XHCI": "USB ports", "XHC0": "USB ports", "XHC1": "USB ports", "EHC1": "USB ports", "EHC2": "USB ports",
	"LID": "Opening the lid", "LID0": "Opening the lid", "PWRB": "Power button", "SLPB": "Sleep button",
	"GLAN": "Network cable", "LAN": "Network cable", "LAN0": "Network cable", "PXSX": "Network or Wi-Fi card",
	"CNVW": "Wi-Fi card", "HDAS": "Audio", "AWAC": "Alarm clock", "GPP0": "PCIe device", "GPP1": "PCIe device",
}

func WakeDevices() []WakeDevice {
	return parseACPIWakeup(ReadFile("/proc/acpi/wakeup"))
}

func parseACPIWakeup(s string) []WakeDevice {
	var res []WakeDevice
	for _, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || f[0] == "Device" {
			continue
		}
		d := WakeDevice{Name: f[0], Enabled: strings.Contains(f[2], "enabled")}
		d.Title = wakeNames[d.Name]
		switch {
		case d.Title != "":
		case strings.HasPrefix(d.Name, "RP") || strings.HasPrefix(d.Name, "PEG") || strings.HasPrefix(d.Name, "GPP"):
			d.Title = "PCIe device (" + d.Name + ")"
		default:
			d.Title = d.Name
		}
		res = append(res, d)
	}
	return res
}

// ToggleWakeDevice flips a device in /proc/acpi/wakeup (until restart).
func ToggleWakeDevice(name string) error {
	for _, c := range name {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return errors.New("invalid device name")
		}
	}
	_, err := RunRoot("echo " + name + " > /proc/acpi/wakeup")
	return err
}

// ---------------------------------------------------------------------------
// Swap, zram and hibernation readiness
// ---------------------------------------------------------------------------

type SwapArea struct {
	Name string
	Type string // partition, file, zram
	Size uint64
	Used uint64
}

func SwapAreas() []SwapArea {
	return parseProcSwaps(ReadFile("/proc/swaps"))
}

func parseProcSwaps(s string) []SwapArea {
	var res []SwapArea
	for _, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if len(f) < 4 || f[0] == "Filename" {
			continue
		}
		a := SwapArea{Name: f[0], Type: f[1]}
		if strings.Contains(f[0], "/zram") {
			a.Type = "zram"
		}
		size, _ := strconv.ParseUint(f[2], 10, 64)
		used, _ := strconv.ParseUint(f[3], 10, 64)
		a.Size, a.Used = size*1024, used*1024
		res = append(res, a)
	}
	return res
}

// HibernateBlockers explains why hibernation isn't possible, in plain words.
// Empty means nothing obvious is in the way.
func HibernateBlockers() []string {
	mem := ReadMemInfo()
	var disk uint64
	for _, a := range SwapAreas() {
		if a.Type != "zram" {
			disk += a.Size
		}
	}
	return hibernateBlockers(mem.Total, disk, KernelLockdown(), ReadFile("/proc/cmdline"), fileExists("/sys/power/disk"))
}

func hibernateBlockers(ram, diskSwap uint64, lockdown, cmdline string, hasDisk bool) []string {
	var res []string
	if !hasDisk {
		res = append(res, "The kernel was built without hibernation support")
	}
	if lockdown != "" && lockdown != "none" {
		res = append(res, "Secure Boot lockdown blocks hibernation on this kernel")
	}
	switch {
	case diskSwap == 0:
		res = append(res, "There's no swap space on disk to save memory to (zram doesn't count)")
	case diskSwap < ram:
		res = append(res, fmt.Sprintf("Swap (%s) is smaller than memory (%s), so a full session may not fit", HumanBytes(diskSwap), HumanBytes(ram)))
	}
	if diskSwap > 0 && !strings.Contains(cmdline, "resume=") {
		res = append(res, "The kernel isn't told where to resume from (no resume= option), unless your systemd sets it up automatically")
	}
	return res
}

// ---------------------------------------------------------------------------
// zram (systemd zram-generator, Fedora's default)
// ---------------------------------------------------------------------------

const zramConf = "/etc/systemd/zram-generator.conf"

// ZramGenerator reports whether zram-generator is installed and the
// configured size expression (e.g. "min(ram / 2, 8192)").
func ZramGenerator() (installed bool, size string) {
	for _, p := range []string{"/usr/lib/systemd/system-generators/zram-generator", "/lib/systemd/system-generators/zram-generator"} {
		if fileExists(p) {
			installed = true
		}
	}
	for _, p := range []string{zramConf, "/usr/lib/systemd/zram-generator.conf"} {
		for _, l := range strings.Split(ReadFile(p), "\n") {
			k, v, ok := strings.Cut(l, "=")
			if ok && strings.TrimSpace(k) == "zram-size" {
				return installed, strings.TrimSpace(v)
			}
		}
	}
	return installed, ""
}

// ZramSizes maps choices to zram-generator expressions.
var ZramSizes = []struct{ Label, Expr string }{
	{"Quarter of memory", "ram / 4"},
	{"Half of memory", "min(ram / 2, 8192)"},
	{"Same as memory", "min(ram, 16384)"},
}

func SetZramSize(expr string) error {
	ok := false
	for _, z := range ZramSizes {
		ok = ok || z.Expr == expr
	}
	if !ok {
		return errors.New("invalid zram size")
	}
	conf := "# Written by Linux Centre\n[zram0]\nzram-size = " + expr + "\ncompression-algorithm = zstd\n"
	_, err := RunRoot(fmt.Sprintf("cat > %s <<'LCEOF'\n%sLCEOF\nsystemctl daemon-reload", zramConf, conf))
	return err
}
