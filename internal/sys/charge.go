package sys

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Battery charge limits
//
// There is no single kernel interface for this. Vendors fall into a few
// families, tried in order:
//
//   - Dell (dell_laptop, 6.12+): charge_types must be "Custom" before the
//     start/end thresholds take effect.
//   - Numeric thresholds: charge_control_end_threshold (+ _start_), or the
//     older charge_stop_threshold. ThinkPad, ASUS, Huawei, MSI, Framework
//     (cros_charge-control), Apple under Asahi (80/100 only), and others.
//   - A fixed "battery care" mode the user can only switch on or off:
//     charge_types with Long_Life (Lenovo IdeaPad/ThinkBook on 6.17+), the
//     older ideapad conservation_mode file, and LG Gram's battery_care_limit.
//   - Huawei's platform file, which takes "start end" in one write.
// ---------------------------------------------------------------------------

type ChargeKind int

const (
	ChargeNone      ChargeKind = iota
	ChargeThreshold            // a percentage the user picks
	ChargeCareMode             // on/off; the firmware picks the level
)

type ChargeControl struct {
	Kind ChargeKind
	// Limit is the effective stop level: 100 means "charge to full".
	// For care mode it is CareLevel when on (or 0 if the firmware doesn't
	// say), 100 when off.
	Limit int
	// Choices are the percentages offered in the UI (always ending in 100).
	Choices []int
	// CareLevel is the fixed level care mode charges to, or 0 if unknown.
	CareLevel int
	// Note is a short model-specific hint shown under the control.
	Note string

	backend   string // dell, threshold, huawei, types, ideapad, lg
	endPath   string
	startPath string
	typesPath string
	modePath  string
}

func (c ChargeControl) Supported() bool { return c.Kind != ChargeNone }

// CareOn reports whether a care-mode laptop is currently limiting.
func (c ChargeControl) CareOn() bool { return c.Kind == ChargeCareMode && c.Limit < 100 }

// ReadChargeControl inspects a battery directory such as
// /sys/class/power_supply/BAT0.
func ReadChargeControl(batDir string) ChargeControl {
	return readChargeControl(batDir, "/sys")
}

// readChargeControl takes the sysfs root as a parameter so tests can point
// it at a fake tree.
func readChargeControl(batDir, sysRoot string) ChargeControl {
	c := ChargeControl{Kind: ChargeNone, Limit: 100}
	vendor := strings.ToLower(ReadFile(filepath.Join(sysRoot, "class/dmi/id/sys_vendor")))
	types := ReadFile(filepath.Join(batDir, "charge_types"))
	end, start := "", ""
	for _, n := range []string{"charge_control_end_threshold", "charge_stop_threshold"} {
		if p := filepath.Join(batDir, n); fileExists(p) {
			end = p
			break
		}
	}
	for _, n := range []string{"charge_control_start_threshold", "charge_start_threshold"} {
		if p := filepath.Join(batDir, n); fileExists(p) {
			start = p
			break
		}
	}

	switch {
	case end != "" && chargeTypeAvailable(types, "Custom"):
		// Dell: thresholds only apply while charge_types is Custom.
		c.Kind, c.backend = ChargeThreshold, "dell"
		c.endPath, c.startPath, c.typesPath = end, start, filepath.Join(batDir, "charge_types")
		c.Choices = []int{60, 80, 90, 100}
		if chargeTypeActive(types) == "Custom" {
			if v, ok := ReadInt(end); ok {
				c.Limit = int(v)
			}
		}
		c.Note = "If this doesn't stick, remove the BIOS administrator password first. Dell blocks charge settings while one is set."
		return c

	case end != "":
		c.Kind, c.backend = ChargeThreshold, "threshold"
		c.endPath, c.startPath = end, start
		if v, ok := ReadInt(end); ok && v > 0 {
			c.Limit = int(v)
		}
		switch {
		case strings.Contains(batDir, "macsmc"):
			c.Choices = []int{80, 100} // Apple firmware only knows these two
		case strings.Contains(vendor, "asus"):
			// Many ASUS models silently ignore anything except 40/60/80.
			c.Choices = []int{40, 60, 80, 100}
			c.Note = "ASUS firmware forgets the limit when the laptop powers on, so Linux Centre sets it again at every start and wake."
		default:
			c.Choices = []int{60, 80, 90, 100}
		}
		if pathExists(filepath.Join(sysRoot, "module/cros_charge_control")) {
			c.Note = "On Framework laptops recent firmware can ignore this. If the limit doesn't hold, set it in BIOS setup instead."
		}
		return c
	}

	if hw := firstGlob(filepath.Join(sysRoot, "devices/platform/huawei-wmi/charge_control_thresholds")); hw != "" {
		c.Kind, c.backend, c.modePath = ChargeThreshold, "huawei", hw
		c.Choices = []int{60, 80, 90, 100}
		var s, e int
		if n, _ := fmt.Sscanf(ReadFile(hw), "%d %d", &s, &e); n == 2 && e > 0 {
			c.Limit = e
		}
		return c
	}

	if chargeTypeAvailable(types, "Long_Life") {
		c.Kind, c.backend = ChargeCareMode, "types"
		c.typesPath = filepath.Join(batDir, "charge_types")
		if chargeTypeActive(types) == "Long_Life" {
			c.Limit = 0
		}
		c.Note = "Lenovo picks the exact level (usually 60–80%, depending on the model)."
		return c
	}
	if p := firstGlob(filepath.Join(sysRoot, "bus/platform/drivers/ideapad_acpi/VPC2004:*/conservation_mode")); p != "" {
		c.Kind, c.backend, c.modePath = ChargeCareMode, "ideapad", p
		if ReadFile(p) == "1" {
			c.Limit = 0
		}
		c.Note = "Lenovo picks the exact level (usually 60–80%, depending on the model)."
		return c
	}
	if p := firstGlob(filepath.Join(sysRoot, "devices/platform/lg-laptop/battery_care_limit")); p != "" {
		c.Kind, c.backend, c.modePath = ChargeCareMode, "lg", p
		c.CareLevel = 80
		if v, ok := ReadInt(p); ok && v == 80 {
			c.Limit = 80
		}
		return c
	}
	return c
}

