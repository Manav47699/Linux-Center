package sys

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// Vendor laptop features. Everything comes from mainline kernel drivers;
// nothing pokes the embedded controller directly. Each setting is only
// shown when its file exists.
// ---------------------------------------------------------------------------

type LaptopSettingKind int

const (
	LaptopToggle LaptopSettingKind = iota
	LaptopChoice
	LaptopNumber
)

type LaptopSetting struct {
	Group    string // vendor or driver, for headings
	Title    string
	Subtitle string
	Kind     LaptopSettingKind
	Path     string

	Value    string
	Choices  []string // LaptopChoice: raw values
	Labels   []string // LaptopChoice: display names
	Min, Max int      // LaptopNumber
	Step     int
	Default  string
	Unit     string
	Reboot   bool // takes effect after a restart
	Invert   bool // toggle is "on" when the file says 0
	ReadOnly bool
}

func (s LaptopSetting) On() bool { return (s.Value == "1") != s.Invert }

type toggleSpec struct {
	file, title, sub string
	invert, reboot   bool
}

func addToggles(out []LaptopSetting, group, dir string, specs []toggleSpec) []LaptopSetting {
	for _, t := range specs {
		p := filepath.Join(dir, t.file)
		v := ReadFile(p)
		if v != "0" && v != "1" {
			continue
		}
		out = append(out, LaptopSetting{Group: group, Title: t.title, Subtitle: t.sub, Kind: LaptopToggle, Path: p, Value: v, Invert: t.invert, Reboot: t.reboot})
	}
	return out
}

// LaptopSettings lists every vendor setting this machine exposes.
func LaptopSettings() []LaptopSetting {
	return laptopSettings("/sys")
}

