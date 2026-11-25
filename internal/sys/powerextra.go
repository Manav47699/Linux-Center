package sys

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/godbus/dbus/v5"
)

// ---------------------------------------------------------------------------
// Power profiles
//
// The D-Bus API is the contract: power-profiles-daemon and Fedora's
// tuned-ppd both implement it, but only the former ships powerprofilesctl.
// Without either, the kernel's platform_profile is used directly.
// ---------------------------------------------------------------------------

var ppBusNames = []struct{ name, path, iface string }{
	{"org.freedesktop.UPower.PowerProfiles", "/org/freedesktop/UPower/PowerProfiles", "org.freedesktop.UPower.PowerProfiles"},
	{"net.hadess.PowerProfiles", "/net/hadess/PowerProfiles", "net.hadess.PowerProfiles"},
}

const platformProfile = "/sys/firmware/acpi/platform_profile"

func ppObject() (dbus.BusObject, string, bool) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return nil, "", false
	}
	for _, n := range ppBusNames {
		var has bool
		if conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, n.name).Store(&has) == nil && has {
			return conn.Object(n.name, dbus.ObjectPath(n.path)), n.iface, true
		}
	}
	return nil, "", false
}

// PowerProfileDaemon reports whether a power-profiles daemon is running
// (it then owns CPU energy preference and platform profile).
func PowerProfileDaemon() bool {
	_, _, ok := ppObject()
	return ok
}

func HasPowerProfiles() bool {
	return PowerProfileDaemon() || Has("powerprofilesctl") || ReadFile(platformProfile+"_choices") != ""
}

var profileRank = map[string]int{
	"low-power": 0, "power-saver": 0, "cool": 1, "quiet": 2, "balanced": 3,
	"balanced-performance": 4, "performance": 5, "max-power": 6, "custom": 7,
}

func sortProfiles(p []string) {
	sort.SliceStable(p, func(i, j int) bool { return profileRank[p[i]] < profileRank[p[j]] })
}

func PowerProfiles() (current string, available []string) {
	if obj, iface, ok := ppObject(); ok {
		if v, err := obj.GetProperty(iface + ".ActiveProfile"); err == nil {
			current, _ = v.Value().(string)
		}
		if v, err := obj.GetProperty(iface + ".Profiles"); err == nil {
			if list, ok := v.Value().([]map[string]dbus.Variant); ok {
				for _, m := range list {
					if name, ok := m["Profile"].Value().(string); ok {
						available = append(available, name)
					}
				}
			}
		}
		if current != "" && len(available) > 0 {
			sortProfiles(available)
			return
		}
	}
	if Has("powerprofilesctl") {
		if out, err := Run("powerprofilesctl", "list"); err == nil {
			current, available = parsePowerProfilesCtl(out)
			sortProfiles(available)
			return
		}
	}
	if choices := ReadFile(platformProfile + "_choices"); choices != "" {
		available = strings.Fields(choices)
		sortProfiles(available)
		current = ReadFile(platformProfile)
	}
	return
}

// parsePowerProfilesCtl reads `powerprofilesctl list`. Profile headers look
// like "* performance:" or "  balanced:"; the indented detail lines
// underneath ("CpuDriver:\tintel_pstate") always carry a value after the
// colon.
func parsePowerProfilesCtl(out string) (current string, available []string) {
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
		available = append(available, name)
	}
	return
}

func SetPowerProfile(p string) error {
	if obj, iface, ok := ppObject(); ok {
		err := obj.SetProperty(iface+".ActiveProfile", dbus.MakeVariant(p))
		if err == nil {
			return nil
		}
		if !Has("powerprofilesctl") {
			return err
		}
	}
	if Has("powerprofilesctl") {
		_, err := Run("powerprofilesctl", "set", p)
		return err
	}
	if !validSysfsWord(p) {
		return errors.New("invalid profile")
	}
	_, err := RunRoot("echo " + p + " > " + platformProfile)
	return err
}

