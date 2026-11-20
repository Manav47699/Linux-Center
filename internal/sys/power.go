package sys

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Battery struct {
	Present         bool
	Name            string
	Percent         int
	Status          string // Charging, Discharging, Full, Not charging
	HealthPercent   int    // full / design
	Cycles          int
	PowerW          float64
	EnergyNowWh     float64
	EnergyFullWh    float64
	EnergyDesignWh  float64
	TimeLeft        time.Duration
	Technology      string
	Vendor          string
	Model           string
	ChargeLimit     int // -1 when not supported
	ChargeLimitPath string
	OnAC            bool
}

func ReadBattery() Battery {
	b := Battery{ChargeLimit: -1}
	bats, _ := filepath.Glob("/sys/class/power_supply/BAT*")
	if len(bats) == 0 {
		// Some laptops use names like "CMB0" or "battery".
		all, _ := filepath.Glob("/sys/class/power_supply/*")
		for _, p := range all {
			if ReadFile(filepath.Join(p, "type")) == "Battery" && ReadFile(filepath.Join(p, "scope")) != "Device" {
				bats = append(bats, p)
			}
		}
	}
	b.OnAC = onACPower()
	if len(bats) == 0 {
		return b
	}
	d := bats[0]
	b.Present = ReadFile(filepath.Join(d, "present")) != "0"
	b.Name = filepath.Base(d)
	if v, ok := ReadInt(filepath.Join(d, "capacity")); ok {
		b.Percent = int(v)
	}
	b.Status = ReadFile(filepath.Join(d, "status"))
	if v, ok := ReadInt(filepath.Join(d, "cycle_count")); ok {
		b.Cycles = int(v)
	}
	b.Technology = ReadFile(filepath.Join(d, "technology"))
	b.Vendor = ReadFile(filepath.Join(d, "manufacturer"))
	b.Model = ReadFile(filepath.Join(d, "model_name"))

	// Energy is reported either in µWh (energy_*) or µAh (charge_*).
	read := func(name string) float64 {
		v, _ := ReadInt(filepath.Join(d, name))
		return float64(v)
	}
	if _, ok := ReadInt(filepath.Join(d, "energy_full")); ok {
		b.EnergyNowWh = read("energy_now") / 1e6
		b.EnergyFullWh = read("energy_full") / 1e6
		b.EnergyDesignWh = read("energy_full_design") / 1e6
		b.PowerW = read("power_now") / 1e6
	} else {
		volts := read("voltage_min_design") / 1e6
		if volts == 0 {
			volts = read("voltage_now") / 1e6
		}
		b.EnergyNowWh = read("charge_now") / 1e6 * volts
		b.EnergyFullWh = read("charge_full") / 1e6 * volts
		b.EnergyDesignWh = read("charge_full_design") / 1e6 * volts
		b.PowerW = read("current_now") / 1e6 * (read("voltage_now") / 1e6)
	}
	if b.EnergyDesignWh > 0 {
		b.HealthPercent = int(b.EnergyFullWh / b.EnergyDesignWh * 100)
		if b.HealthPercent > 100 {
			b.HealthPercent = 100
		}
	}
	if b.PowerW > 0.1 {
		switch b.Status {
		case "Discharging":
			b.TimeLeft = time.Duration(b.EnergyNowWh / b.PowerW * float64(time.Hour))
		case "Charging":
			b.TimeLeft = time.Duration((b.EnergyFullWh - b.EnergyNowWh) / b.PowerW * float64(time.Hour))
		}
	}
	for _, name := range []string{"charge_control_end_threshold", "charge_stop_threshold"} {
		p := filepath.Join(d, name)
		if v, ok := ReadInt(p); ok {
			b.ChargeLimit = int(v)
			b.ChargeLimitPath = p
			break
		}
	}
	return b
}

func onACPower() bool {
	all, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, p := range all {
		if ReadFile(filepath.Join(p, "type")) == "Mains" && ReadFile(filepath.Join(p, "online")) == "1" {
			return true
		}
	}
	return false
}

const chargeLimitUnit = "/etc/systemd/system/linux-centre-charge-limit.service"

// SetChargeLimit writes the threshold and installs a tiny systemd unit so
// the limit survives a reboot (firmware resets it otherwise).
func SetChargeLimit(b Battery, percent int) error {
	if b.ChargeLimitPath == "" {
		return errors.New("this battery does not support a charge limit")
	}
	if percent < 50 || percent > 100 {
		return errors.New("limit must be between 50% and 100%")
	}
	p := Quote(b.ChargeLimitPath)
	var script string
	if percent == 100 {
		script = fmt.Sprintf("echo 100 > %s; systemctl disable --now linux-centre-charge-limit.service 2>/dev/null; rm -f %s; systemctl daemon-reload", p, chargeLimitUnit)
	} else {
		unit := fmt.Sprintf(`[Unit]
Description=Battery charge limit (set by Linux Centre)
After=multi-user.target

[Service]
Type=oneshot
ExecStart=/bin/sh -c %s

[Install]
WantedBy=multi-user.target
`, systemdQuote(fmt.Sprintf("echo %d > %s", percent, Quote(b.ChargeLimitPath))))
		script = fmt.Sprintf("echo %d > %s && cat > %s <<'LCEOF'\n%sLCEOF\nsystemctl daemon-reload && systemctl enable linux-centre-charge-limit.service", percent, p, chargeLimitUnit, unit)
	}
	_, err := RunRoot(script)
	return err
}

