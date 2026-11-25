package sys

import (
	"strings"
	"testing"
)

func TestParseXrandr(t *testing.T) {
	out := `Screen 0: minimum 8 x 8, current 4480 x 1440, maximum 32767 x 32767
eDP-1 connected primary 1920x1080+0+0 (normal left inverted right x axis y axis) 344mm x 194mm
   1920x1080     60.02*+  59.93
   1280x720      60.00
HDMI-1 connected 2560x1440+1920+0 (normal left inverted right x axis y axis) 597mm x 336mm
   2560x1440     59.95*+ 143.97
DP-1 disconnected (normal left inverted right x axis y axis)
DP-2 connected (normal left inverted right x axis y axis)
   1920x1080     60.00 +
`
	s := parseXrandr(out)
	if len(s) != 3 {
		t.Fatalf("got %d screens", len(s))
	}
	if !s[0].Primary || !s[0].Builtin || s[0].Mode != "1920x1080@60.02" || len(s[0].Modes) != 3 {
		t.Errorf("eDP = %+v", s[0])
	}
	if s[1].X != 1920 || len(s[1].Modes) != 2 || s[1].Modes[1].Hz != 143.97 {
		t.Errorf("HDMI = %+v", s[1])
	}
	if s[2].Enabled || !s[2].Modes[0].Preferred {
		t.Errorf("DP-2 = %+v", s[2])
	}
}

func TestParseKscreenAndArgs(t *testing.T) {
	out := `{"outputs":[{"id":1,"name":"eDP-1","enabled":true,"connected":true,"priority":1,"currentModeId":"2","scale":1.25,
	"pos":{"x":0,"y":0},"modes":[{"id":"1","refreshRate":48,"size":{"width":2560,"height":1600}},{"id":"2","refreshRate":60,"size":{"width":2560,"height":1600}}],
	"preferredModes":["2"]},{"name":"HDMI-A-1","connected":false}]}`
	s, err := parseKscreen(out)
	if err != nil || len(s) != 1 || s[0].Mode != "2" || s[0].Scale != 1.25 || !s[0].Primary || !s[0].Modes[1].Preferred {
		t.Fatalf("got %+v %v", s, err)
	}
	args := strings.Join(kscreenArgs(s), " ")
	if args != "output.eDP-1.enable output.eDP-1.mode.2 output.eDP-1.scale.1.25 output.eDP-1.position.0,0 output.eDP-1.priority.1" {
		t.Errorf("args = %s", args)
	}
}

func TestParseWlrRandr(t *testing.T) {
	out := `[{"name":"eDP-1","make":"BOE","model":"0x095F","enabled":true,"position":{"x":0,"y":0},"scale":1.5,
	"modes":[{"width":2256,"height":1504,"refresh":59.999,"preferred":true,"current":true}]},
	{"name":"DP-3","make":"Dell Inc.","model":"U2720Q","enabled":false,"scale":1,"modes":[]}]`
	s, err := parseWlrRandr(out)
	if err != nil || len(s) != 2 || s[0].Mode != "2256x1504@59.999" || s[1].Title != "Dell Inc. U2720Q" {
		t.Errorf("got %+v %v", s, err)
	}
}

func TestArrange(t *testing.T) {
	s := []Screen{
		{Connector: "A", Enabled: true, Scale: 2, Mode: "m", Modes: []ScreenMode{{ID: "m", W: 2560, H: 1600}}},
		{Connector: "B", Enabled: true, Scale: 1, Mode: "m", Modes: []ScreenMode{{ID: "m", W: 1920, H: 1080}}},
	}
	ArrangeLeftToRight(s, []string{"B", "A"}, true)
	if s[1].X != 0 || s[0].X != 1920 {
		t.Errorf("logical = %+v", s)
	}
	ArrangeLeftToRight(s, []string{"A", "B"}, true)
	if s[1].X != 1280 {
		t.Errorf("scaled width = %d", s[1].X)
	}
	ArrangeLeftToRight(s, []string{"A", "B"}, false)
	if s[1].X != 2560 {
		t.Errorf("physical = %d", s[1].X)
	}
	if o := ScreenOrder(s); o[0] != "A" {
		t.Errorf("order = %v", o)
	}
}

func TestDDC(t *testing.T) {
	out := "Display 1\n   I2C bus:  /dev/i2c-4\n   Monitor:             DEL:DELL U2720Q:ABC\n\nInvalid display\n   I2C bus:  /dev/i2c-5\n   DDC communication failed\n\nDisplay 2\n   I2C bus:  /dev/i2c-6\n   Monitor:   GSM:LG HDR 4K:\n"
	d := parseDDCDetect(out)
	if len(d) != 2 || d[0].Model != "DELL U2720Q" || d[1].Num != 2 || d[1].Bus != "/dev/i2c-6" {
		t.Errorf("got %+v", d)
	}
	if c, m := parseVCP("VCP 10 C 50 100"); c != 50 || m != 100 {
		t.Errorf("vcp = %d %d", c, m)
	}
	if c, _ := parseVCP("VCP 10 ERR"); c != -1 {
		t.Error("error reply")
	}
}

func TestNvidiaPowerLimits(t *testing.T) {
	l := parseNvidiaPowerLimits("0, NVIDIA GeForce RTX 3080, 320.00, 100.00, 370.00, 320.00\n1, NVIDIA GeForce RTX 3050 Laptop GPU, [N/A], [N/A], [N/A], [N/A]\n")
	if len(l) != 1 || l[0].MaxW != 370 || l[0].index != "0" {
		t.Errorf("got %+v", l)
	}
	if err := SetGPUPowerLimit(l[0], 500); err == nil {
		t.Error("over max accepted")
	}
}