func validSysfsWord(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// CPU energy/performance preference (intel_pstate, amd-pstate-epp)
// ---------------------------------------------------------------------------

type EPP struct {
	Current   string
	Available []string
	// Managed means something else (a power-profiles daemon, the
	// performance governor or amd-pstate dynamic EPP) decides the value,
	// so it is shown read-only.
	Managed   bool
	ManagedBy string
}

const eppDir = "/sys/devices/system/cpu/cpu0/cpufreq/"

func ReadEPP() (EPP, bool) {
	e := EPP{Current: ReadFile(eppDir + "energy_performance_preference")}
	e.Available = strings.Fields(ReadFile(eppDir + "energy_performance_available_preferences"))
	if e.Current == "" || len(e.Available) == 0 {
		return e, false
	}
	switch {
	case PowerProfileDaemon():
		e.Managed, e.ManagedBy = true, "Power mode"
	case ReadFile(eppDir+"scaling_governor") == "performance":
		e.Managed, e.ManagedBy = true, "the performance CPU governor"
	case ReadFile("/sys/devices/system/cpu/amd_pstate/dynamic_epp") == "1":
		e.Managed, e.ManagedBy = true, "the AMD driver's automatic mode"
	}
	return e, true
}

func SetEPP(v string) error {
	if !validSysfsWord(v) {
		return errors.New("invalid preference")
	}
	if _, err := RunRoot(fmt.Sprintf("for f in /sys/devices/system/cpu/cpufreq/policy*/energy_performance_preference; do echo %s > \"$f\"; done", v)); err != nil {
		return err
	}
	return updateKeptCPU()
}

// ---------------------------------------------------------------------------
// Keyboard backlight (UPower, no root needed)
// ---------------------------------------------------------------------------

func kbdObject() (dbus.BusObject, bool) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return nil, false
	}
	return conn.Object("org.freedesktop.UPower", "/org/freedesktop/UPower/KbdBacklight"), true
}

// KbdBacklight returns the current and maximum level; max is 0 when the
// keyboard has no controllable backlight.
func KbdBacklight() (cur, max int) {
	obj, ok := kbdObject()
	if !ok {
		return 0, 0
	}
	var m, c int32
	if obj.Call("org.freedesktop.UPower.KbdBacklight.GetMaxBrightness", 0).Store(&m) != nil || m <= 0 {
		return 0, 0
	}
	obj.Call("org.freedesktop.UPower.KbdBacklight.GetBrightness", 0).Store(&c)
	return int(c), int(m)
}

func SetKbdBacklight(v int) error {
	obj, ok := kbdObject()
	if !ok {
		return errors.New("UPower isn't available")
	}
	return obj.Call("org.freedesktop.UPower.KbdBacklight.SetBrightness", 0, int32(v)).Err
}

// ---------------------------------------------------------------------------
// Lid switch and power button (systemd-logind)
// ---------------------------------------------------------------------------

type LidSettings struct {
	Lid, LidAC, LidDocked, PowerKey string
	// LidOwner / PowerKeyOwner name a program (usually the desktop) that
	// blocks logind from handling the event itself.
	LidOwner, PowerKeyOwner string
}

var LidActions = []string{"suspend", "hibernate", "lock", "poweroff", "ignore"}

const logindDropIn = "/etc/systemd/logind.conf.d/50-linux-centre.conf"

func ReadLidSettings() (LidSettings, bool) {
	var s LidSettings
	conn, err := dbus.SystemBus()
	if err != nil {
		return s, false
	}
	obj := conn.Object("org.freedesktop.login1", "/org/freedesktop/login1")
	get := func(p string) string {
		v, err := obj.GetProperty("org.freedesktop.login1.Manager." + p)
		if err != nil {
			return ""
		}
		str, _ := v.Value().(string)
		return str
	}
	s.Lid = get("HandleLidSwitch")
	if s.Lid == "" {
		return s, false
	}
	s.LidAC = get("HandleLidSwitchExternalPower")
	if s.LidAC == "" {
		s.LidAC = s.Lid // empty means "same as on battery"
	}
	s.LidDocked = get("HandleLidSwitchDocked")
	s.PowerKey = get("HandlePowerKey")

	var inh []struct {
		What, Who, Why, Mode string
		UID, PID             uint32
	}
	if obj.Call("org.freedesktop.login1.Manager.ListInhibitors", 0).Store(&inh) == nil {
		for _, i := range inh {
			if i.Mode != "block" {
				continue
			}
			if strings.Contains(i.What, "handle-lid-switch") {
				s.LidOwner = i.Who
			}
			if strings.Contains(i.What, "handle-power-key") {
				s.PowerKeyOwner = i.Who
			}
		}
	}
	return s, true
}

