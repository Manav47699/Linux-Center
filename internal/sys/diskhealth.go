package sys

import (
	"errors"
	"sort"
	"strings"

	"github.com/godbus/dbus/v5"
)

// ---------------------------------------------------------------------------
// Drive health
//
// udisks2 keeps SMART data for every drive and publishes it on the system
// bus to any user, so none of this needs root or smartmontools. NVMe data
// needs udisks2 2.10+. USB enclosures usually hide SMART from the host.
// ---------------------------------------------------------------------------

type HealthState int

const (
	HealthUnknown HealthState = iota
	HealthGood
	HealthWearing
	HealthFailing
)

type DriveHealth struct {
	Object   dbus.ObjectPath
	Device   string // /dev/nvme0n1
	Title    string // vendor + model
	Size     uint64
	NVMe     bool
	Rotating bool
	USB      bool

	State  HealthState
	Reason string // why it isn't "good", in plain words

	TempC        float64 // 0 = unknown
	PowerOnHours uint64
	PercentUsed  int // NVMe wear, -1 = unknown
	SpareLeft    int // NVMe spare capacity %, -1 = unknown
	BadSectors   int64
	MediaErrors  uint64

	SelfTestRunning   bool
	SelfTestRemaining int    // percent left while running
	SelfTestResult    string // last result, e.g. "success"
}

const (
	udisksName  = "org.freedesktop.UDisks2"
	udisksDrive = "org.freedesktop.UDisks2.Drive"
	udisksAta   = "org.freedesktop.UDisks2.Drive.Ata"
	udisksNVMe  = "org.freedesktop.UDisks2.NVMe.Controller"
	udisksBlock = "org.freedesktop.UDisks2.Block"
)

// noAuth stops udisks from popping up a password dialog for a read.
var noAuth = map[string]dbus.Variant{"auth.no_user_interaction": dbus.MakeVariant(true)}

// DriveHealths lists internal and external drives with whatever health
// information udisks2 has for them. An error means udisks2 isn't running.
func DriveHealths() ([]DriveHealth, error) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return nil, err
	}
	var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	err = conn.Object(udisksName, "/org/freedesktop/UDisks2").
		Call("org.freedesktop.DBus.ObjectManager.GetManagedObjects", 0).Store(&objs)
	if err != nil {
		return nil, err
	}
	// Map each drive to its whole-disk block device.
	devs := map[dbus.ObjectPath]string{}
	for _, ifaces := range objs {
		blk, ok := ifaces[udisksBlock]
		if !ok {
			continue
		}
		if _, isPart := ifaces["org.freedesktop.UDisks2.Partition"]; isPart {
			continue
		}
		drive, _ := blk["Drive"].Value().(dbus.ObjectPath)
		if drive == "/" || drive == "" {
			continue
		}
		dev := cString(blk["PreferredDevice"].Value())
		if dev == "" {
			dev = cString(blk["Device"].Value())
		}
		if _, seen := devs[drive]; !seen || len(dev) < len(devs[drive]) {
			devs[drive] = dev
		}
	}

	var out []DriveHealth
	for path, ifaces := range objs {
		d, ok := ifaces[udisksDrive]
		if !ok {
			continue
		}
		h := DriveHealth{Object: path, Device: devs[path], PercentUsed: -1, SpareLeft: -1}
		h.Title = strings.TrimSpace(vString(d["Vendor"]) + " " + vString(d["Model"]))
		h.Size = vUint(d["Size"])
		h.USB = vString(d["ConnectionBus"]) == "usb"
		h.Rotating = vInt(d["RotationRate"]) != 0
		if h.Size == 0 || vBool(d["MediaRemovable"]) && !vBool(d["MediaAvailable"]) {
			continue // card readers and empty optical drives
		}
		if ata, ok := ifaces[udisksAta]; ok {
			readAta(&h, ata)
		}
		if nv, ok := ifaces[udisksNVMe]; ok {
			h.NVMe = true
			readNVMe(conn, &h, nv)
		}
		classify(&h)
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].USB != out[j].USB {
			return !out[i].USB
		}
		return out[i].Device < out[j].Device
	})
	return out, nil
}

func readAta(h *DriveHealth, p map[string]dbus.Variant) {
	if !vBool(p["SmartSupported"]) || !vBool(p["SmartEnabled"]) || vUint(p["SmartUpdated"]) == 0 {
		return
	}
	h.State = HealthGood
	if vBool(p["SmartFailing"]) {
		h.State, h.Reason = HealthFailing, "The drive reports that it expects to fail soon"
	}
	if k := vFloat(p["SmartTemperature"]); k > 200 {
		h.TempC = k - 273.15
	}
	h.PowerOnHours = vUint(p["SmartPowerOnSeconds"]) / 3600
	h.BadSectors = vInt(p["SmartNumBadSectors"])
	if n := vInt(p["SmartNumAttributesFailing"]); n > 0 && h.State != HealthFailing {
		h.State, h.Reason = HealthFailing, "Some health checks are below the manufacturer's safe limit"
	}
	readSelfTest(h, p)
}