// ---------------------------------------------------------------------------
// Power profiles and CPU tuning
// ---------------------------------------------------------------------------

func HasPowerProfiles() bool { return Has("powerprofilesctl") }

func PowerProfiles() (current string, available []string) {
	out, err := Run("powerprofilesctl", "list")
	if err != nil {
		return "", nil
	}
	// Profile headers look like "* performance:" or "  balanced:"; the
	// indented detail lines underneath ("CpuDriver:\tintel_pstate") always
	// carry a value after the colon.
	for _, l := range strings.Split(out, "\n") {
		t := strings.TrimSpace(l)
		if !strings.HasSuffix(t, ":") {
			continue
		}
		marked := strings.HasPrefix(t, "*")
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(t, "*"), ":"))
		if name == "" || strings.ContainsAny(name, ": \t") {
			continue
		}
		if marked {
			current = name
		}
		available = append([]string{name}, available...)
	}
	return
}

func SetPowerProfile(p string) error {
	_, err := Run("powerprofilesctl", "set", p)
	return err
}

func CPUGovernor() (current string, available []string) {
	current = ReadFile("/sys/devices/system/cpu/cpu0/cpufreq/scaling_governor")
	available = strings.Fields(ReadFile("/sys/devices/system/cpu/cpu0/cpufreq/scaling_available_governors"))
	return
}

func SetCPUGovernor(g string) error {
	for _, c := range g {
		if !(c >= 'a' && c <= 'z') {
			return errors.New("invalid governor")
		}
	}
	_, err := RunRoot(fmt.Sprintf("for f in /sys/devices/system/cpu/cpu[0-9]*/cpufreq/scaling_governor; do echo %s > \"$f\"; done", g))
	return err
}

// Turbo returns whether turbo boost is enabled and whether it is
// controllable on this machine.
func Turbo() (enabled, supported bool) {
	if v, ok := ReadInt("/sys/devices/system/cpu/intel_pstate/no_turbo"); ok {
		return v == 0, true
	}
	if v, ok := ReadInt("/sys/devices/system/cpu/cpufreq/boost"); ok {
		return v == 1, true
	}
	return false, false
}

func SetTurbo(on bool) error {
	if _, ok := ReadInt("/sys/devices/system/cpu/intel_pstate/no_turbo"); ok {
		v := "1"
		if on {
			v = "0"
		}
		_, err := RunRoot("echo " + v + " > /sys/devices/system/cpu/intel_pstate/no_turbo")
		return err
	}
	v := "0"
	if on {
		v = "1"
	}
	_, err := RunRoot("echo " + v + " > /sys/devices/system/cpu/cpufreq/boost")
	return err
}

// ---------------------------------------------------------------------------
// Session actions
// ---------------------------------------------------------------------------

func Suspend() error  { _, err := Run("systemctl", "suspend"); return err }
func Reboot() error   { _, err := Run("systemctl", "reboot"); return err }
func PowerOff() error { _, err := Run("systemctl", "poweroff"); return err }
func RebootToFirmware() error {
	_, err := Run("systemctl", "reboot", "--firmware-setup")
	return err
}

func CanHibernate() bool {
	out, _ := Run("busctl", "call", "org.freedesktop.login1", "/org/freedesktop/login1", "org.freedesktop.login1.Manager", "CanHibernate")
	return strings.Contains(out, `"yes"`)
}

func Hibernate() error { _, err := Run("systemctl", "hibernate"); return err }

func LockScreen() error {
	if _, err := Run("loginctl", "lock-session"); err == nil {
		return nil
	}
	return Start("xdg-screensaver", "lock")
}

func LogOut() error {
	// Ask the running desktop first: with several desktops installed, the
	// first tool found on PATH may belong to a different one.
	de := strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP"))
	try := func(name string, args ...string) bool {
		return Has(name) && Start(name, args...) == nil
	}
	switch {
	case strings.Contains(de, "KDE"):
		for _, q := range []string{"qdbus6", "qdbus-qt6", "qdbus", "qdbus-qt5"} {
			if try(q, "org.kde.Shutdown", "/Shutdown", "logout") {
				return nil
			}
		}
	case strings.Contains(de, "CINNAMON") || strings.Contains(de, "X-CINNAMON"):
		if try("cinnamon-session-quit", "--logout", "--no-prompt") {
			return nil
		}
	case strings.Contains(de, "XFCE"):
		if try("xfce4-session-logout", "--logout") {
			return nil
		}
	case strings.Contains(de, "MATE"):
		if try("mate-session-save", "--logout") {
			return nil
		}
	case strings.Contains(de, "LXQT"):
		if try("lxqt-leave", "--logout") {
			return nil
		}
	case strings.Contains(de, "GNOME") || strings.Contains(de, "UNITY") || strings.Contains(de, "BUDGIE") || strings.Contains(de, "PANTHEON"):
		if try("gnome-session-quit", "--logout", "--no-prompt") {
			return nil
		}
	}
	id := os.Getenv("XDG_SESSION_ID")
	if id == "" {
		return errors.New("could not determine the current session")
	}
	_, err := Run("loginctl", "terminate-session", id)
	return err
}

func parseUint(s string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(s))
	return v
}
