package sys

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
)

func HasBluetooth() bool {
	if !Has("bluetoothctl") {
		return false
	}
	out, err := RunTimeout(5*time.Second, "bluetoothctl", "list")
	return err == nil && strings.Contains(out, "Controller")
}

type BTAdapter struct {
	Name        string
	Powered     bool
	Discovering bool
	Blocked     bool
}

func BluetoothAdapter() BTAdapter {
	out, _ := RunTimeout(5*time.Second, "bluetoothctl", "show")
	a := BTAdapter{}
	for _, l := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "Alias":
			a.Name = v
		case "Powered":
			a.Powered = v == "yes"
		case "Discovering":
			a.Discovering = v == "yes"
		case "PowerState":
			a.Blocked = v == "off-blocked"
		}
	}
	return a
}

func SetBluetoothPower(on bool) error {
	if on && Has("rfkill") {
		Run("rfkill", "unblock", "bluetooth")
	}
	out, err := RunTimeout(8*time.Second, "bluetoothctl", "power", onOff(on))
	if err == nil && strings.Contains(out, "Failed") {
		return errors.New(firstLine(out))
	}
	return err
}

type BTDevice struct {
	MAC       string
	Name      string
	Icon      string // audio-headset, input-mouse, phone, ...
	Paired    bool
	Connected bool
	Trusted   bool
	Battery   int // -1 when unknown
}

func BluetoothDevices() []BTDevice {
	out, _ := RunTimeout(5*time.Second, "bluetoothctl", "devices")
	var devs []BTDevice
	for _, l := range strings.Split(out, "\n") {
		f := strings.SplitN(strings.TrimSpace(l), " ", 3)
		if len(f) < 2 || f[0] != "Device" {
			continue
		}
		d := BTDevice{MAC: f[1], Battery: -1}
		if len(f) == 3 {
			d.Name = f[2]
		}
		info, _ := RunTimeout(5*time.Second, "bluetoothctl", "info", d.MAC)
		for _, il := range strings.Split(info, "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(il), ":")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			switch k {
			case "Alias":
				if v != "" {
					d.Name = v
				}
			case "Icon":
				d.Icon = v
			case "Paired":
				d.Paired = v == "yes"
			case "Connected":
				d.Connected = v == "yes"
			case "Trusted":
				d.Trusted = v == "yes"
			case "Battery Percentage":
				// "0x5a (90)"
				if i := strings.Index(v, "("); i >= 0 {
					d.Battery, _ = strconv.Atoi(strings.Trim(v[i:], "()"))
				}
			}
		}
		// Unnamed beacons are noise; hide unless paired.
		if !d.Paired && (d.Name == "" || strings.ReplaceAll(d.Name, "-", ":") == d.MAC) {
			continue
		}
		devs = append(devs, d)
	}
	sort.SliceStable(devs, func(i, j int) bool {
		if devs[i].Connected != devs[j].Connected {
			return devs[i].Connected
		}
		if devs[i].Paired != devs[j].Paired {
			return devs[i].Paired
		}
		return strings.ToLower(devs[i].Name) < strings.ToLower(devs[j].Name)
	})
	return devs
}

// BluetoothScan looks for nearby devices for the given duration.
func BluetoothScan(d time.Duration) error {
	secs := strconv.Itoa(int(d.Seconds()))
	_, err := RunTimeout(d+5*time.Second, "bluetoothctl", "--timeout", secs, "scan", "on")
	return err
}

func bt(timeout time.Duration, args ...string) error {
	out, err := RunTimeout(timeout, "bluetoothctl", args...)
	if err != nil {
		return err
	}
	low := strings.ToLower(out)
	if strings.Contains(low, "failed") || strings.Contains(low, "not available") {
		return errors.New(firstLine(out))
	}
	return nil
}

func BluetoothConnect(mac string) error { return bt(30*time.Second, "connect", mac) }
func BluetoothDisconnect(mac string) error {
	return bt(15*time.Second, "disconnect", mac)
}
func BluetoothRemove(mac string) error { return bt(10*time.Second, "remove", mac) }

// BluetoothPair pairs, trusts and connects in one go, which is what users
// expect from a single "Pair" button.
func BluetoothPair(mac string) error {
	if err := bt(40*time.Second, "pair", mac); err != nil && !strings.Contains(err.Error(), "AlreadyExists") {
		return err
	}
	bt(5*time.Second, "trust", mac)
	return BluetoothConnect(mac)
}
