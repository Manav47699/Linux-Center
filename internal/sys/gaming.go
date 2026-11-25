package sys

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

// ---------------------------------------------------------------------------
// GPU power limits. These are firmware-bounded (min/max come from the card)
// and reset on restart, which keeps experiments safe.
// ---------------------------------------------------------------------------

type GPUPowerLimit struct {
	Name                   string
	Vendor                 string // "AMD" or "NVIDIA"
	CurW, MinW, MaxW, DefW float64
	path                   string // AMD hwmon power1_cap
	index                  string // NVIDIA GPU index
}

func ReadGPUPowerLimits() []GPUPowerLimit {
	var out []GPUPowerLimit
	for _, cap := range globAll("/sys/class/drm/card[0-9]/device/hwmon/hwmon*/power1_cap") {
		dev := filepath.Dir(filepath.Dir(filepath.Dir(cap)))
		if ReadFile(filepath.Join(dev, "vendor")) != "0x1002" {
			continue
		}
		rd := func(f string) float64 { v, _ := ReadInt(f); return float64(v) / 1e6 }
		l := GPUPowerLimit{Vendor: "AMD", Name: "AMD graphics", path: cap, CurW: rd(cap), MinW: rd(cap + "_min"), MaxW: rd(cap + "_max"), DefW: rd(cap + "_default")}
		if l.MaxW > l.MinW && l.CurW > 0 {
			out = append(out, l)
		}
	}
	if Has("nvidia-smi") {
		o, err := Run("nvidia-smi", "--query-gpu=index,name,power.limit,power.min_limit,power.max_limit,power.default_limit", "--format=csv,noheader,nounits")
		if err == nil {
			out = append(out, parseNvidiaPowerLimits(o)...)
		}
	}
	return out
}

func parseNvidiaPowerLimits(o string) []GPUPowerLimit {
	var out []GPUPowerLimit
	for _, line := range strings.Split(o, "\n") {
		f := strings.Split(line, ",")
		if len(f) < 6 {
			continue
		}
		num := func(s string) float64 { v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64); return v }
		l := GPUPowerLimit{Vendor: "NVIDIA", index: strings.TrimSpace(f[0]), Name: strings.TrimSpace(f[1]),
			CurW: num(f[2]), MinW: num(f[3]), MaxW: num(f[4]), DefW: num(f[5])}
		// Laptops often report "[N/A]": the limit isn't adjustable there.
		if l.MaxW > l.MinW && l.CurW > 0 {
			out = append(out, l)
		}
	}
	return out
}

func SetGPUPowerLimit(l GPUPowerLimit, watts float64) error {
	if watts < l.MinW || watts > l.MaxW {
		return fmt.Errorf("choose between %.0f and %.0f W", l.MinW, l.MaxW)
	}
	switch l.Vendor {
	case "AMD":
		if !strings.HasPrefix(l.path, "/sys/") {
			return errors.New("invalid device")
		}
		_, err := RunRoot(fmt.Sprintf("echo %d > %s", int64(watts*1e6), Quote(l.path)))
		return err
	case "NVIDIA":
		if _, err := strconv.Atoi(l.index); err != nil {
			return errors.New("invalid device")
		}
		_, err := RunRoot(fmt.Sprintf("nvidia-smi -i %s -pl %.0f", l.index, watts))
		return err
	}
	return errors.New("not supported")
}

// ---------------------------------------------------------------------------
// Gaming helpers: Feral GameMode and MangoHud.
// ---------------------------------------------------------------------------

type GamingStatus struct {
	GameMode        bool // installed
	GameModeClients int  // games using it right now
	MangoHud        bool // installed
	MangoHudGlobal  bool // shown in every Vulkan/OpenGL app
}

func mangoEnvFile() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config/environment.d/90-linux-centre-mangohud.conf")
}

func ReadGamingStatus() GamingStatus {
	s := GamingStatus{GameMode: Has("gamemoded"), MangoHud: Has("mangohud")}
	if s.GameMode {
		if conn, err := dbus.SessionBus(); err == nil {
			if v, err := conn.Object("com.feralinteractive.GameMode", "/com/feralinteractive/GameMode").GetProperty("com.feralinteractive.GameMode.ClientCount"); err == nil {
				if n, ok := v.Value().(int32); ok {
					s.GameModeClients = int(n)
				}
			}
		}
	}
	s.MangoHudGlobal = strings.Contains(ReadFile(mangoEnvFile()), "MANGOHUD=1")
	return s
}

// SetMangoHudGlobal shows the MangoHud overlay in every game (and every
// other Vulkan app) from the next login.
func SetMangoHudGlobal(on bool) error {
	f := mangoEnvFile()
	if !on {
		err := os.Remove(f)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	return os.WriteFile(f, []byte("# Written by Linux Centre: show the MangoHud overlay in games.\nMANGOHUD=1\n"), 0o644)
}
