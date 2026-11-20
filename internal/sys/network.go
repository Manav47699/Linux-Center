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

func ConnectWifi(ssid, password string) error {
	var err error
	if password == "" {
		// Known network or open network.
		if _, e := RunTimeout(45*time.Second, "nmcli", "con", "up", "id", ssid); e == nil {
			return nil
		}
		_, err = RunTimeout(45*time.Second, "nmcli", "dev", "wifi", "connect", ssid)
	} else {
		_, err = RunTimeout(45*time.Second, "nmcli", "dev", "wifi", "connect", ssid, "password", password)
	}
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "secrets were required") {
		// A failed attempt leaves a broken profile behind; clean it up.
		Run("nmcli", "con", "delete", "id", ssid)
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

func StartHotspot(ssid, password string) error {
	if len(password) < 8 {
		return errors.New("The password needs at least 8 characters")
	}
	_, err := RunTimeout(30*time.Second, "nmcli", "dev", "wifi", "hotspot", "ssid", ssid, "password", password)
	return err
}

func StopHotspot() error {
	_, err := Run("nmcli", "con", "down", "id", "Hotspot")
	return err
}

func HotspotActive() bool {
	out, _ := Run("nmcli", "-t", "-f", "NAME", "con", "show", "--active")
	for _, l := range strings.Split(out, "\n") {
		if l == "Hotspot" {
			return true
		}
	}
	return false
}