// chargeTypeActive returns the bracketed entry of a charge_types file,
// e.g. "Fast [Standard] Long_Life" → "Standard".
func chargeTypeActive(s string) string {
	for _, f := range strings.Fields(s) {
		if strings.HasPrefix(f, "[") && strings.HasSuffix(f, "]") {
			return strings.Trim(f, "[]")
		}
	}
	return ""
}

func chargeTypeAvailable(s, want string) bool {
	for _, f := range strings.Fields(s) {
		if strings.Trim(f, "[]") == want {
			return true
		}
	}
	return false
}

func firstGlob(pattern string) string {
	m, _ := filepath.Glob(pattern)
	if len(m) == 0 {
		return ""
	}
	return m[0]
}

// chargeScript returns the shell commands that apply a limit. It contains
// no "$" or "%" so it can go into a systemd ExecStart= line unchanged.
// percent is the stop level; for care mode anything below 100 means "on".
func chargeScript(c ChargeControl, percent int) (string, error) {
	q := Quote
	var lines []string
	switch c.backend {
	case "dell":
		if percent >= 100 {
			lines = append(lines, "echo Standard > "+q(c.typesPath))
			break
		}
		// Dell wants start ≤ end − 5, start in 50–95, end in 55–100.
		st := max(50, percent-5)
		lines = append(lines, "echo Custom > "+q(c.typesPath))
		if c.startPath != "" {
			// Lower the start first so the new end never sits below it.
			lines = append(lines, optional("echo 50 > "+q(c.startPath)))
		}
		lines = append(lines, fmt.Sprintf("echo %d > %s", percent, q(c.endPath)))
		if c.startPath != "" {
			lines = append(lines, fmt.Sprintf("echo %d > %s", st, q(c.startPath)))
		}
	case "threshold":
		if c.startPath != "" {
			// Drivers such as thinkpad_acpi reject start ≥ end, so move the
			// start out of the way before changing the end.
			lines = append(lines, optional("echo 0 > "+q(c.startPath)))
		}
		lines = append(lines, fmt.Sprintf("echo %d > %s", percent, q(c.endPath)))
		if c.startPath != "" && percent < 100 {
			lines = append(lines, optional(fmt.Sprintf("echo %d > %s", percent-5, q(c.startPath))))
		}
	case "huawei":
		if percent >= 100 {
			lines = append(lines, "echo '0 100' > "+q(c.modePath))
		} else {
			lines = append(lines, fmt.Sprintf("echo '%d %d' > %s", percent-5, percent, q(c.modePath)))
		}
	case "types":
		v := "Long_Life"
		if percent >= 100 {
			v = "Standard"
		}
		lines = append(lines, "echo "+v+" > "+q(c.typesPath))
	case "ideapad":
		v := "1"
		if percent >= 100 {
			v = "0"
		}
		lines = append(lines, "echo "+v+" > "+q(c.modePath))
	case "lg":
		v := "80"
		if percent >= 100 {
			v = "100"
		}
		lines = append(lines, "echo "+v+" > "+q(c.modePath))
	default:
		return "", errors.New("this battery does not support a charge limit")
	}
	return strings.Join(lines, " && "), nil
}