func laptopSettings(root string) []LaptopSetting {
	var out []LaptopSetting
	j := func(p string) string { return filepath.Join(root, p) }

	// LG Gram (lg-laptop).
	out = addToggles(out, "LG", j("devices/platform/lg-laptop"), []toggleSpec{
		{"fn_lock", "Fn lock", "Use F1–F12 as function keys without holding Fn", false, false},
		{"usb_charge", "Charge USB devices while off", "Keep USB ports powered when the laptop is off or asleep", false, false},
		{"reader_mode", "Reader mode", "Reduces blue light on the built-in screen", false, false},
		{"fan_mode", "Silent fan mode", "Keeps the fan quieter at the cost of some speed", false, false},
	})

	// Lenovo IdeaPad / Legion / Yoga (ideapad_laptop).
	if d := firstGlob(j("bus/platform/drivers/ideapad_acpi/VPC2004:*")); d != "" {
		out = addToggles(out, "Lenovo", d, []toggleSpec{
			{"fn_lock", "Fn lock", "Use F1–F12 as function keys without holding Fn", false, false},
			{"camera_power", "Camera", "Turn the built-in camera on or off", false, false},
			{"usb_charging", "Always-on USB", "Keep a USB port powered while the laptop is off", false, false},
		})
	}

	// Huawei MateBook.
	out = addToggles(out, "Huawei", j("devices/platform/huawei-wmi"), []toggleSpec{
		{"fn_lock_state", "Fn lock", "Use F1–F12 as function keys without holding Fn", false, false},
	})

	// ASUS (asus-wmi, older kernels or models without asus-armoury).
	asus := j("devices/platform/asus-nb-wmi")
	out = addToggles(out, "ASUS", asus, []toggleSpec{
		{"panel_od", "Panel overdrive", "Faster pixel response on the built-in screen", false, false},
		{"mini_led_mode", "Mini-LED backlight", "Brighter, more contrasty backlight. Uses more power", false, false},
		{"dgpu_disable", "Dedicated GPU", "Turn the graphics card off completely to save battery", true, true},
		{"egpu_enable", "XG Mobile external GPU", "", false, true},
	})
	if v := ReadFile(filepath.Join(asus, "gpu_mux_mode")); v == "0" || v == "1" {
		out = append(out, LaptopSetting{Group: "ASUS", Title: "GPU mode", Kind: LaptopChoice, Path: filepath.Join(asus, "gpu_mux_mode"), Value: v,
			Choices: []string{"1", "0"}, Labels: []string{"Hybrid", "Dedicated only"}, Reboot: true,
			Subtitle: "Dedicated only connects the screen straight to the graphics card: faster games, much shorter battery life"})
	}

	// MSI (msi-ec, out of tree for most features).
	msi := j("devices/platform/msi-ec")
	out = addToggles(out, "MSI", msi, []toggleSpec{
		{"cooler_boost", "Cooler Boost", "Run the fans at full speed", false, false},
		{"webcam", "Camera", "Turn the built-in camera on or off", false, false},
	})
	for _, c := range []struct{ file, avail, title string }{
		{"shift_mode", "available_shift_modes", "Performance mode"},
		{"fan_mode", "available_fan_modes", "Fan mode"},
	} {
		v, avail := ReadFile(filepath.Join(msi, c.file)), strings.Fields(ReadFile(filepath.Join(msi, c.avail)))
		if v != "" && len(avail) > 1 {
			out = append(out, LaptopSetting{Group: "MSI", Title: c.title, Kind: LaptopChoice, Path: filepath.Join(msi, c.file), Value: v,
				Choices: avail, Labels: titleCase(avail)})
		}
	}

	// Firmware attributes from asus-armoury and lenovo-wmi-other. Other
	// firmware-attributes drivers (Dell, HP, ThinkPad) expose the whole BIOS
	// setup, which is left to the BIOS itself.
	for _, dev := range globAll(j("class/firmware-attributes/*")) {
		name := filepath.Base(dev)
		group := ""
		switch {
		case strings.Contains(name, "asus-armoury"):
			group = "ASUS"
		case strings.Contains(name, "lenovo-wmi-other"):
			group = "Lenovo"
		default:
			continue
		}
		for _, a := range globAll(filepath.Join(dev, "attributes/*")) {
			if s, ok := readFirmwareAttribute(group, a); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

var fwAttrTitles = map[string][2]string{
	"ppt_pl1_spl":       {"Sustained power limit", "Power the processor may use for long stretches"},
	"ppt_pl2_sppt":      {"Short boost power limit", "Power allowed for bursts of a few seconds"},
	"ppt_pl3_fppt":      {"Peak power limit", "Power allowed for very short spikes"},
	"ppt_apu_sppt":      {"APU boost power limit", ""},
	"ppt_platform_sppt": {"Platform boost power limit", ""},
	"nv_dynamic_boost":  {"GPU dynamic boost", "Extra power the NVIDIA GPU may borrow from the processor"},
	"nv_temp_target":    {"GPU temperature target", ""},
	"cpu_temp":          {"Processor temperature limit", ""},
	"gpu_mux_mode":      {"GPU mode", "Dedicated only connects the screen straight to the graphics card"},
	"dgpu_disable":      {"Turn off the dedicated GPU", "Saves battery; needs a restart"},
	"panel_overdrive":   {"Panel overdrive", "Faster pixel response on the built-in screen"},
	"mini_led_mode":     {"Mini-LED backlight mode", ""},
	"charge_mode":       {"Charging mode", ""},
	"boot_sound":        {"Boot sound", ""},
	"mcu_powersave":     {"Low-power standby", "Uses less power while off or asleep"},
}

func readFirmwareAttribute(group, dir string) (LaptopSetting, bool) {
	r := func(f string) string { return ReadFile(filepath.Join(dir, f)) }
	cur := r("current_value")
	if cur == "" {
		return LaptopSetting{}, false
	}
	name := filepath.Base(dir)
	s := LaptopSetting{Group: group, Path: filepath.Join(dir, "current_value"), Value: cur, Default: r("default_value")}
	s.Title = r("display_name")
	if t, ok := fwAttrTitles[name]; ok {
		s.Title, s.Subtitle = t[0], t[1]
	}
	if s.Title == "" {
		s.Title = strings.ReplaceAll(name, "_", " ")
	}
	if strings.HasPrefix(name, "ppt_") || strings.HasPrefix(name, "nv_dynamic") {
		s.Unit = "W"
	}
	if strings.Contains(name, "temp") {
		s.Unit = "°C"
	}
	if name == "gpu_mux_mode" || name == "dgpu_disable" {
		s.Reboot = true
	}
	switch r("type") {
	case "integer":
		mn, e1 := strconv.Atoi(r("min_value"))
		mx, e2 := strconv.Atoi(r("max_value"))
		if e1 != nil || e2 != nil || mx <= mn {
			return s, false
		}
		s.Kind, s.Min, s.Max = LaptopNumber, mn, mx
		s.Step, _ = strconv.Atoi(r("scalar_increment"))
		if s.Step <= 0 {
			s.Step = 1
		}
		if (mn == 0 && mx == 1) && s.Unit == "" {
			s.Kind = LaptopToggle
		}
	case "enumeration":
		vals := strings.Split(r("possible_values"), ";")
		if len(vals) < 2 {
			return s, false
		}
		if len(vals) == 2 && (vals[0] == "0" && vals[1] == "1" || vals[0] == "1" && vals[1] == "0") {
			s.Kind = LaptopToggle
		} else {
			s.Kind, s.Choices, s.Labels = LaptopChoice, vals, titleCase(vals)
		}
	default:
		return s, false
	}
	if name == "gpu_mux_mode" && s.Kind == LaptopToggle {
		s.Kind, s.Choices, s.Labels = LaptopChoice, []string{"1", "0"}, []string{"Hybrid", "Dedicated only"}
	}
	return s, true
}

func globAll(p string) []string {
	m, _ := filepath.Glob(p)
	return m
}

func titleCase(vals []string) []string {
	out := make([]string, len(vals))
	for i, v := range vals {
		v = strings.ReplaceAll(strings.ReplaceAll(v, "_", " "), "-", " ")
		if v != "" {
			v = strings.ToUpper(v[:1]) + v[1:]
		}
		out[i] = v
	}
	return out
}

// SetLaptopSetting writes a value after checking it against what the
// driver allows, then reads it back.
func SetLaptopSetting(s LaptopSetting, value string) error {
	switch s.Kind {
	case LaptopToggle:
		if value != "0" && value != "1" {
			return errors.New("invalid value")
		}
	case LaptopChoice:
		ok := false
		for _, c := range s.Choices {
			ok = ok || c == value
		}
		if !ok {
			return errors.New("invalid value")
		}
	case LaptopNumber:
		n, err := strconv.Atoi(value)
		if err != nil || n < s.Min || n > s.Max {
			return fmt.Errorf("value must be between %d and %d", s.Min, s.Max)
		}
	}
	if !strings.HasPrefix(s.Path, "/sys/") || strings.ContainsAny(value, " ;'\"$`\\\n") {
		return errors.New("invalid setting")
	}
	if _, err := os.Stat(s.Path); err != nil {
		return err
	}
	if _, err := RunRoot("echo " + value + " > " + Quote(s.Path)); err != nil {
		return err
	}
	if got := ReadFile(s.Path); got != "" && got != value && s.Kind != LaptopChoice {
		return fmt.Errorf("the laptop kept %s instead", got)
	}
	return nil
}

// LaptopDaemon names a vendor daemon that manages these settings itself
// (asusd, system76-power, tuxedo), if one is running.
func LaptopDaemon() string {
	for _, d := range []struct{ unit, name string }{
		{"asusd", "asusctl (ROG Control Center)"},
		{"system76-power", "System76 Power"},
		{"tccd", "Tuxedo Control Center"},
	} {
		if out, _ := Run("systemctl", "is-active", d.unit); strings.TrimSpace(out) == "active" {
			return d.name
		}
	}
	return ""
}
