package sys

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// ---------------------------------------------------------------------------
// Metered connections and Wake-on-LAN (NetworkManager; no root needed for
// connections the user may edit, otherwise NetworkManager asks polkit).
// ---------------------------------------------------------------------------

// Metered returns true when the connection profile is marked as metered
// (on purpose, or guessed from a phone hotspot).
func Metered(conn string) bool {
	out, err := Run("nmcli", "-g", "connection.metered", "connection", "show", "id", conn)
	if err != nil {
		return false
	}
	return out == "yes"
}

func SetMetered(conn string, on bool) error {
	v := "no"
	if on {
		v = "yes"
	}
	_, err := Run("nmcli", "connection", "modify", "id", conn, "connection.metered", v)
	return err
}

// WakeOnLANSupported checks whether the network card can wake the
// computer at all.
func WakeOnLANSupported(iface string) bool {
	return ReadFile(filepath.Join("/sys/class/net", iface, "device/power/wakeup")) != ""
}

func WakeOnLAN(conn string) bool {
	out, err := Run("nmcli", "-g", "802-3-ethernet.wake-on-lan", "connection", "show", "id", conn)
	return err == nil && strings.Contains(out, "magic")
}

func SetWakeOnLAN(conn string, on bool) error {
	v := "ignore"
	if on {
		v = "magic"
	}
	_, err := Run("nmcli", "connection", "modify", "id", conn, "802-3-ethernet.wake-on-lan", v)
	return err
}

// ---------------------------------------------------------------------------
// VPN
// ---------------------------------------------------------------------------

type VPN struct {
	Name   string
	Kind   string // "wireguard" or the VPN plugin, e.g. "openvpn"
	Active bool
}

func VPNs() []VPN {
	out, err := Run("nmcli", "-t", "-f", "NAME,TYPE,ACTIVE", "connection", "show")
	if err != nil {
		return nil
	}
	return parseVPNs(out)
}

func parseVPNs(out string) []VPN {
	var res []VPN
	for _, l := range strings.Split(out, "\n") {
		f := splitNM(l)
		if len(f) < 3 {
			continue
		}
		switch f[1] {
		case "wireguard":
			res = append(res, VPN{Name: f[0], Kind: "WireGuard", Active: f[2] == "yes"})
		case "vpn":
			res = append(res, VPN{Name: f[0], Kind: "VPN", Active: f[2] == "yes"})
		}
	}
	return res
}

func SetVPNActive(name string, on bool) error {
	action := "down"
	if on {
		action = "up"
	}
	_, err := RunTimeout(60*time.Second, "nmcli", "connection", action, "id", name)
	return err
}

func RemoveVPN(name string) error {
	_, err := Run("nmcli", "connection", "delete", "id", name)
	return err
}

// OpenVPNAvailable reports whether NetworkManager's OpenVPN plugin is
// installed (WireGuard support is built into NetworkManager).
func OpenVPNAvailable() bool {
	for _, p := range []string{"/usr/lib/NetworkManager/VPN", "/usr/lib64/NetworkManager/VPN", "/etc/NetworkManager/VPN"} {
		if fileExists(filepath.Join(p, "nm-openvpn-service.name")) {
			return true
		}
	}
	return false
}

// ImportVPN adds a WireGuard (.conf) or OpenVPN (.ovpn) file as a
// NetworkManager connection and returns its name.
func ImportVPN(path string) (string, error) {
	var kind string
	switch strings.ToLower(filepath.Ext(path)) {
	case ".conf":
		kind = "wireguard"
	case ".ovpn":
		if !OpenVPNAvailable() {
			return "", errors.New("OpenVPN support isn't installed. Install the NetworkManager OpenVPN plugin (network-manager-openvpn or NetworkManager-openvpn)")
		}
		kind = "openvpn"
	default:
		return "", errors.New("choose a WireGuard .conf or OpenVPN .ovpn file")
	}
	out, err := Run("nmcli", "connection", "import", "type", kind, "file", path)
	if err != nil {
		return "", err
	}
	// "Connection 'wg0' (uuid) successfully added."
	if i := strings.IndexByte(out, '\''); i >= 0 {
		if j := strings.IndexByte(out[i+1:], '\''); j >= 0 {
			return out[i+1 : i+1+j], nil
		}
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), nil
}

