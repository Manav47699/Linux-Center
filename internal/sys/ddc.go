package sys

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// ---------------------------------------------------------------------------
// External monitor brightness over DDC/CI (ddcutil). The monitor must
// support DDC/CI and have it turned on in its own menu. Only brightness
// (VCP 0x10) and contrast (0x12) are exposed: arbitrary codes can confuse
// some monitors until they're unplugged.
// ---------------------------------------------------------------------------

type DDCDisplay struct {
	Num        int    // ddcutil display number
	Bus        string // /dev/i2c-N
	Model      string
	Brightness int // 0..Max, -1 unknown
	Max        int
}

type DDCState int

const (
	DDCNotInstalled DDCState = iota
	DDCNeedsSetup            // i2c-dev not loaded or no permission
	DDCReady
)

func DDCStatus() DDCState {
	if !Has("ddcutil") {
		return DDCNotInstalled
	}
	devs, _ := filepath.Glob("/dev/i2c-*")
	if len(devs) == 0 {
		return DDCNeedsSetup
	}
	for _, d := range devs {
		if f, err := os.OpenFile(d, os.O_RDWR, 0); err == nil {
			f.Close()
			return DDCReady
		}
	}
	return DDCNeedsSetup
}

func DDCDisplays() []DDCDisplay {
	out, err := RunTimeout(30*time.Second, "ddcutil", "detect", "--brief")
	if err != nil && out == "" {
		return nil
	}
	ds := parseDDCDetect(out)
	for i := range ds {
		ds[i].Brightness, ds[i].Max = ddcGet(ds[i].Num, "10")
	}
	return ds
}

func parseDDCDetect(out string) []DDCDisplay {
	var res []DDCDisplay
	var cur *DDCDisplay
	for _, l := range strings.Split(out, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "Display "):
			if cur != nil {
				res = append(res, *cur)
			}
			n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(t, "Display ")))
			cur = &DDCDisplay{Num: n, Brightness: -1}
		case strings.HasPrefix(t, "Invalid display"):
			if cur != nil {
				res = append(res, *cur)
			}
			cur = nil
		case cur != nil && strings.HasPrefix(t, "I2C bus:"):
			cur.Bus = strings.TrimSpace(strings.TrimPrefix(t, "I2C bus:"))
		case cur != nil && strings.HasPrefix(t, "Monitor:"):
			// "DEL:DELL U2720Q:ABC123" → "DELL U2720Q"
			parts := strings.Split(strings.TrimSpace(strings.TrimPrefix(t, "Monitor:")), ":")
			if len(parts) >= 2 {
				cur.Model = parts[1]
			}
		}
	}
	if cur != nil {
		res = append(res, *cur)
	}
	return res
}

// ddcGet parses "VCP 10 C 50 100".
func ddcGet(display int, code string) (cur, max int) {
	out, err := Run("ddcutil", "-d", strconv.Itoa(display), "getvcp", code, "--brief")
	if err != nil {
		return -1, 0
	}
	return parseVCP(out)
}

func parseVCP(out string) (cur, max int) {
	f := strings.Fields(out)
	if len(f) >= 5 && f[0] == "VCP" && f[2] == "C" {
		cur, _ = strconv.Atoi(f[3])
		max, _ = strconv.Atoi(f[4])
		return
	}
	return -1, 0
}

func SetDDCBrightness(display, value int) error {
	if value < 0 {
		return errors.New("invalid brightness")
	}
	_, err := RunTimeout(20*time.Second, "ddcutil", "-d", strconv.Itoa(display), "setvcp", "10", strconv.Itoa(value))
	return err
}

const ddcRule = `SUBSYSTEM=="i2c-dev", KERNEL=="i2c-[0-9]*", ATTRS{class}=="0x03*", TAG+="uaccess"`

// SetupDDC loads i2c-dev now and at boot, and lets the logged-in user talk
// to monitors (the same rule ddcutil ships on most distros).
func SetupDDC() error {
	script := fmt.Sprintf(`modprobe i2c-dev
echo i2c-dev > /etc/modules-load.d/i2c-dev.conf
if ! ls /usr/lib/udev/rules.d/60-ddcutil-i2c.rules /lib/udev/rules.d/60-ddcutil-i2c.rules >/dev/null 2>&1; then
  echo '%s' > /etc/udev/rules.d/60-linux-centre-i2c.rules
fi
udevadm control --reload && udevadm trigger --subsystem-match=i2c-dev --action=add
sleep 1`, ddcRule)
	_, err := RunRoot(script)
	return err
}

// HasAccelerometer asks iio-sensor-proxy whether the device can rotate.
func HasAccelerometer() bool {
	conn, err := dbus.SystemBus()
	if err != nil {
		return false
	}
	v, err := conn.Object("net.hadess.SensorProxy", "/net/hadess/SensorProxy").GetProperty("net.hadess.SensorProxy.HasAccelerometer")
	if err != nil {
		return false
	}
	b, _ := v.Value().(bool)
	return b
}
