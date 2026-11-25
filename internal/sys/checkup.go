package sys

import (
	"bufio"
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// ---------------------------------------------------------------------------
// Security status. Everything here is read-only and needs no root.
// ---------------------------------------------------------------------------

type SecureBoot int

const (
	SecureBootUnknown SecureBoot = iota
	SecureBootOn
	SecureBootOff
	SecureBootNoUEFI // legacy BIOS boot: Secure Boot doesn't apply
)

// pathExists is fileExists for directories too.
func pathExists(p string) bool { _, err := os.Stat(p); return err == nil }

const secureBootVar = "/sys/firmware/efi/efivars/SecureBoot-8be4df61-93ca-11d2-aa0d-00e098032b8c"

func SecureBootState() SecureBoot {
	if !pathExists("/sys/firmware/efi") {
		return SecureBootNoUEFI
	}
	b, err := os.ReadFile(secureBootVar)
	// efivarfs files start with 4 bytes of attributes; the value follows.
	if err != nil || len(b) < 5 {
		return SecureBootUnknown
	}
	if b[4] == 1 {
		return SecureBootOn
	}
	return SecureBootOff
}

// Encryption describes whether the system and home folders sit on an
// encrypted (LUKS / dm-crypt) device.
type Encryption struct {
	Root, Home   bool
	HomeSeparate bool // /home is its own filesystem
	Known        bool
}

func DiskEncryption() Encryption {
	var e Encryption
	if !Has("findmnt") || !Has("lsblk") {
		return e
	}
	root, rootOK := mountEncrypted("/")
	if !rootOK {
		return e
	}
	e.Known, e.Root, e.Home = true, root, root
	src := func(m string) string { s, _ := Run("findmnt", "-no", "SOURCE", m); return s }
	if h := src("/home"); h != "" && h != src("/") {
		e.HomeSeparate = true
		e.Home, _ = mountEncrypted("/home")
	}
	return e
}

func mountEncrypted(mount string) (enc, ok bool) {
	src, err := Run("findmnt", "-no", "SOURCE", mount)
	if err != nil || src == "" {
		return false, false
	}
	// btrfs subvolumes show up as /dev/x[/@home].
	if i := strings.IndexByte(src, '['); i > 0 {
		src = src[:i]
	}
	if !strings.HasPrefix(src, "/dev/") {
		return false, false // tmpfs, overlay, network mounts...
	}
	// -s walks from the device up through everything it sits on.
	out, err := Run("lsblk", "-s", "-n", "-o", "TYPE,FSTYPE", src)
	if err != nil {
		return false, false
	}
	return lsblkHasCrypt(out), true
}

func lsblkHasCrypt(out string) bool {
	for _, l := range strings.Split(out, "\n") {
		for _, f := range strings.Fields(strings.Trim(l, "└─├│ ")) {
			if f == "crypt" || f == "crypto_LUKS" {
				return true
			}
		}
	}
	return false
}

// HostSecurityID is fwupd's firmware security level, e.g. "HSI:2" (0–5,
// higher is better; "!" means runtime issues were found). Empty when fwupd
// isn't available or doesn't support the platform.
func HostSecurityID() string {
	conn, err := dbus.SystemBus()
	if err != nil {
		return ""
	}
	v, err := conn.Object("org.freedesktop.fwupd", "/").GetProperty("org.freedesktop.fwupd.HostSecurityId")
	if err != nil {
		return ""
	}
	s, _ := v.Value().(string)
	// "HSI:0! (v2.0.20)" → "HSI:0!"
	if i := strings.IndexByte(s, ' '); i > 0 {
		s = s[:i]
	}
	return s
}

// HSILevel returns the numeric level and whether runtime problems were
// flagged, or -1 when unknown.
func HSILevel(id string) (level int, issues bool) {
	s := strings.TrimPrefix(id, "HSI:")
	if s == id || s == "" {
		return -1, false
	}
	issues = strings.Contains(s, "!")
	n, err := strconv.Atoi(strings.TrimRight(s, "!"))
	if err != nil {
		return -1, false
	}
	return n, issues
}

// KernelLockdown returns "none", "integrity" or "confidentiality", or "".
func KernelLockdown() string {
	return chargeTypeActive(ReadFile("/sys/kernel/security/lockdown"))
}

// ---------------------------------------------------------------------------
// Startup time
// ---------------------------------------------------------------------------

type BootTimes struct {
	Firmware, Loader, Kernel, Initrd, Userspace, Total time.Duration
	Graphical                                          time.Duration // when the login screen was ready, in userspace
}

type SlowUnit struct {
	Unit string
	Time time.Duration
	// SafeToDisable marks units whose only job is to wait (for the
	// network, usually) and which rarely matter on a desktop.
	SafeToDisable bool
}

// Units that only wait for something and slow startup down without doing
// work of their own.
var waitUnits = map[string]bool{
	"NetworkManager-wait-online.service":   true,
	"systemd-networkd-wait-online.service": true,
}

func ReadBootTimes() (BootTimes, bool) {
	out, err := Run("systemd-analyze", "time")
	if err != nil {
		return BootTimes{}, false
	}
	return parseBootTimes(out)
}

// parseBootTimes reads "Startup finished in 6.5s (firmware) + 2.5s (loader)
// + 2.0s (kernel) + 9.3s (userspace) = 20.4s".
func parseBootTimes(out string) (BootTimes, bool) {
	var b BootTimes
	line := firstMatchingLine(out, "Startup finished in")
	if line == "" {
		return b, false
	}
	body := strings.TrimPrefix(line, "Startup finished in ")
	parts := strings.Split(body, "=")
	if len(parts) == 2 {
		b.Total = parseSystemdDuration(strings.TrimSpace(parts[1]))
	}
	for _, seg := range strings.Split(parts[0], "+") {
		seg = strings.TrimSpace(seg)
		i := strings.Index(seg, "(")
		if i < 0 {
			continue
		}
		d := parseSystemdDuration(strings.TrimSpace(seg[:i]))
		switch strings.Trim(seg[i:], "() ") {
		case "firmware":
			b.Firmware = d
		case "loader":
			b.Loader = d
		case "kernel":
			b.Kernel = d
		case "initrd":
			b.Initrd = d
		case "userspace":
			b.Userspace = d
		}
	}
	if g := firstMatchingLine(out, "graphical.target reached after"); g != "" {
		s := strings.TrimPrefix(g, "graphical.target reached after ")
		s = strings.TrimSuffix(strings.TrimSpace(s), " in userspace.")
		b.Graphical = parseSystemdDuration(s)
	}
	return b, b.Total > 0
}

func SlowestUnits(n int) []SlowUnit {
	out, err := Run("systemd-analyze", "blame", "--no-pager")
	if err != nil {
		return nil
	}
	return parseBlame(out, n)
}

func parseBlame(out string, n int) []SlowUnit {
	var res []SlowUnit
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		unit := f[len(f)-1]
		d := parseSystemdDuration(strings.Join(f[:len(f)-1], " "))
		if d <= 0 {
			continue
		}
		res = append(res, SlowUnit{Unit: unit, Time: d, SafeToDisable: waitUnits[unit]})
		if len(res) == n {
			break
		}
	}
	return res
}

