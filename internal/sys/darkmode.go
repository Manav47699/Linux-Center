package sys

import (
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

// Dark style detection.
//
// The source of truth is the XDG desktop portal's "color-scheme" setting,
// which GNOME, KDE and most other desktops expose and which every modern
// toolkit follows. When the portal is unavailable we fall back to the GNOME
// color-scheme key. The legacy gtk-theme name ("Yaru-dark", "Adwaita-dark")
// is consulted only on desktops that have no color-scheme concept at all:
// on Ubuntu it is often left as "-dark" while the actual preference is
// light, which made the app turn dark at random.
//
// A failed read never flips the answer: the last known value is kept.

const (
	portalDest   = "org.freedesktop.portal.Desktop"
	portalPath   = "/org/freedesktop/portal/desktop"
	portalIface  = "org.freedesktop.portal.Settings"
	appearanceNS = "org.freedesktop.appearance"
)

var (
	darkMu   sync.Mutex
	darkLast bool
)

// DarkMode reports whether the desktop prefers a dark style.
func DarkMode() bool {
	dark, ok := readDarkMode()
	darkMu.Lock()
	defer darkMu.Unlock()
	if ok {
		darkLast = dark
	}
	return darkLast
}

func rememberDark(dark bool) {
	darkMu.Lock()
	darkLast = dark
	darkMu.Unlock()
}

func readDarkMode() (dark, ok bool) {
	if v, ok := portalColorScheme(); ok {
		return v == 1, true
	}
	if KeyExists(SchemaInterface, "color-scheme") {
		v := GGet(SchemaInterface, "color-scheme")
		if v == "" {
			return false, false
		}
		return v == "prefer-dark", true
	}
	if KeyExists(SchemaInterface, "gtk-theme") {
		v := GGet(SchemaInterface, "gtk-theme")
		if v == "" {
			return false, false
		}
		return strings.HasSuffix(strings.ToLower(v), "dark"), true
	}
	return false, true
}

// portalColorScheme returns 0 (no preference), 1 (dark) or 2 (light).
func portalColorScheme() (uint32, bool) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return 0, false
	}
	obj := conn.Object(portalDest, portalPath)
	var v dbus.Variant
	if err := obj.Call(portalIface+".ReadOne", 0, appearanceNS, "color-scheme").Store(&v); err != nil {
		// Older portals only have Read, which wraps the value twice.
		if err := obj.Call(portalIface+".Read", 0, appearanceNS, "color-scheme").Store(&v); err != nil {
			return 0, false
		}
	}
	return variantUint32(v)
}

func variantUint32(v dbus.Variant) (uint32, bool) {
	for i := 0; i < 3; i++ {
		switch x := v.Value().(type) {
		case uint32:
			return x, true
		case dbus.Variant:
			v = x
			continue
		}
		return 0, false
	}
	return 0, false
}

// WatchDarkMode calls fn (on its own goroutine) whenever the desktop's
// dark style preference changes. It returns false when change signals are
// not available, in which case the caller should poll DarkMode instead.
func WatchDarkMode(fn func(dark bool)) bool {
	if _, ok := portalColorScheme(); !ok {
		return false
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface(portalIface),
		dbus.WithMatchMember("SettingChanged"),
		dbus.WithMatchObjectPath(portalPath),
	); err != nil {
		conn.Close()
		return false
	}
	ch := make(chan *dbus.Signal, 8)
	conn.Signal(ch)
	go func() {
		for sig := range ch {
			if len(sig.Body) < 3 {
				continue
			}
			ns, _ := sig.Body[0].(string)
			key, _ := sig.Body[1].(string)
			if ns != appearanceNS || key != "color-scheme" {
				continue
			}
			val, _ := sig.Body[2].(dbus.Variant)
			if n, ok := variantUint32(val); ok {
				rememberDark(n == 1)
				fn(n == 1)
			}
		}
	}()
	return true
}
