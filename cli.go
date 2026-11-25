package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"linuxcentre/internal/sys"
)

// Command-line mode: a few common settings without opening the window,
// handy for scripts and for helping someone over a forum.
//
//	LinuxCentre status
//	LinuxCentre get <setting>
//	LinuxCentre set <setting> <value>

type cliSetting struct {
	name, help string
	get        func() (string, error)
	set        func(string) error
}

func cliSettings() []cliSetting {
	onOff := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	parseOnOff := func(v string) (bool, error) {
		switch strings.ToLower(v) {
		case "on", "true", "1", "yes":
			return true, nil
		case "off", "false", "0", "no":
			return false, nil
		}
		return false, errors.New("use on or off")
	}
	return []cliSetting{
		{"battery.charge-limit", "percent to stop charging at, or 100 for none (care-mode laptops: on/off)",
			func() (string, error) {
				b := sys.ReadBattery()
				switch b.Charge.Kind {
				case sys.ChargeThreshold:
					return strconv.Itoa(b.Charge.Limit), nil
				case sys.ChargeCareMode:
					return onOff(b.Charge.CareOn()), nil
				}
				return "", errors.New("this battery has no charge limit")
			},
			func(v string) error {
				b := sys.ReadBattery()
				if b.Charge.Kind == sys.ChargeCareMode {
					on, err := parseOnOff(v)
					if err != nil {
						return err
					}
					p := 100
					if on {
						p = 80
					}
					return sys.SetChargeLimit(b.Dir, b.Charge, p)
				}
				n, err := strconv.Atoi(strings.TrimSuffix(v, "%"))
				if err != nil {
					return errors.New("give a percentage, e.g. 80")
				}
				return sys.SetChargeLimit(b.Dir, b.Charge, n)
			}},
		{"power.mode", "power-saver, balanced or performance",
			func() (string, error) {
				cur, all := sys.PowerProfiles()
				if cur == "" {
					return "", errors.New("power modes aren't available")
				}
				return cur + "   (available: " + strings.Join(all, ", ") + ")", nil
			},
			func(v string) error { return sys.SetPowerProfile(v) }},
		{"cpu.governor", "CPU governor, e.g. powersave or performance",
			func() (string, error) {
				g, all := sys.CPUGovernor()
				return g + "   (available: " + strings.Join(all, ", ") + ")", nil
			},
			func(v string) error { return sys.SetCPUGovernor(v) }},
		{"display.brightness", "screen brightness 1-100",
			func() (string, error) {
				b, ok := sys.ReadBacklight()
				if !ok {
					return "", errors.New("no adjustable backlight")
				}
				return fmt.Sprintf("%.0f", b.Fraction()*100), nil
			},
			func(v string) error {
				b, ok := sys.ReadBacklight()
				if !ok {
					return errors.New("no adjustable backlight")
				}
				n, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 64)
				if err != nil || n < 1 || n > 100 {
					return errors.New("give a number from 1 to 100")
				}
				return sys.SetBrightness(b, n/100)
			}},
		{"keyboard.backlight", "keyboard backlight 0-100",
			func() (string, error) {
				c, m := sys.KbdBacklight()
				if m == 0 {
					return "", errors.New("no keyboard backlight")
				}
				return strconv.Itoa(c * 100 / m), nil
			},
			func(v string) error {
				_, m := sys.KbdBacklight()
				n, err := strconv.Atoi(strings.TrimSuffix(v, "%"))
				if m == 0 || err != nil || n < 0 || n > 100 {
					return errors.New("give a number from 0 to 100")
				}
				return sys.SetKbdBacklight((n*m + 50) / 100)
			}},
		{"wifi", "on or off",
			func() (string, error) { return onOff(sys.WifiEnabled()), nil },
			func(v string) error {
				on, err := parseOnOff(v)
				if err != nil {
					return err
				}
				return sys.SetWifiEnabled(on)
			}},
		{"sleep.mode", "s2idle or deep (applies until restart)",
			func() (string, error) {
				cur, all := sys.MemSleep()
				return cur + "   (available: " + strings.Join(all, ", ") + ")", nil
			},
			func(v string) error { return sys.SetMemSleep(v, false) }},
	}
}

func cliUsage() {
	fmt.Println(`Linux Centre ` + version + `

Usage:
  LinuxCentre                         open the app
  LinuxCentre status                  a short summary of this computer
  LinuxCentre get <setting>           show a setting
  LinuxCentre set <setting> <value>   change a setting
  LinuxCentre --report [--no-redact]  a help report for forums
  LinuxCentre --install | --uninstall add or remove the app-menu entry
  LinuxCentre --version

Settings:`)
	for _, s := range cliSettings() {
		fmt.Printf("  %-20s %s\n", s.name, s.help)
	}
}

func runCLI(args []string) int {
	find := func(name string) *cliSetting {
		for _, s := range cliSettings() {
			if s.name == name {
				s := s
				return &s
			}
		}
		return nil
	}
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}
	switch args[0] {
	case "status":
		info := sys.LoadSystemInfo()
		fmt.Printf("%s · %s · kernel %s\n", strings.TrimSpace(info.Vendor+" "+info.Model), info.OS, info.Kernel)
		if b := sys.ReadBattery(); b.Present {
			fmt.Printf("Battery: %d%% %s, health %d%%, %d cycles\n", b.Percent, strings.ToLower(b.Status), b.HealthPercent, b.Cycles)
		}
		if cur, _ := sys.PowerProfiles(); cur != "" {
			fmt.Println("Power mode:", cur)
		}
		if hs, err := sys.DriveHealths(); err == nil {
			for _, h := range hs {
				state := map[sys.HealthState]string{sys.HealthGood: "healthy", sys.HealthWearing: "wearing", sys.HealthFailing: "FAILING"}[h.State]
				if state == "" {
					state = "health unknown"
				}
				fmt.Printf("Drive %s: %s\n", h.Title, state)
			}
		}
		if f := sys.FailedUnits(); len(f) > 0 {
			fmt.Printf("Failed services: %d (open Health & security for details)\n", len(f))
		}
		return 0
	case "get":
		if len(args) < 2 {
			cliUsage()
			return 2
		}
		s := find(args[1])
		if s == nil {
			return fail(fmt.Errorf("unknown setting %q", args[1]))
		}
		v, err := s.get()
		if err != nil {
			return fail(err)
		}
		fmt.Println(v)
		return 0
	case "set":
		if len(args) < 3 {
			cliUsage()
			return 2
		}
		s := find(args[1])
		if s == nil {
			return fail(fmt.Errorf("unknown setting %q", args[1]))
		}
		if err := s.set(args[2]); err != nil {
			return fail(err)
		}
		return 0
	}
	cliUsage()
	return 2
}