// parseSystemdDuration understands systemd's "1min 2.345s", "345ms",
// "1h 2min", "12us".
func parseSystemdDuration(s string) time.Duration {
	var total time.Duration
	for _, tok := range strings.Fields(s) {
		i := strings.IndexFunc(tok, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
		if i <= 0 {
			return 0
		}
		v, err := strconv.ParseFloat(tok[:i], 64)
		if err != nil {
			return 0
		}
		unit := map[string]time.Duration{
			"us": time.Microsecond, "ms": time.Millisecond, "s": time.Second,
			"min": time.Minute, "h": time.Hour, "d": 24 * time.Hour,
		}[tok[i:]]
		if unit == 0 {
			return 0
		}
		total += time.Duration(v * float64(unit))
	}
	return total
}

func firstMatchingLine(s, prefix string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, prefix) {
			return l
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// Failed services
// ---------------------------------------------------------------------------

type FailedUnit struct {
	Service
	Result string // systemd's Result=, e.g. "exit-code"
	Why    string // Result explained in plain words
}

// FailedUnits lists failed system and user units with an explanation.
func FailedUnits() []FailedUnit {
	var out []FailedUnit
	for _, user := range []bool{false, true} {
		args := []string{"--failed", "--plain", "--no-legend", "--no-pager"}
		if user {
			args = append([]string{"--user"}, args...)
		}
		txt, err := Run("systemctl", args...)
		if err != nil {
			continue
		}
		for _, f := range parseFailedList(txt) {
			f.User = user
			show := []string{"show", "-p", "Result", "--value", "--", f.Unit}
			if user {
				show = append([]string{"--user"}, show...)
			}
			f.Result, _ = Run("systemctl", show...)
			f.Why = explainResult(f.Result)
			out = append(out, f)
		}
	}
	return out
}

func parseFailedList(txt string) []FailedUnit {
	var out []FailedUnit
	for _, l := range strings.Split(txt, "\n") {
		f := strings.Fields(l)
		if len(f) > 0 && (f[0] == "●" || f[0] == "*") {
			f = f[1:]
		}
		if len(f) < 4 {
			continue
		}
		u := FailedUnit{Service: Service{Unit: f[0], Active: f[2], Sub: f[3]}}
		if len(f) > 4 {
			u.Description = strings.Join(f[4:], " ")
		}
		out = append(out, u)
	}
	return out
}

func explainResult(r string) string {
	switch r {
	case "exit-code":
		return "The program stopped with an error."
	case "signal", "core-dump":
		return "The program crashed."
	case "timeout":
		return "It took too long to start, so the system gave up."
	case "start-limit-hit":
		return "It kept failing, so the system stopped trying."
	case "resources":
		return "Something it needs is missing: a file, a folder or a permission."
	case "watchdog":
		return "It stopped responding."
	case "oom-kill":
		return "The computer ran out of memory and stopped it."
	case "exec-condition", "condition":
		return "It didn't meet a condition it needs to run."
	case "protocol":
		return "It didn't report back to the system the way it should have."
	}
	return "It failed to start."
}

// UnitLog returns the last lines a unit wrote to the journal.
func UnitLog(s Service, lines int) string {
	args := []string{"-b", "--no-pager", "-o", "short", "-n", strconv.Itoa(lines)}
	if s.User {
		args = append(args, "--user-unit", s.Unit)
	} else {
		args = append(args, "-u", s.Unit)
	}
	out, _ := Run("journalctl", args...)
	return out
}

// ResetFailed clears a unit's failed state (systemctl asks polkit).
func ResetFailed(s Service) error {
	args := []string{"reset-failed", "--", s.Unit}
	if s.User {
		args = append([]string{"--user"}, args...)
	}
	_, err := Run("systemctl", args...)
	return err
}

// ---------------------------------------------------------------------------
// Errors from this boot
// ---------------------------------------------------------------------------

type ErrorGroup struct {
	Source   string // the program that logged it
	Count    int
	Sample   string // the most recent message
	Hint     string // plain-language explanation when we recognise it
	Harmless bool
}

// errorRules recognise common messages that look scary but usually
// aren't, or that have a simple explanation.
var errorRules = []struct {
	re       *regexp.Regexp
	hint     string
	harmless bool
}{
	{regexp.MustCompile(`(?i)ACPI (BIOS )?Error|ACPI Exception|AE_NOT_FOUND|AE_ALREADY_EXISTS`), "A bug in the computer's firmware tables. Very common and almost always harmless.", true},
	{regexp.MustCompile(`(?i)firmware: failed to load|Direct firmware load .* failed|failed to load firmware`), "A driver asked for a firmware file that isn't installed. Usually harmless unless that device doesn't work.", false},
	{regexp.MustCompile(`(?i)tainting kernel|module verification failed|out-of-tree module`), "A driver that isn't part of the standard kernel was loaded (NVIDIA, VirtualBox and similar). This is normal if you installed one.", true},
	{regexp.MustCompile(`(?i)i915.*GPU HANG|GPU hang`), "The Intel graphics chip froze and was reset. If it happens often, try updating the kernel and firmware.", false},
	{regexp.MustCompile(`(?i)amdgpu.*ring .* timeout|amdgpu.*GPU reset`), "The AMD graphics chip froze and was reset. If it happens often, try a newer kernel.", false},
	{regexp.MustCompile(`(?i)iwlwifi.*(Microcode SW error|firmware crashed)|ath1[01]k.*firmware crashed`), "The Wi-Fi card's firmware crashed and restarted. Updating firmware or the kernel often fixes this.", false},
	{regexp.MustCompile(`(?i)Bluetooth: hci\d+:.*(command .* tx timeout|Failed to|Malformed)`), "The Bluetooth adapter reported a hiccup during start-up. Harmless if Bluetooth works.", true},
	{regexp.MustCompile(`(?i)gkr-pam: unable to locate daemon control file|gnome-keyring`), "A keyring start-up message. Harmless.", true},
	{regexp.MustCompile(`(?i)Failed to start app-.*\.scope`), "An app launched at login didn't start properly. Usually harmless.", true},
	{regexp.MustCompile(`(?i)I/O error|Buffer I/O error|blk_update_request|critical medium error`), "A drive had trouble reading or writing. Check Drive health on the Storage page and keep a backup.", false},
	{regexp.MustCompile(`(?i)EXT4-fs error|BTRFS error|XFS .*corruption`), "The file system found a problem. Run a disk check from a live USB and keep a backup.", false},
	{regexp.MustCompile(`(?i)Out of memory|oom-kill`), "The computer ran out of memory and closed a program.", false},
	{regexp.MustCompile(`(?i)thermal|critical temperature|temperature above threshold`), "Something got very hot. Check vents and fans.", false},
	{regexp.MustCompile(`(?i)sap-server|sap_server_register`), "Bluetooth's SIM Access feature isn't supported on this computer. Harmless.", true},
	{regexp.MustCompile(`(?i)GDM_IS_REMOTE_DISPLAY`), "An internal check in the login screen. Harmless.", true},
	{regexp.MustCompile(`(?i)ucsi|typec`), "The USB-C controller reported a hiccup. Usually harmless.", true},
	{regexp.MustCompile(`(?i)Bluetooth.*hci.*Opcode`), "The Bluetooth adapter reported a hiccup. Harmless if Bluetooth works.", true},
}

func explainError(msg string) (hint string, harmless bool) {
	for _, r := range errorRules {
		if r.re.MatchString(msg) {
			return r.hint, r.harmless
		}
	}
	return "", false
}

// BootErrors groups this boot's error-level journal entries by program.
// Without the adm/systemd-journal group a user only sees their own
// messages, which is still useful.
func BootErrors(limit int) []ErrorGroup {
	out, err := RunTimeout(20*time.Second, "journalctl", "-b", "-p", "3", "-o", "json", "--no-pager", "-n", "500",
		"--output-fields=MESSAGE,SYSLOG_IDENTIFIER,_COMM")
	if err != nil && out == "" {
		return nil
	}
	return groupErrors(out, limit)
}

func groupErrors(jsonLines string, limit int) []ErrorGroup {
	type entry struct {
		Message json.RawMessage `json:"MESSAGE"`
		Ident   string          `json:"SYSLOG_IDENTIFIER"`
		Comm    string          `json:"_COMM"`
	}
	groups := map[string]*ErrorGroup{}
	var order []string
	sc := bufio.NewScanner(strings.NewReader(jsonLines))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var e entry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		msg := journalString(e.Message)
		if msg == "" {
			continue
		}
		src := e.Ident
		if src == "" {
			src = e.Comm
		}
		src = strings.Trim(src, "[]: ")
		if src == "" {
			src = "unknown"
		}
		hint, harmless := explainError(msg)
		key := src + "\x00" + hint
		g := groups[key]
		if g == nil {
			g = &ErrorGroup{Source: src, Hint: hint, Harmless: harmless}
			groups[key] = g
			order = append(order, key)
		}
		g.Count++
		g.Sample = firstLine(msg)
	}
	res := make([]ErrorGroup, 0, len(order))
	for _, k := range order {
		res = append(res, *groups[k])
	}
	// Real problems first, then by how often they happened.
	sort.SliceStable(res, func(i, j int) bool {
		if res[i].Harmless != res[j].Harmless {
			return !res[i].Harmless
		}
		return res[i].Count > res[j].Count
	})
	if len(res) > limit {
		res = res[:limit]
	}
	return res
}

// journalString decodes MESSAGE, which journalctl emits as a byte array
// when it isn't valid UTF-8.
func journalString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var b []byte
	var nums []int
	if json.Unmarshal(raw, &nums) == nil {
		for _, n := range nums {
			b = append(b, byte(n))
		}
		return strings.ToValidUTF8(string(b), "?")
	}
	return ""
}