func readNVMe(conn *dbus.Conn, h *DriveHealth, p map[string]dbus.Variant) {
	if vUint(p["SmartUpdated"]) == 0 {
		return
	}
	h.State = HealthGood
	if k := vFloat(p["SmartTemperature"]); k > 200 {
		h.TempC = k - 273.15
	}
	h.PowerOnHours = vUint(p["SmartPowerOnHours"])
	if warn, _ := p["SmartCriticalWarning"].Value().([]string); len(warn) > 0 {
		h.State, h.Reason = HealthFailing, nvmeWarning(warn)
	}
	readSelfTest(h, p)

	var attrs map[string]dbus.Variant
	if conn.Object(udisksName, h.Object).Call(udisksNVMe+".SmartGetAttributes", 0, noAuth).Store(&attrs) == nil {
		if v, ok := attrs["percent_used"]; ok {
			h.PercentUsed = int(vUint(v))
		}
		if v, ok := attrs["avail_spare"]; ok {
			h.SpareLeft = int(vUint(v))
			if t, ok := attrs["spare_thresh"]; ok && h.SpareLeft < int(vUint(t)) && h.State != HealthFailing {
				h.State, h.Reason = HealthFailing, "The drive has run out of spare space for worn-out cells"
			}
		}
		h.MediaErrors = vUint(attrs["media_errors"])
	}
}

func readSelfTest(h *DriveHealth, p map[string]dbus.Variant) {
	st := vString(p["SmartSelftestStatus"])
	h.SelfTestRunning = st == "inprogress"
	h.SelfTestRemaining = int(vInt(p["SmartSelftestPercentRemaining"]))
	if !h.SelfTestRunning {
		h.SelfTestResult = st
	}
}

func classify(h *DriveHealth) {
	if h.State != HealthGood {
		if h.State == HealthUnknown && h.USB {
			h.Reason = "Health isn't available for drives connected over USB"
		}
		return
	}
	switch {
	case h.PercentUsed >= 100:
		h.State, h.Reason = HealthFailing, "The drive has passed its rated lifetime of writes"
	case h.BadSectors > 0:
		h.State, h.Reason = HealthWearing, "The drive has found and replaced some bad sectors. Keep a backup"
	case h.MediaErrors > 0:
		h.State, h.Reason = HealthWearing, "The drive has reported some read errors. Keep a backup"
	case h.PercentUsed >= 80:
		h.State, h.Reason = HealthWearing, "Most of the drive's rated lifetime is used up"
	}
}

func nvmeWarning(w []string) string {
	m := map[string]string{
		"spare":        "The drive is running out of spare space",
		"temperature":  "The drive is too hot",
		"degraded":     "The drive's reliability is degraded",
		"readonly":     "The drive has switched itself to read-only",
		"volatile_mem": "The drive's backup memory has failed",
		"pmr_readonly": "Part of the drive has switched to read-only",
	}
	if s, ok := m[w[0]]; ok {
		return s
	}
	return "The drive reports a critical warning: " + w[0]
}

// StartDriveSelfTest starts a short (about two minutes) self-test. udisks
// asks for permission through polkit itself.
func StartDriveSelfTest(h DriveHealth) error {
	conn, err := dbus.SystemBus()
	if err != nil {
		return err
	}
	iface := udisksAta
	if h.NVMe {
		iface = udisksNVMe
	}
	opts := map[string]dbus.Variant{}
	call := conn.Object(udisksName, h.Object).Call(iface+".SmartSelftestStart", 0, "short", opts)
	if call.Err != nil {
		var de dbus.Error
		if errors.As(call.Err, &de) && len(de.Body) > 0 {
			if s, ok := de.Body[0].(string); ok {
				return errors.New(s)
			}
		}
		return call.Err
	}
	return nil
}

// ---------------------------------------------------------------------------
// Variant helpers. udisks uses a mix of integer widths; accept them all.
// ---------------------------------------------------------------------------

func vUint(v dbus.Variant) uint64 {
	switch x := v.Value().(type) {
	case uint8:
		return uint64(x)
	case uint16:
		return uint64(x)
	case uint32:
		return uint64(x)
	case uint64:
		return x
	case int16:
		return uint64(max(x, 0))
	case int32:
		return uint64(max(x, 0))
	case int64:
		return uint64(max(x, 0))
	case float64:
		return uint64(max(x, 0))
	}
	return 0
}

func vInt(v dbus.Variant) int64 {
	switch x := v.Value().(type) {
	case int16:
		return int64(x)
	case int32:
		return int64(x)
	case int64:
		return x
	case float64:
		return int64(x)
	}
	return int64(vUint(v))
}

func vFloat(v dbus.Variant) float64 {
	if f, ok := v.Value().(float64); ok {
		return f
	}
	return float64(vUint(v))
}

func vBool(v dbus.Variant) bool { b, _ := v.Value().(bool); return b }

func vString(v dbus.Variant) string { s, _ := v.Value().(string); return s }

// cString decodes udisks' NUL-terminated byte arrays.
func cString(v any) string {
	b, _ := v.([]byte)
	return strings.TrimRight(string(b), "\x00")
}