// optional wraps a command whose failure shouldn't stop the rest.
func optional(cmd string) string { return "{ " + cmd + " 2>/dev/null || true; }" }

const chargeLimitUnit = "/etc/systemd/system/linux-centre-charge-limit.service"

// The unit runs at boot and again after every resume, because several
// vendors (ASUS, Huawei, IdeaPad after hibernate) reset the value.
const chargeUnitTargets = "suspend.target hibernate.target hybrid-sleep.target suspend-then-hibernate.target"

// ErrChargeIgnored is returned when the value was written but the firmware
// didn't keep it.
var ErrChargeIgnored = errors.New("your laptop didn't accept that limit")

// SetChargeLimit applies the limit, installs a systemd unit so it survives
// reboots and resumes, and then reads it back to make sure the firmware
// actually kept it.
func SetChargeLimit(batDir string, c ChargeControl, percent int) error {
	if !c.Supported() {
		return errors.New("this battery does not support a charge limit")
	}
	if percent < 40 || percent > 100 {
		return errors.New("limit must be between 40% and 100%")
	}
	apply, err := chargeScript(c, percent)
	if err != nil {
		return err
	}
	var script string
	if percent >= 100 {
		script = fmt.Sprintf("{ %s; } || exit 1\nsystemctl disable --now linux-centre-charge-limit.service 2>/dev/null; rm -f %s; systemctl daemon-reload", apply, chargeLimitUnit)
	} else {
		unit := fmt.Sprintf(`[Unit]
Description=Battery charge limit (set by Linux Centre)
After=multi-user.target %[1]s

[Service]
Type=oneshot
ExecStart=/bin/sh -c %[2]s

[Install]
WantedBy=multi-user.target %[1]s
`, chargeUnitTargets, systemdQuote(apply))
		// reenable (not enable) so units written by older versions pick up
		// the resume targets.
		script = fmt.Sprintf("{ %s; } || exit 1\ncat > %s <<'LCEOF'\n%sLCEOF\nsystemctl daemon-reload && systemctl reenable linux-centre-charge-limit.service", apply, chargeLimitUnit, unit)
	}
	if _, err := RunRoot(script); err != nil {
		return err
	}
	// Some firmware accepts the write and then quietly puts the old value
	// back, so give it a moment and check.
	time.Sleep(1500 * time.Millisecond)
	got := ReadChargeControl(batDir)
	want := percent
	if c.Kind == ChargeCareMode {
		if (percent < 100) != got.CareOn() {
			return ErrChargeIgnored
		}
		return nil
	}
	if got.Limit != want {
		return fmt.Errorf("%w: it's still at %d%%. Some models only allow certain values", ErrChargeIgnored, got.Limit)
	}
	return nil
}

// ChargeLimitKept reports whether a limit is re-applied at boot.
func ChargeLimitKept() bool {
	_, err := os.Stat(chargeLimitUnit)
	return err == nil
}

// ---------------------------------------------------------------------------
// Charge behaviour (ThinkPad, cros-ec, Dell, ...): "auto", "inhibit-charge",
// "force-discharge".
// ---------------------------------------------------------------------------

// ChargeBehaviour returns the active value and the available ones, or ""
// when the battery doesn't expose it.
func ChargeBehaviour(batDir string) (current string, available []string) {
	s := ReadFile(filepath.Join(batDir, "charge_behaviour"))
	if s == "" {
		return "", nil
	}
	for _, f := range strings.Fields(s) {
		v := strings.Trim(f, "[]")
		if v != f {
			current = v
		}
		available = append(available, v)
	}
	return current, available
}

func SetChargeBehaviour(batDir, v string) error {
	switch v {
	case "auto", "inhibit-charge", "force-discharge", "inhibit-charge-awake":
	default:
		return errors.New("invalid charge behaviour")
	}
	_, err := RunRoot("echo " + v + " > " + Quote(filepath.Join(batDir, "charge_behaviour")))
	return err
}
