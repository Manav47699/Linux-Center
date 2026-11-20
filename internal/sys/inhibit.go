package sys

import (
	"errors"
	"os"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

// Keep awake ("caffeine").
//
// Two kinds of inhibitor are taken, because no single one is honoured by
// every desktop:
//
//   - logind's "sleep:idle" lock stops the system from suspending on its
//     own. It is a file descriptor; closing it (or the process exiting)
//     releases it.
//   - the desktop's own idle inhibitor stops the screen from blanking and
//     locking: org.gnome.SessionManager on GNOME and its relatives,
//     org.freedesktop.ScreenSaver everywhere else (KDE, Xfce, Cinnamon,
//     MATE, LXQt). Both are tied to our D-Bus connection, so they also end
//     when Linux Centre exits, even if it crashes.

var awake struct {
	mu      sync.Mutex
	on      bool
	fd      *os.File
	gnome   uint32
	fdo     uint32
	session *dbus.Conn
}

// KeepAwake reports whether the inhibitor is currently held.
func KeepAwake() bool {
	awake.mu.Lock()
	defer awake.mu.Unlock()
	return awake.on
}

// SetKeepAwake takes or releases the inhibitors.
func SetKeepAwake(on bool) error {
	awake.mu.Lock()
	defer awake.mu.Unlock()
	if on == awake.on {
		return nil
	}
	if !on {
		releaseAwake()
		return nil
	}
	const who, why = "Linux Centre", "Keep awake is switched on"
	got := false

	if sysBus, err := dbus.SystemBus(); err == nil {
		var fd dbus.UnixFD
		err := sysBus.Object("org.freedesktop.login1", "/org/freedesktop/login1").
			Call("org.freedesktop.login1.Manager.Inhibit", 0, "sleep:idle", who, why, "block").Store(&fd)
		if err == nil {
			awake.fd = os.NewFile(uintptr(fd), "inhibit")
			got = true
		}
	}

	// A private connection: closing it drops the desktop inhibitors even
	// if an Uninhibit call is missed.
	if conn, err := dbus.ConnectSessionBus(); err == nil {
		awake.session = conn
		de := strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP"))
		gnomeLike := strings.Contains(de, "GNOME") || strings.Contains(de, "UNITY") || strings.Contains(de, "BUDGIE") || strings.Contains(de, "PANTHEON")
		if gnomeLike {
			// Flags: 4 = suspend, 8 = idle (screen blank and lock).
			var cookie uint32
			if conn.Object("org.gnome.SessionManager", "/org/gnome/SessionManager").
				Call("org.gnome.SessionManager.Inhibit", 0, AppID, uint32(0), why, uint32(4|8)).Store(&cookie) == nil {
				awake.gnome = cookie
				got = true
			}
		}
		if awake.gnome == 0 {
			var cookie uint32
			if conn.Object("org.freedesktop.ScreenSaver", "/org/freedesktop/ScreenSaver").
				Call("org.freedesktop.ScreenSaver.Inhibit", 0, who, why).Store(&cookie) == nil {
				awake.fdo = cookie
				got = true
			}
		}
	}
	if !got {
		releaseAwake()
		return errors.New("this desktop doesn't let apps keep the screen on")
	}
	awake.on = true
	return nil
}

func releaseAwake() {
	if awake.fd != nil {
		awake.fd.Close()
		awake.fd = nil
	}
	if c := awake.session; c != nil {
		if awake.gnome != 0 {
			c.Object("org.gnome.SessionManager", "/org/gnome/SessionManager").
				Call("org.gnome.SessionManager.Uninhibit", 0, awake.gnome)
		}
		if awake.fdo != 0 {
			c.Object("org.freedesktop.ScreenSaver", "/org/freedesktop/ScreenSaver").
				Call("org.freedesktop.ScreenSaver.UnInhibit", 0, awake.fdo)
		}
		c.Close()
	}
	awake.session, awake.gnome, awake.fdo = nil, 0, 0
	awake.on = false
}
