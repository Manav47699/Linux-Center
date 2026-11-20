package sys

import (
	"errors"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
)

// splitNM splits a terse nmcli line, honouring backslash escapes.
func splitNM(line string) []string {
	var out []string
	var cur strings.Builder
	esc := false
	for _, r := range line {
		switch {
		case esc:
			cur.WriteRune(r)
			esc = false
		case r == '\\':
			esc = true
		case r == ':':
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	return append(out, cur.String())
}

func HasNetworkManager() bool { return Has("nmcli") }

type NetDevice struct {
	Name       string
	Type       string // wifi, ethernet, ...
	State      string
	Connection string
	IPv4       string
	Gateway    string
	DNS        string
	MAC        string
}

func (d NetDevice) Connected() bool { return d.State == "connected" }

// NetDevices returns physical network devices (bridges and virtual
// interfaces are left out because they only confuse regular users).
func NetDevices() []NetDevice {
	out, err := Run("nmcli", "-t", "-f", "DEVICE,TYPE,STATE,CONNECTION", "dev")
	if err != nil {
		return nil
	}
	var devs []NetDevice
	for _, l := range strings.Split(out, "\n") {
		f := splitNM(l)
		if len(f) < 4 {
			continue
		}
		switch f[1] {
		case "wifi", "ethernet", "gsm", "modem":
		default:
			continue
		}
		state := f[2]
		if i := strings.Index(state, " ("); i > 0 {
			state = state[:i]
		}
		d := NetDevice{Name: f[0], Type: f[1], State: state, Connection: f[3]}
		if d.Connected() {
			if info, err := Run("nmcli", "-t", "-f", "IP4.ADDRESS,IP4.GATEWAY,IP4.DNS,GENERAL.HWADDR", "dev", "show", d.Name); err == nil {
				for _, il := range strings.Split(info, "\n") {
					k, v, _ := strings.Cut(il, ":")
					v = strings.ReplaceAll(v, `\:`, ":")
					switch {
					case strings.HasPrefix(k, "IP4.ADDRESS") && d.IPv4 == "":
						d.IPv4 = strings.Split(v, "/")[0]
					case k == "IP4.GATEWAY":
						d.Gateway = v
					case strings.HasPrefix(k, "IP4.DNS") && d.DNS == "":
						d.DNS = v
					case k == "GENERAL.HWADDR":
						d.MAC = v
					}
				}
			}
		} else if iface, err := net.InterfaceByName(d.Name); err == nil {
			d.MAC = iface.HardwareAddr.String()
		}
		devs = append(devs, d)
	}
	return devs
}

func WifiEnabled() bool {
	out, _ := Run("nmcli", "radio", "wifi")
	return strings.TrimSpace(out) == "enabled"
}

func SetWifiEnabled(on bool) error {
	_, err := Run("nmcli", "radio", "wifi", onOff(on))
	return err
}

func AirplaneMode() bool {
	out, err := Run("nmcli", "-t", "radio", "all")
	if err != nil {
		return false
	}
	return !strings.Contains(out, "enabled")
}

func SetAirplaneMode(on bool) error {
	_, err := Run("nmcli", "radio", "all", onOff(!on))
	if Has("rfkill") {
		if on {
			Run("rfkill", "block", "bluetooth")
		} else {
			Run("rfkill", "unblock", "bluetooth")
		}
	}
	return err
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

type WifiNetwork struct {
	SSID     string
	Signal   int
	Security string
	InUse    bool
	Saved    bool
}

func (w WifiNetwork) Secured() bool { return w.Security != "" && w.Security != "--" }

// WifiNetworks lists visible networks, strongest first, one entry per SSID.
func WifiNetworks(rescan bool) ([]WifiNetwork, error) {
	re := "auto"
	if rescan {
		re = "yes"
	}
	out, err := RunTimeout(25*time.Second, "nmcli", "-t", "-f", "IN-USE,SSID,SIGNAL,SECURITY", "dev", "wifi", "list", "--rescan", re)
	if err != nil {
		return nil, err
	}
	saved := map[string]bool{}
	for _, c := range SavedWifi() {
		saved[c] = true
	}
	best := map[string]WifiNetwork{}
	for _, l := range strings.Split(out, "\n") {
		f := splitNM(l)
		if len(f) < 4 || f[1] == "" {
			continue
		}
		sig, _ := strconv.Atoi(f[2])
		n := WifiNetwork{SSID: f[1], Signal: sig, Security: f[3], InUse: f[0] == "*", Saved: saved[f[1]]}
		if cur, ok := best[n.SSID]; !ok || n.InUse || (!cur.InUse && n.Signal > cur.Signal) {
			best[n.SSID] = n
		}
	}
	var list []WifiNetwork
	for _, n := range best {
		list = append(list, n)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].InUse != list[j].InUse {
			return list[i].InUse
		}
		if list[i].Saved != list[j].Saved {
			return list[i].Saved
		}
		return list[i].Signal > list[j].Signal
	})
	return list, nil
}

// SavedWifi returns connection profile names for Wi-Fi networks.
func SavedWifi() []string {
	out, err := Run("nmcli", "-t", "-f", "NAME,TYPE", "con", "show")
	if err != nil {
		return nil
	}
	var names []string
	for _, l := range strings.Split(out, "\n") {
		f := splitNM(l)
		if len(f) >= 2 && f[1] == "802-11-wireless" {
			names = append(names, f[0])
		}
	}
	return names
}

// ConnectWifi joins a network. security is the SECURITY column from the
// scan ("WPA2", "WPA1 WPA2", "WPA3", "WEP", ...) and decides how the
// profile is set up when a password is given.
//
// The password is never put on nmcli's command line: arguments are visible
// to every user on the machine through /proc. Instead the profile is
// created without it and the secret is written to `nmcli connection edit`
// on standard input.
func ConnectWifi(ssid, security, password string) error {
	if password == "" {
		// Known network or open network.
		if profileExists(ssid) {
			_, err := RunTimeout(45*time.Second, "nmcli", "con", "up", "id", ssid)
			return wifiError(err)
		}
		_, err := RunTimeout(45*time.Second, "nmcli", "dev", "wifi", "connect", ssid)
		return wifiError(err)
	}
	if strings.ContainsAny(password, "\n\r") {
		return errors.New("The password can't contain line breaks")
	}
	sec := strings.ToUpper(security)
	var keyMgmt, secretKey string
	var extra []string
	switch {
	case strings.Contains(sec, "802.1X"):
		return errors.New("Enterprise (802.1X) networks need extra details; set this one up in your desktop's network settings")
	case strings.Contains(sec, "WEP"):
		keyMgmt, secretKey = "none", "802-11-wireless-security.wep-key0"
		// 5/13 characters or 10/26 hex digits are raw keys; anything else
		// is a passphrase.
		kt := "2"
		switch len(password) {
		case 5, 10, 13, 26:
			kt = "1"
		}
		extra = []string{"wifi-sec.wep-key-type", kt}
	case strings.Contains(sec, "WPA3") && !strings.Contains(sec, "WPA2") && !strings.Contains(sec, "WPA1"):
		keyMgmt, secretKey = "sae", "802-11-wireless-security.psk"
	default:
		keyMgmt, secretKey = "wpa-psk", "802-11-wireless-security.psk"
	}

	existed := profileExists(ssid)
	if existed {
		args := append([]string{"con", "modify", "id", ssid, "wifi-sec.key-mgmt", keyMgmt}, extra...)
		if _, err := Run("nmcli", args...); err != nil {
			return err
		}
	} else {
		// autoconnect stays off until the secret is stored, so
		// NetworkManager can't race us with a password-less attempt.
		args := append([]string{"con", "add", "type", "wifi", "ifname", "*", "con-name", ssid,
			"ssid", ssid, "connection.autoconnect", "no", "wifi-sec.key-mgmt", keyMgmt}, extra...)
		if _, err := Run("nmcli", args...); err != nil {
			return err
		}
	}
	cleanup := func() {
		if !existed {
			Run("nmcli", "con", "delete", "id", ssid)
		}
	}
	if err := setSecret(ssid, secretKey, password); err != nil {
		cleanup()
		return err
	}
	if !existed {
		// Done separately: switching autoconnect on inside the editor
		// makes it stop and ask for confirmation.
		Run("nmcli", "con", "modify", "id", ssid, "connection.autoconnect", "yes")
	}
	_, err := RunTimeout(45*time.Second, "nmcli", "con", "up", "id", ssid)
	if err != nil {
		cleanup()
	}
	return wifiError(err)
}

// setSecret stores a secret in a connection profile through nmcli's
// interactive editor, fed on stdin.
func setSecret(profile, key, secret string) error {
	script := "set " + key + " " + secret + "\nsave\nquit\n"
	out, err := RunInput(20*time.Second, script, "nmcli", "con", "edit", "id", profile)
	if err != nil {
		return err
	}
	if strings.Contains(strings.ToLower(out), "error:") {
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(strings.ToLower(l), "error:") {
				// Never echo the line back if it might contain the secret.
				if strings.Contains(l, secret) {
					break
				}
				return errors.New(strings.TrimSpace(l))
			}
		}
		return errors.New("NetworkManager did not accept the password")
	}
	if !strings.Contains(out, "successfully updated") {
		return errors.New("NetworkManager did not save the password")
	}
	return nil
}