// ---------------------------------------------------------------------------
// File chooser: the desktop portal gives the user's normal file dialog on
// GNOME, KDE and most others; zenity and kdialog are fallbacks.
// ---------------------------------------------------------------------------

// ErrNoFileChosen is returned when the user closes the dialog.
var ErrNoFileChosen = errors.New("no file chosen")

// PickFile asks the user for a file. patterns are glob patterns such as
// "*.conf".
func PickFile(title, filterName string, patterns []string) (string, error) {
	path, err := portalPickFile(title, filterName, patterns)
	if err == nil || errors.Is(err, ErrNoFileChosen) {
		return path, err
	}
	switch {
	case Has("zenity"):
		out, err := RunTimeout(10*time.Minute, "zenity", "--file-selection", "--title="+title,
			"--file-filter="+filterName+" | "+strings.Join(patterns, " "))
		if err != nil || out == "" {
			return "", ErrNoFileChosen
		}
		return out, nil
	case Has("kdialog"):
		out, err := RunTimeout(10*time.Minute, "kdialog", "--title", title, "--getopenfilename", ".", strings.Join(patterns, " ")+"|"+filterName)
		if err != nil || out == "" {
			return "", ErrNoFileChosen
		}
		return out, nil
	}
	return "", errors.New("no file dialog is available on this desktop")
}

// CanPickFile reports whether PickFile has any way to show a dialog.
func CanPickFile() bool {
	if Has("zenity") || Has("kdialog") {
		return true
	}
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	var has bool
	return conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, "org.freedesktop.portal.Desktop").Store(&has) == nil && has
}

func portalPickFile(title, filterName string, patterns []string) (string, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return "", err
	}
	defer conn.Close()
	type filterRule struct {
		Kind    uint32
		Pattern string
	}
	type filter struct {
		Name  string
		Rules []filterRule
	}
	f := filter{Name: filterName}
	for _, p := range patterns {
		f.Rules = append(f.Rules, filterRule{0, p})
	}
	token := fmt.Sprintf("lc%d", time.Now().UnixNano())
	sender := strings.ReplaceAll(strings.TrimPrefix(conn.Names()[0], ":"), ".", "_")
	reqPath := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + sender + "/" + token)
	// Older portals don't honour handle_token, so listen to every Request
	// and pick ours by path once the call returns.
	if err := conn.AddMatchSignal(dbus.WithMatchInterface("org.freedesktop.portal.Request"), dbus.WithMatchMember("Response")); err != nil {
		return "", err
	}
	ch := make(chan *dbus.Signal, 4)
	conn.Signal(ch)
	opts := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(token),
		"filters":      dbus.MakeVariant([]filter{f}),
		"modal":        dbus.MakeVariant(true),
	}
	var handle dbus.ObjectPath
	err = conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop").
		Call("org.freedesktop.portal.FileChooser.OpenFile", 0, "", title, opts).Store(&handle)
	if err != nil {
		return "", err
	}
	timeout := time.After(10 * time.Minute)
	for {
		select {
		case sig := <-ch:
			if sig.Name != "org.freedesktop.portal.Request.Response" || len(sig.Body) < 2 || (sig.Path != handle && sig.Path != reqPath) {
				continue
			}
			code, _ := sig.Body[0].(uint32)
			if code != 0 {
				return "", ErrNoFileChosen
			}
			res, _ := sig.Body[1].(map[string]dbus.Variant)
			uris, _ := res["uris"].Value().([]string)
			if len(uris) == 0 {
				return "", ErrNoFileChosen
			}
			u, err := url.Parse(uris[0])
			if err != nil || u.Scheme != "file" {
				return "", errors.New("please choose a local file")
			}
			return u.Path, nil
		case <-timeout:
			return "", ErrNoFileChosen
		}
	}
}