// ---------------------------------------------------------------------------
// Kernel taint
// ---------------------------------------------------------------------------

var taintFlags = []string{
	0:  "a proprietary driver is loaded (for example NVIDIA)",
	1:  "a driver was force-loaded",
	2:  "the kernel is running on hardware outside its specification",
	3:  "a driver was force-removed",
	4:  "the processor reported a hardware error",
	5:  "bad memory pages were found",
	6:  "a user asked for it",
	7:  "the kernel hit a serious error earlier (oops)",
	8:  "the firmware's ACPI tables were overridden",
	9:  "the kernel logged a warning",
	10: "a driver from the staging area is loaded",
	11: "a firmware bug workaround is active",
	12: "a driver built outside the kernel is loaded",
	13: "an unsigned driver is loaded",
	14: "a soft lockup happened",
	15: "the kernel was live-patched",
	16: "an auxiliary taint is set",
	17: "the kernel was built with structure randomisation",
	18: "a test module is loaded",
}

// KernelTaint explains /proc/sys/kernel/tainted in plain words.
func KernelTaint() []string {
	v, ok := ReadInt("/proc/sys/kernel/tainted")
	if !ok {
		return nil
	}
	return decodeTaint(uint64(v))
}

func decodeTaint(v uint64) []string {
	var out []string
	for i, s := range taintFlags {
		if v&(1<<uint(i)) != 0 {
			out = append(out, s)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Raspberry Pi power and throttling
// ---------------------------------------------------------------------------

type PiThrottle struct {
	Known                                             bool
	UnderVoltNow, CappedNow, ThrottledNow, HotNow     bool
	UnderVoltSeen, CappedSeen, ThrottledSeen, HotSeen bool
	TempC                                             float64
}

func (p PiThrottle) AnyNow() bool { return p.UnderVoltNow || p.CappedNow || p.ThrottledNow || p.HotNow }
func (p PiThrottle) AnySeen() bool {
	return p.UnderVoltSeen || p.CappedSeen || p.ThrottledSeen || p.HotSeen
}

// IsRaspberryPi checks the device-tree model.
func IsRaspberryPi() bool {
	return strings.Contains(ReadFile("/proc/device-tree/model"), "Raspberry Pi")
}

func ReadPiThrottle() PiThrottle {
	var raw string
	if Has("vcgencmd") {
		if out, err := Run("vcgencmd", "get_throttled"); err == nil {
			raw = strings.TrimPrefix(out, "throttled=")
		}
	}
	if raw == "" {
		raw = ReadFile("/sys/devices/platform/soc/soc:firmware/get_throttled")
		if raw != "" && !strings.HasPrefix(raw, "0x") {
			raw = "0x" + raw
		}
	}
	p := parsePiThrottle(raw)
	if v, ok := ReadInt("/sys/class/thermal/thermal_zone0/temp"); ok {
		p.TempC = float64(v) / 1000
	}
	return p
}

func parsePiThrottle(raw string) PiThrottle {
	v, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(raw), "0x"), 16, 32)
	if err != nil {
		return PiThrottle{}
	}
	bit := func(n uint) bool { return v&(1<<n) != 0 }
	return PiThrottle{Known: true,
		UnderVoltNow: bit(0), CappedNow: bit(1), ThrottledNow: bit(2), HotNow: bit(3),
		UnderVoltSeen: bit(16), CappedSeen: bit(17), ThrottledSeen: bit(18), HotSeen: bit(19),
	}
}
