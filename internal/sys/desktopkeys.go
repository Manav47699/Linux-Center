package sys

import (
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
)

// ---------------------------------------------------------------------------
// Settings on desktops other than GNOME.
//
// The UI is written against GNOME's gsettings keys. This layer translates
// them for the running desktop:
//   Cinnamon  the same key under org.cinnamon.* when it exists
//   KDE       a curated set of kwriteconfig entries
//   Xfce      a curated set of xfconf properties
// On KDE and Xfce any GNOME key without a translation reports "doesn't
// exist", so its control is hidden instead of doing nothing.
// ---------------------------------------------------------------------------

type desktopKind int

const (
	deskGNOME desktopKind = iota
	deskCinnamon
	deskKDE
	deskXfce
	deskOther
)

var (
	deskOnce sync.Once
	desk     desktopKind
)

func currentDesktop() desktopKind {
	deskOnce.Do(func() {
		de := strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP"))
		switch {
		case strings.Contains(de, "CINNAMON"):
			desk = deskCinnamon
		case strings.Contains(de, "KDE"):
			desk = deskKDE
		case strings.Contains(de, "XFCE"):
			desk = deskXfce
		case strings.Contains(de, "GNOME"), strings.Contains(de, "UNITY"), strings.Contains(de, "BUDGIE"), strings.Contains(de, "PANTHEON"), de == "":
			desk = deskGNOME
		default:
			desk = deskOther
		}
	})
	return desk
}

// altKey is a translated setting. Values use gsettings' text form
// ("true", "300", "1.25").
type altKey struct {
	get func() (string, bool)
	set func(v string) error
}

// translate returns the replacement for a GNOME key, whether one applies at
// all, and the Cinnamon schema to use instead (if any).
func translate(schema, key string) (k *altKey, handled bool, cinnamonSchema string) {
	switch currentDesktop() {
	case deskCinnamon:
		if strings.HasPrefix(schema, "org.gnome.") {
			alt := "org.cinnamon." + strings.TrimPrefix(schema, "org.gnome.")
			if SchemaExists(alt) {
				return nil, false, alt
			}
		}
	case deskKDE:
		if strings.HasPrefix(schema, "org.gnome.") {
			if a, ok := kdeKeys[schema+" "+key]; ok {
				return &a, true, ""
			}
			return nil, true, "" // hide
		}
	case deskXfce:
		if strings.HasPrefix(schema, "org.gnome.") {
			if a, ok := xfceKeys[schema+" "+key]; ok {
				return &a, true, ""
			}
			return nil, true, ""
		}
	}
	return nil, false, ""
}

func stripGVariant(v string) string {
	v = strings.TrimPrefix(v, "uint32 ")
	v = strings.TrimPrefix(v, "int32 ")
	return strings.Trim(v, "'")
}

// ---------------------------------------------------------------------------
// KDE Plasma
// ---------------------------------------------------------------------------

func kdeRead(file, group, key string) (string, bool) {
	r, _ := kdeConfigTools()
	if !Has(r) {
		return "", false
	}
	out, err := Run(r, "--file", file, "--group", group, "--key", key)
	return out, err == nil
}

func kdeWrite(file, group, key, value, typ string) error {
	_, w := kdeConfigTools()
	args := []string{"--file", file, "--group", group, "--key", key}
	if typ != "" {
		args = append(args, "--type", typ)
	}
	_, err := Run(w, append(args, value)...)
	return err
}

func kwinReconfigure() {
	if Has("dbus-send") {
		Run("dbus-send", "--session", "--type=method_call", "--dest=org.kde.KWin", "/KWin", "org.kde.KWin.reconfigure")
	}
}

func kdeBool(file, group, key string, def bool, after func()) altKey {
	return altKey{
		get: func() (string, bool) {
			v, ok := kdeRead(file, group, key)
			if !ok {
				return "", false
			}
			if v == "" {
				return strconv.FormatBool(def), true
			}
			return strconv.FormatBool(v == "true"), true
		},
		set: func(v string) error {
			err := kdeWrite(file, group, key, stripGVariant(v), "bool")
			if after != nil {
				after()
			}
			return err
		},
	}
}

func kdeInt(file, group, key string, def int, after func()) altKey {
	return altKey{
		get: func() (string, bool) {
			v, ok := kdeRead(file, group, key)
			if !ok {
				return "", false
			}
			if v == "" {
				return strconv.Itoa(def), true
			}
			return v, true
		},
		set: func(v string) error {
			err := kdeWrite(file, group, key, stripGVariant(v), "")
			if after != nil {
				after()
			}
			return err
		},
	}
}

