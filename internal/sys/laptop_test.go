package sys

import "testing"

func TestLaptopSettings(t *testing.T) {
	root := fakeSys(t, map[string]string{
		"devices/platform/lg-laptop/fn_lock":                                           "0",
		"devices/platform/lg-laptop/usb_charge":                                        "1",
		"devices/platform/lg-laptop/fan_mode":                                          "garbage",
		"devices/platform/asus-nb-wmi/gpu_mux_mode":                                    "1",
		"class/firmware-attributes/asus-armoury/attributes/ppt_pl1_spl/type":           "integer",
		"class/firmware-attributes/asus-armoury/attributes/ppt_pl1_spl/current_value":  "45",
		"class/firmware-attributes/asus-armoury/attributes/ppt_pl1_spl/min_value":      "15",
		"class/firmware-attributes/asus-armoury/attributes/ppt_pl1_spl/max_value":      "80",
		"class/firmware-attributes/asus-armoury/attributes/ppt_pl1_spl/default_value":  "45",
		"class/firmware-attributes/asus-armoury/attributes/boot_sound/type":            "enumeration",
		"class/firmware-attributes/asus-armoury/attributes/boot_sound/current_value":   "0",
		"class/firmware-attributes/asus-armoury/attributes/boot_sound/possible_values": "0;1",
		"class/firmware-attributes/dell-wmi-sysman/attributes/Camera/type":             "enumeration",
		"class/firmware-attributes/dell-wmi-sysman/attributes/Camera/current_value":    "Enabled",
		"class/firmware-attributes/dell-wmi-sysman/attributes/Camera/possible_values":  "Enabled;Disabled",
	})
	s := laptopSettings(root)
	byTitle := map[string]LaptopSetting{}
	for _, x := range s {
		byTitle[x.Title] = x
	}
	if len(s) != 5 {
		t.Fatalf("got %d settings: %+v", len(s), s)
	}
	if !byTitle["Charge USB devices while off"].On() || byTitle["Fn lock"].On() {
		t.Error("toggle values")
	}
	p := byTitle["Sustained power limit"]
	if p.Kind != LaptopNumber || p.Min != 15 || p.Max != 80 || p.Unit != "W" {
		t.Errorf("ppt = %+v", p)
	}
	if byTitle["Boot sound"].Kind != LaptopToggle {
		t.Error("0;1 enumeration should be a toggle")
	}
	if g := byTitle["GPU mode"]; g.Kind != LaptopChoice || !g.Reboot {
		t.Errorf("mux = %+v", g)
	}
	if err := SetLaptopSetting(p, "200"); err == nil {
		t.Error("out-of-range power limit accepted")
	}
	if err := SetLaptopSetting(byTitle["GPU mode"], "2"); err == nil {
		t.Error("invalid choice accepted")
	}
}
