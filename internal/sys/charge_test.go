package sys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSys builds a throwaway sysfs tree. files maps paths relative to the
// root to their contents.
func fakeSys(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for p, v := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestChargeTypes(t *testing.T) {
	if got := chargeTypeActive("Fast [Standard] Long_Life"); got != "Standard" {
		t.Errorf("active = %q", got)
	}
	if !chargeTypeAvailable("[Long_Life] Standard", "Long_Life") {
		t.Error("Long_Life should be available")
	}
	if chargeTypeAvailable("Standard Fast", "Custom") {
		t.Error("Custom should not be available")
	}
}

func TestChargeControlDetection(t *testing.T) {
	cases := []struct {
		name      string
		files     map[string]string
		kind      ChargeKind
		backend   string
		limit     int
		lastAbove int // Choices must end with 100
	}{
		{"thinkpad", map[string]string{
			"class/power_supply/BAT0/charge_control_end_threshold":   "80",
			"class/power_supply/BAT0/charge_control_start_threshold": "75",
		}, ChargeThreshold, "threshold", 80, 100},
		{"legacy names", map[string]string{
			"class/power_supply/BAT0/charge_stop_threshold": "90",
		}, ChargeThreshold, "threshold", 90, 100},
		{"dell custom", map[string]string{
			"class/power_supply/BAT0/charge_types":                   "Fast Standard Adaptive [Custom]",
			"class/power_supply/BAT0/charge_control_end_threshold":   "80",
			"class/power_supply/BAT0/charge_control_start_threshold": "75",
		}, ChargeThreshold, "dell", 80, 100},
		{"dell standard ignores stale threshold", map[string]string{
			"class/power_supply/BAT0/charge_types":                 "Fast [Standard] Adaptive Custom",
			"class/power_supply/BAT0/charge_control_end_threshold": "80",
		}, ChargeThreshold, "dell", 100, 100},
		{"ideapad charge_types on", map[string]string{
			"class/power_supply/BAT0/charge_types": "Standard [Long_Life]",
		}, ChargeCareMode, "types", 0, 0},
		{"ideapad charge_types off", map[string]string{
			"class/power_supply/BAT0/charge_types": "[Standard] Long_Life",
		}, ChargeCareMode, "types", 100, 0},
		{"ideapad legacy", map[string]string{
			"class/power_supply/BAT0/status":                                 "Charging",
			"bus/platform/drivers/ideapad_acpi/VPC2004:00/conservation_mode": "1",
		}, ChargeCareMode, "ideapad", 0, 0},
		{"lg gram", map[string]string{
			"class/power_supply/BAT0/status":                "Charging",
			"devices/platform/lg-laptop/battery_care_limit": "80",
		}, ChargeCareMode, "lg", 80, 0},
		{"huawei", map[string]string{
			"class/power_supply/BAT0/status":                        "Charging",
			"devices/platform/huawei-wmi/charge_control_thresholds": "70 80",
		}, ChargeThreshold, "huawei", 80, 100},
		{"none", map[string]string{
			"class/power_supply/BAT0/status": "Charging",
		}, ChargeNone, "", 100, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := fakeSys(t, tc.files)
			c := readChargeControl(filepath.Join(root, "class/power_supply/BAT0"), root)
			if c.Kind != tc.kind || c.backend != tc.backend || c.Limit != tc.limit {
				t.Fatalf("got kind=%v backend=%q limit=%d, want %v %q %d", c.Kind, c.backend, c.Limit, tc.kind, tc.backend, tc.limit)
			}
			if tc.lastAbove > 0 && (len(c.Choices) == 0 || c.Choices[len(c.Choices)-1] != 100) {
				t.Errorf("choices %v should end in 100", c.Choices)
			}
		})
	}
}

func TestChargeChoicesPerVendor(t *testing.T) {
	root := fakeSys(t, map[string]string{
		"class/dmi/id/sys_vendor":                              "ASUSTeK COMPUTER INC.",
		"class/power_supply/BAT0/charge_control_end_threshold": "100",
	})
	c := readChargeControl(filepath.Join(root, "class/power_supply/BAT0"), root)
	if c.Choices[0] != 40 {
		t.Errorf("ASUS choices = %v, want 40/60/80/100", c.Choices)
	}
	root = fakeSys(t, map[string]string{
		"class/power_supply/macsmc-battery/charge_control_end_threshold": "100",
	})
	c = readChargeControl(filepath.Join(root, "class/power_supply/macsmc-battery"), root)
	if len(c.Choices) != 2 || c.Choices[0] != 80 {
		t.Errorf("Apple choices = %v, want 80/100", c.Choices)
	}
}

func TestChargeScript(t *testing.T) {
	c := ChargeControl{Kind: ChargeThreshold, backend: "threshold", endPath: "/x/end", startPath: "/x/start"}
	s, err := chargeScript(c, 80)
	if err != nil {
		t.Fatal(err)
	}
	// Start must be moved out of the way before the end is lowered.
	if strings.Index(s, "echo 0 > '/x/start'") > strings.Index(s, "echo 80 > '/x/end'") {
		t.Errorf("start not reset before end: %s", s)
	}
	if !strings.Contains(s, "echo 75 > '/x/start'") {
		t.Errorf("start threshold missing: %s", s)
	}
	// Must be safe inside a systemd ExecStart= line.
	if strings.ContainsAny(s, "$%") {
		t.Errorf("script contains $ or %%: %s", s)
	}

	d := ChargeControl{Kind: ChargeThreshold, backend: "dell", endPath: "/x/end", startPath: "/x/start", typesPath: "/x/types"}
	s, _ = chargeScript(d, 60)
	if !strings.HasPrefix(s, "echo Custom > '/x/types'") || !strings.Contains(s, "echo 55 > '/x/start'") {
		t.Errorf("dell script = %s", s)
	}
	s, _ = chargeScript(d, 100)
	if s != "echo Standard > '/x/types'" {
		t.Errorf("dell off = %s", s)
	}

	l := ChargeControl{Kind: ChargeCareMode, backend: "types", typesPath: "/x/types"}
	if s, _ := chargeScript(l, 0); s != "echo Long_Life > '/x/types'" {
		t.Errorf("care on = %s", s)
	}
	if _, err := chargeScript(ChargeControl{}, 80); err == nil {
		t.Error("expected error for unsupported battery")
	}
}

func TestChargeBehaviour(t *testing.T) {
	root := fakeSys(t, map[string]string{"BAT0/charge_behaviour": "[auto] inhibit-charge force-discharge"})
	cur, all := ChargeBehaviour(filepath.Join(root, "BAT0"))
	if cur != "auto" || len(all) != 3 {
		t.Errorf("got %q %v", cur, all)
	}
}
