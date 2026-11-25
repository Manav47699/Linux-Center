package sys

import "testing"

func TestParseVPNs(t *testing.T) {
	out := "Home:802-11-wireless:yes\nwg0:wireguard:no\nWork\\: Office:vpn:yes\nlo:loopback:yes\n"
	v := parseVPNs(out)
	if len(v) != 2 || v[0].Name != "wg0" || v[0].Active || v[1].Name != "Work: Office" || !v[1].Active || v[1].Kind != "VPN" {
		t.Errorf("got %+v", v)
	}
}

func TestParsePowerProfilesCtl(t *testing.T) {
	out := "  performance:\n    CpuDriver:\tintel_pstate\n    Degraded:   no\n\n* balanced:\n    CpuDriver:\tintel_pstate\n\n  power-saver:\n    CpuDriver:\tintel_pstate\n"
	cur, all := parsePowerProfilesCtl(out)
	sortProfiles(all)
	if cur != "balanced" || len(all) != 3 || all[0] != "power-saver" || all[2] != "performance" {
		t.Errorf("got %q %v", cur, all)
	}
	p := []string{"performance", "quiet", "low-power", "balanced"}
	sortProfiles(p)
	if p[0] != "low-power" || p[3] != "performance" {
		t.Errorf("platform order %v", p)
	}
}

func TestValidSysfsWord(t *testing.T) {
	for _, ok := range []string{"balance_power", "low-power"} {
		if !validSysfsWord(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "x; rm", "A", "a b"} {
		if validSysfsWord(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
}
