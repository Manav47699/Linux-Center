package sys

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

type Backlight struct {
	Device  string
	Current int
	Max     int
}

func (b Backlight) Fraction() float64 {
	if b.Max == 0 {
		return 0
	}
	return float64(b.Current) / float64(b.Max)
}

// ReadBacklight returns the preferred backlight device, if any. Firmware
// and vendor interfaces are only used when no raw GPU device exists.
func ReadBacklight() (Backlight, bool) {
	dirs, _ := filepath.Glob("/sys/class/backlight/*")
	if len(dirs) == 0 {
		return Backlight{}, false
	}
	rank := func(d string) int {
		switch ReadFile(filepath.Join(d, "type")) {
		case "raw":
			return 0
		case "platform":
			return 1
		}
		return 2
	}
	sort.SliceStable(dirs, func(i, j int) bool { return rank(dirs[i]) < rank(dirs[j]) })
	d := dirs[0]
	cur, _ := ReadInt(filepath.Join(d, "brightness"))
	max, _ := ReadInt(filepath.Join(d, "max_brightness"))
	if max <= 0 {
		return Backlight{}, false
	}
	return Backlight{Device: filepath.Base(d), Current: int(cur), Max: int(max)}, true
}

// SetBrightness uses systemd-logind, which lets the active session change
// the backlight without root.
func SetBrightness(b Backlight, fraction float64) error {
	if fraction < 0.01 {
		fraction = 0.01 // never black out the screen completely
	}
	if fraction > 1 {
		fraction = 1
	}
	val := uint32(fraction * float64(b.Max))
	conn, err := dbus.SystemBus()
	if err == nil {
		obj := conn.Object("org.freedesktop.login1", "/org/freedesktop/login1/session/auto")
		call := obj.Call("org.freedesktop.login1.Session.SetBrightness", 0, "backlight", b.Device, val)
		if call.Err == nil {
			return nil
		}
		err = call.Err
	}
	if Has("brightnessctl") {
		_, err = Run("brightnessctl", "-d", b.Device, "set", strconv.Itoa(int(val)))
	}
	return err
}

type Monitor struct {
	Connector  string
	Title      string
	Resolution string
	Builtin    bool
}

// Monitors lists connected outputs using DRM, which works on X11 and Wayland.
func Monitors() []Monitor {
	dirs, _ := filepath.Glob("/sys/class/drm/card*-*")
	var mons []Monitor
	for _, d := range dirs {
		if ReadFile(filepath.Join(d, "status")) != "connected" {
			continue
		}
		name := filepath.Base(d)
		if i := strings.Index(name, "-"); i > 0 {
			name = name[i+1:]
		}
		m := Monitor{Connector: name}
		modes := strings.Fields(ReadFile(filepath.Join(d, "modes")))
		if len(modes) > 0 {
			m.Resolution = strings.Replace(modes[0], "x", " × ", 1)
		}
		switch {
		case strings.HasPrefix(name, "eDP"), strings.HasPrefix(name, "LVDS"), strings.HasPrefix(name, "DSI"):
			m.Builtin = true
			m.Title = "Built-in display"
		case strings.HasPrefix(name, "HDMI"):
			m.Title = "HDMI display"
		case strings.HasPrefix(name, "DP"):
			m.Title = "DisplayPort display"
		case strings.HasPrefix(name, "DVI"):
			m.Title = "DVI display"
		case strings.HasPrefix(name, "VGA"):
			m.Title = "VGA display"
		default:
			m.Title = name
		}
		if model := edidName(filepath.Join(d, "edid")); model != "" && !m.Builtin {
			m.Title = model
		}
		mons = append(mons, m)
	}
	sort.SliceStable(mons, func(i, j int) bool { return mons[i].Builtin && !mons[j].Builtin })
	return mons
}

// edidName extracts the monitor name descriptor (tag 0xFC) from EDID.
func edidName(path string) string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) < 128 {
		return ""
	}
	for off := 54; off+18 <= 126; off += 18 {
		if b[off] == 0 && b[off+1] == 0 && b[off+3] == 0xFC {
			s := string(b[off+5 : off+18])
			if i := strings.IndexByte(s, '\n'); i >= 0 {
				s = s[:i]
			}
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// OpenDisplaySettings launches the desktop's own display panel for things
// that require compositor-specific protocols (resolution, arrangement).
func OpenDisplaySettings() error {
	switch {
	case Has("gnome-control-center"):
		return Start("gnome-control-center", "display")
	case Has("systemsettings"):
		return Start("systemsettings", "kcm_kscreen")
	case Has("cinnamon-settings"):
		return Start("cinnamon-settings", "display")
	case Has("xfce4-display-settings"):
		return Start("xfce4-display-settings")
	case Has("arandr"):
		return Start("arandr")
	}
	return errors.New("no display settings tool found")
}