var kdeKeys = map[string]altKey{
	SchemaInterface + " enable-animations": {
		get: func() (string, bool) {
			v, ok := kdeRead("kdeglobals", "KDE", "AnimationDurationFactor")
			if !ok {
				return "", false
			}
			return strconv.FormatBool(v != "0"), true
		},
		set: func(v string) error {
			f := "1"
			if v == "false" {
				f = "0"
			}
			err := kdeWrite("kdeglobals", "KDE", "AnimationDurationFactor", f, "")
			kwinReconfigure()
			return err
		},
	},
	SchemaInterface + " cursor-size":              kdeInt("kcminputrc", "Mouse", "cursorSize", 24, nil),
	SchemaNightLight + " night-light-enabled":     kdeBool("kwinrc", "NightColor", "Active", false, kwinReconfigure),
	SchemaNightLight + " night-light-temperature": kdeInt("kwinrc", "NightColor", "NightTemperature", 4500, kwinReconfigure),
	SchemaNightLight + " night-light-schedule-automatic": {
		get: func() (string, bool) {
			v, ok := kdeRead("kwinrc", "NightColor", "Mode")
			if !ok {
				return "", false
			}
			return strconv.FormatBool(v == "" || v == "Automatic" || v == "Location"), true
		},
		set: func(v string) error {
			mode := "Constant"
			if v == "true" {
				mode = "Automatic"
			}
			err := kdeWrite("kwinrc", "NightColor", "Mode", mode, "")
			kwinReconfigure()
			return err
		},
	},
	SchemaKeyboard + " repeat": {
		get: func() (string, bool) {
			v, ok := kdeRead("kcminputrc", "Keyboard", "KeyRepeat")
			if !ok {
				return "", false
			}
			return strconv.FormatBool(v != "nothing" && v != "false"), true
		},
		set: func(v string) error {
			r := "repeat"
			if v == "false" {
				r = "nothing"
			}
			return kdeWrite("kcminputrc", "Keyboard", "KeyRepeat", r, "")
		},
	},
	SchemaKeyboard + " delay": kdeInt("kcminputrc", "Keyboard", "RepeatDelay", 600, nil),
	// GNOME stores milliseconds between repeats; KDE stores repeats per second.
	SchemaKeyboard + " repeat-interval": {
		get: func() (string, bool) {
			v, ok := kdeRead("kcminputrc", "Keyboard", "RepeatRate")
			if !ok {
				return "", false
			}
			rate, err := strconv.ParseFloat(v, 64)
			if err != nil || rate <= 0 {
				rate = 25
			}
			return strconv.Itoa(int(math.Round(1000 / rate))), true
		},
		set: func(v string) error {
			ms, err := strconv.ParseFloat(stripGVariant(v), 64)
			if err != nil || ms <= 0 {
				return err
			}
			return kdeWrite("kcminputrc", "Keyboard", "RepeatRate", strconv.FormatFloat(1000/ms, 'f', 1, 64), "")
		},
	},
	SchemaScreensaver + " lock-enabled": kdeBool("kscreenlockerrc", "Daemon", "Autolock", true, nil),
	SchemaScreensaver + " lock-delay":   kdeInt("kscreenlockerrc", "Daemon", "LockGrace", 5, nil),
}

// ---------------------------------------------------------------------------
// Xfce
// ---------------------------------------------------------------------------

func xfRead(channel, prop string) (string, bool) {
	if !Has("xfconf-query") {
		return "", false
	}
	out, err := Run("xfconf-query", "-c", channel, "-p", prop)
	return out, err == nil
}

func xfWrite(channel, prop, typ, value string) error {
	_, err := Run("xfconf-query", "-c", channel, "-p", prop, "-n", "-t", typ, "-s", value)
	return err
}

func xfKey(channel, prop, typ, def string) altKey {
	return altKey{
		get: func() (string, bool) {
			if !Has("xfconf-query") {
				return "", false
			}
			v, ok := xfRead(channel, prop)
			if !ok || v == "" {
				return def, true
			}
			return v, true
		},
		set: func(v string) error { return xfWrite(channel, prop, typ, stripGVariant(v)) },
	}
}

var xfceKeys = map[string]altKey{
	SchemaKeyboard + " repeat": xfKey("keyboards", "/Default/KeyRepeat", "bool", "true"),
	SchemaKeyboard + " delay":  xfKey("keyboards", "/Default/KeyRepeat/Delay", "int", "500"),
	SchemaKeyboard + " repeat-interval": {
		get: func() (string, bool) {
			if !Has("xfconf-query") {
				return "", false
			}
			v, _ := xfRead("keyboards", "/Default/KeyRepeat/Rate")
			rate, err := strconv.ParseFloat(v, 64)
			if err != nil || rate <= 0 {
				rate = 20
			}
			return strconv.Itoa(int(math.Round(1000 / rate))), true
		},
		set: func(v string) error {
			ms, err := strconv.ParseFloat(stripGVariant(v), 64)
			if err != nil || ms <= 0 {
				return err
			}
			return xfWrite("keyboards", "/Default/KeyRepeat/Rate", "int", strconv.Itoa(int(math.Round(1000/ms))))
		},
	},
	SchemaInterface + " cursor-size": xfKey("xsettings", "/Gtk/CursorThemeSize", "int", "24"),
	// GNOME's text scale is a factor; Xfce stores font DPI (96 = 100%).
	SchemaInterface + " text-scaling-factor": {
		get: func() (string, bool) {
			if !Has("xfconf-query") {
				return "", false
			}
			v, _ := xfRead("xsettings", "/Xft/DPI")
			dpi, err := strconv.ParseFloat(v, 64)
			if err != nil || dpi <= 0 {
				dpi = 96
			}
			return strconv.FormatFloat(dpi/96, 'f', 2, 64), true
		},
		set: func(v string) error {
			f, err := strconv.ParseFloat(stripGVariant(v), 64)
			if err != nil || f <= 0 {
				return err
			}
			return xfWrite("xsettings", "/Xft/DPI", "int", strconv.Itoa(int(math.Round(96*f))))
		},
	},
	SchemaScreensaver + " lock-enabled": xfKey("xfce4-screensaver", "/lock/enabled", "bool", "true"),
}