func profileExists(name string) bool {
	_, err := Run("nmcli", "-t", "-f", "NAME", "con", "show", "id", name)
	return err == nil
}

func wifiError(err error) error {
	if err == nil {
		return nil
	}
	low := strings.ToLower(err.Error())
	if strings.Contains(low, "secrets were required") || strings.Contains(low, "no secrets") {
		return errors.New("Wrong password")
	}
	return err
}

func DisconnectDevice(dev string) error {
	_, err := Run("nmcli", "dev", "disconnect", dev)
	return err
}

func ForgetWifi(ssid string) error {
	_, err := Run("nmcli", "con", "delete", "id", ssid)
	return err
}

// hotspotProfile is the name `nmcli device wifi hotspot` uses too, so a
// hotspot made by either tool is recognised by the other.
const hotspotProfile = "Hotspot"

func StartHotspot(ssid, password string) error {
	ssid = strings.TrimSpace(ssid)
	if ssid == "" {
		return errors.New("The hotspot needs a name")
	}
	if len(ssid) > 32 {
		return errors.New("The name can be at most 32 bytes long")
	}
	if len(password) < 8 || len(password) > 63 {
		return errors.New("The password needs 8 to 63 characters")
	}
	if strings.ContainsAny(password, "\n\r") {
		return errors.New("The password can't contain line breaks")
	}
	dev := ""
	for _, d := range NetDevices() {
		if d.Type == "wifi" {
			dev = d.Name
			break
		}
	}
	if dev == "" {
		return errors.New("No Wi-Fi adapter found")
	}
	settings := []string{"ifname", dev, "ssid", ssid, "connection.autoconnect", "no",
		"802-11-wireless.mode", "ap", "ipv4.method", "shared", "ipv6.method", "ignore",
		"wifi-sec.key-mgmt", "wpa-psk", "wifi-sec.proto", "rsn",
		"wifi-sec.pairwise", "ccmp", "wifi-sec.group", "ccmp"}
	if profileExists(hotspotProfile) {
		if _, err := Run("nmcli", append([]string{"con", "modify", "id", hotspotProfile}, settings...)...); err != nil {
			return err
		}
	} else {
		args := append([]string{"con", "add", "type", "wifi", "con-name", hotspotProfile}, settings...)
		if _, err := Run("nmcli", args...); err != nil {
			return err
		}
	}
	if err := setSecret(hotspotProfile, "802-11-wireless-security.psk", password); err != nil {
		return err
	}
	_, err := RunTimeout(30*time.Second, "nmcli", "con", "up", "id", hotspotProfile)
	return err
}

func StopHotspot() error {
	_, err := Run("nmcli", "con", "down", "id", hotspotProfile)
	return err
}

func HotspotActive() bool {
	out, _ := Run("nmcli", "-t", "-f", "NAME", "con", "show", "--active")
	for _, l := range strings.Split(out, "\n") {
		if l == hotspotProfile {
			return true
		}
	}
	return false
}