// SetLidSettings writes a logind drop-in and reloads logind. Running
// sessions aren't affected by the reload.
func SetLidSettings(s LidSettings) error {
	for _, v := range []string{s.Lid, s.LidAC, s.LidDocked, s.PowerKey} {
		ok := false
		for _, a := range LidActions {
			ok = ok || v == a
		}
		if !ok {
			return errors.New("invalid lid action")
		}
	}
	conf := fmt.Sprintf("# Written by Linux Centre\n[Login]\nHandleLidSwitch=%s\nHandleLidSwitchExternalPower=%s\nHandleLidSwitchDocked=%s\nHandlePowerKey=%s\n",
		s.Lid, s.LidAC, s.LidDocked, s.PowerKey)
	script := fmt.Sprintf("mkdir -p /etc/systemd/logind.conf.d && cat > %s <<'LCEOF'\n%sLCEOF\nsystemctl kill -s HUP systemd-logind", logindDropIn, conf)
	_, err := RunRoot(script)
	return err
}

func LidSettingsCustomised() bool {
	_, err := os.Stat(logindDropIn)
	return err == nil
}

// ---------------------------------------------------------------------------
// Keeping processor settings after a restart. The kernel forgets governor,
// energy preference and turbo on every boot, so a oneshot unit runs a
// small script that writes them back.
// ---------------------------------------------------------------------------

const (
	cpuUnit   = "/etc/systemd/system/linux-centre-cpu.service"
	cpuScript = "/etc/linux-centre/cpu.sh"
)

func CPUSettingsKept() bool { return fileExists(cpuUnit) }

// cpuRestoreScript builds the boot script from the current live values.
func cpuRestoreScript() string {
	var b strings.Builder
	b.WriteString("#!/bin/sh\n# Written by Linux Centre: restores processor settings at boot.\n")
	if g, _ := CPUGovernor(); validSysfsWord(g) {
		fmt.Fprintf(&b, "for f in /sys/devices/system/cpu/cpu[0-9]*/cpufreq/scaling_governor; do echo %s > \"$f\"; done\n", g)
	}
	if e, ok := ReadEPP(); ok && validSysfsWord(e.Current) && !e.Managed {
		fmt.Fprintf(&b, "for f in /sys/devices/system/cpu/cpufreq/policy*/energy_performance_preference; do echo %s > \"$f\" 2>/dev/null; done\n", e.Current)
	}
	if on, ok := Turbo(); ok {
		if _, intel := ReadInt("/sys/devices/system/cpu/intel_pstate/no_turbo"); intel {
			fmt.Fprintf(&b, "echo %d > /sys/devices/system/cpu/intel_pstate/no_turbo\n", map[bool]int{true: 0, false: 1}[on])
		} else {
			fmt.Fprintf(&b, "echo %d > /sys/devices/system/cpu/cpufreq/boost\n", map[bool]int{true: 1, false: 0}[on])
		}
	}
	b.WriteString("exit 0\n")
	return b.String()
}

// KeepCPUSettings saves the current processor settings for every boot, or
// stops doing so.
func KeepCPUSettings(on bool) error {
	if !on {
		_, err := RunRoot(fmt.Sprintf("systemctl disable linux-centre-cpu.service 2>/dev/null; rm -f %s %s; systemctl daemon-reload", cpuUnit, cpuScript))
		return err
	}
	unit := `[Unit]
Description=Processor settings (set by Linux Centre)
After=multi-user.target power-profiles-daemon.service tuned.service

[Service]
Type=oneshot
ExecStart=/bin/sh ` + cpuScript + `

[Install]
WantedBy=multi-user.target
`
	script := fmt.Sprintf("mkdir -p /etc/linux-centre && cat > %s <<'LCEOF'\n%sLCEOF\ncat > %s <<'LCEOF'\n%sLCEOF\nsystemctl daemon-reload && systemctl enable linux-centre-cpu.service",
		cpuScript, cpuRestoreScript(), cpuUnit, unit)
	_, err := RunRoot(script)
	return err
}

// updateKeptCPU refreshes the saved settings after a change, if the user
// asked for them to be kept.
func updateKeptCPU() error {
	if !CPUSettingsKept() {
		return nil
	}
	return KeepCPUSettings(true)
}
