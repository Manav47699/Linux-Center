package sys

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type TempSensor struct {
	Label    string
	Celsius  float64
	High     float64 // 0 when unknown
	Critical float64
}

type Fan struct {
	Label string
	RPM   int
	// Controllable fans expose a PWM channel.
	PWMPath    string // e.g. /sys/class/hwmon/hwmon3/pwm1
	PWM        int    // 0..255
	Manual     bool   // pwmN_enable == 1
	HasEnable  bool
	AutoMode   string // value written back to pwmN_enable for automatic control
	Chip       string
	Writable   bool
	FanPresent bool
}

type SensorChip struct {
	ID    string // hwmonN
	Name  string // driver name
	Title string // friendly name
	Temps []TempSensor
	Fans  []Fan
}

var chipTitles = map[string]string{
	"coretemp":       "Processor",
	"k10temp":        "Processor",
	"zenpower":       "Processor",
	"cpu_thermal":    "Processor",
	"nvme":           "NVMe SSD",
	"drivetemp":      "Hard drive",
	"amdgpu":         "Graphics (AMD)",
	"radeon":         "Graphics (AMD)",
	"nouveau":        "Graphics (NVIDIA)",
	"i915":           "Graphics (Intel)",
	"xe":             "Graphics (Intel)",
	"acpitz":         "Motherboard",
	"pch_cannonlake": "Chipset",
	"pch_skylake":    "Chipset",
	"pch_cometlake":  "Chipset",
	"iwlwifi_1":      "Wi-Fi adapter",
	"iwlwifi":        "Wi-Fi adapter",
	"mt7921_phy0":    "Wi-Fi adapter",
	"thinkpad":       "ThinkPad embedded controller",
	"dell_smm":       "Dell embedded controller",
	"asus":           "ASUS embedded controller",
	"acpi_fan":       "System fan",
	"spd5118":        "Memory",
	"jc42":           "Memory",
}

// ReadSensors enumerates every hwmon chip. Chips with nothing interesting
// (power adapters, USB-C ports) are skipped.
func ReadSensors() []SensorChip {
	dirs, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	sort.Slice(dirs, func(i, j int) bool { return natLess(dirs[i], dirs[j]) })
	var chips []SensorChip
	fanCount := 0
	for _, d := range dirs {
		name := ReadFile(filepath.Join(d, "name"))
		c := SensorChip{ID: filepath.Base(d), Name: name}
		c.Title = chipTitles[name]
		if c.Title == "" {
			if strings.HasPrefix(name, "iwlwifi") {
				c.Title = "Wi-Fi adapter"
			} else if strings.HasPrefix(name, "BAT") {
				c.Title = "Battery"
			} else if strings.HasPrefix(name, "nvme") {
				c.Title = "NVMe SSD"
			} else if strings.HasPrefix(name, "it87") || strings.HasPrefix(name, "nct") || strings.HasPrefix(name, "f71") {
				c.Title = "Motherboard (" + name + ")"
			} else {
				c.Title = name
			}
		}
		entries, _ := os.ReadDir(d)
		var tempIdx, fanIdx, pwmIdx []int
		for _, e := range entries {
			n := e.Name()
			switch {
			case strings.HasPrefix(n, "temp") && strings.HasSuffix(n, "_input"):
				tempIdx = append(tempIdx, idx(n, "temp", "_input"))
			case strings.HasPrefix(n, "fan") && strings.HasSuffix(n, "_input"):
				fanIdx = append(fanIdx, idx(n, "fan", "_input"))
			case strings.HasPrefix(n, "pwm") && !strings.Contains(n, "_"):
				pwmIdx = append(pwmIdx, idx(n, "pwm", ""))
			}
		}
		sort.Ints(tempIdx)
		sort.Ints(fanIdx)
		sort.Ints(pwmIdx)
		for _, i := range tempIdx {
			base := filepath.Join(d, fmt.Sprintf("temp%d", i))
			v, ok := ReadInt(base + "_input")
			if !ok {
				continue
			}
			t := TempSensor{Celsius: float64(v) / 1000}
			t.Label = ReadFile(base + "_label")
			if t.Label == "" {
				if len(tempIdx) == 1 {
					t.Label = "Temperature"
				} else {
					t.Label = fmt.Sprintf("Sensor %d", i)
				}
			}
			t.Label = prettyTempLabel(t.Label)
			if h, ok := ReadInt(base + "_max"); ok && h > 0 && h < 200000 {
				t.High = float64(h) / 1000
			}
			if h, ok := ReadInt(base + "_crit"); ok && h > 0 && h < 200000 {
				t.Critical = float64(h) / 1000
			}
			if t.Celsius < -40 || t.Celsius > 150 {
				continue // disconnected probe
			}
			c.Temps = append(c.Temps, t)
		}
		seen := map[int]bool{}
		for _, i := range fanIdx {
			f := fanAt(d, i, name)
			seen[i] = true
			fanCount++
			if f.Label == "" {
				f.Label = fmt.Sprintf("Fan %d", fanCount)
			}
			c.Fans = append(c.Fans, f)
		}
		// PWM channels without a tachometer are still controllable.
		for _, i := range pwmIdx {
			if seen[i] {
				continue
			}
			f := fanAt(d, i, name)
			fanCount++
			f.Label = fmt.Sprintf("Fan %d", fanCount)
			c.Fans = append(c.Fans, f)
		}
		if len(c.Temps) == 0 && len(c.Fans) == 0 {
			continue
		}
		if strings.HasPrefix(name, "BAT") || strings.HasPrefix(name, "ucsi") || strings.HasPrefix(name, "ADP") || strings.HasPrefix(name, "AC") {
			if len(c.Fans) == 0 {
				continue
			}
		}
		chips = append(chips, c)
	}
	return mergeChips(chips)
}

// acpi_fan exposes one chip per fan; fold those together so the UI shows a
// single "System fan" group. Distinct devices with the same title (two
// NVMe drives) are numbered instead.
func mergeChips(chips []SensorChip) []SensorChip {
	var out []SensorChip
	merged := map[string]int{}
	counts := map[string]int{}
	for _, c := range chips {
		counts[c.Title]++
	}
	numbered := map[string]int{}
	for _, c := range chips {
		if c.Name == "acpi_fan" || strings.HasPrefix(c.Name, "iwlwifi") {
			if i, ok := merged[c.Title]; ok {
				out[i].Temps = append(out[i].Temps, c.Temps...)
				out[i].Fans = append(out[i].Fans, c.Fans...)
				continue
			}
			merged[c.Title] = len(out)
			out = append(out, c)
			continue
		}
		if counts[c.Title] > 1 {
			numbered[c.Title]++
			c.Title = fmt.Sprintf("%s %d", c.Title, numbered[c.Title])
		}
		out = append(out, c)
	}
	return out
}

func fanAt(dir string, i int, chip string) Fan {
	f := Fan{Chip: chip}
	if v, ok := ReadInt(filepath.Join(dir, fmt.Sprintf("fan%d_input", i))); ok {
		f.RPM = int(v)
		f.FanPresent = true
	}
	f.Label = ReadFile(filepath.Join(dir, fmt.Sprintf("fan%d_label", i)))
	pwm := filepath.Join(dir, fmt.Sprintf("pwm%d", i))
	if v, ok := ReadInt(pwm); ok {
		f.PWMPath = pwm
		f.PWM = int(v)
		f.Writable = true
		if e, ok := ReadInt(pwm + "_enable"); ok {
			f.HasEnable = true
			f.Manual = e == 1
			f.AutoMode = "2"
			if e != 1 && e != 0 {
				f.AutoMode = strconv.FormatInt(e, 10)
			}
		}
	}
	return f
}

func idx(name, prefix, suffix string) int {
	s := strings.TrimSuffix(strings.TrimPrefix(name, prefix), suffix)
	n, _ := strconv.Atoi(s)
	return n
}

func prettyTempLabel(l string) string {
	switch {
	case l == "Package id 0":
		return "Package"
	case strings.HasPrefix(l, "Core "):
		return l
	case l == "Tctl":
		return "Package"
	case l == "Tdie":
		return "Die"
	case l == "Composite":
		return "Composite"
	case l == "edge":
		return "Edge"
	case l == "junction":
		return "Hotspot"
	case l == "mem":
		return "Memory"
	}
	return l
}

func natLess(a, b string) bool {
	ai, bi := trailingInt(a), trailingInt(b)
	if ai >= 0 && bi >= 0 && strings.TrimRight(a, "0123456789") == strings.TrimRight(b, "0123456789") {
		return ai < bi
	}
	return a < b
}

func trailingInt(s string) int {
	j := len(s)
	for j > 0 && s[j-1] >= '0' && s[j-1] <= '9' {
		j--
	}
	if j == len(s) {
		return -1
	}
	n, _ := strconv.Atoi(s[j:])
	return n
}

// SetFanSpeed switches a PWM channel to manual mode and applies a duty
// cycle in percent.
func SetFanSpeed(f Fan, percent int) error {
	if f.PWMPath == "" {
		return fmt.Errorf("this fan cannot be controlled")
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	v := percent * 255 / 100
	script := ""
	if f.HasEnable {
		script += fmt.Sprintf("echo 1 > %s_enable; ", Quote(f.PWMPath))
	}
	script += fmt.Sprintf("echo %d > %s", v, Quote(f.PWMPath))
	_, err := RunRoot(script)
	return err
}

// SetFanAuto hands a fan back to the firmware/driver.
func SetFanAuto(f Fan) error {
	if !f.HasEnable {
		return fmt.Errorf("this fan has no automatic mode")
	}
	mode := f.AutoMode
	if mode == "" {
		mode = "2"
	}
	_, err := RunRoot(fmt.Sprintf("echo %s > %s_enable || echo 0 > %s_enable", mode, Quote(f.PWMPath), Quote(f.PWMPath)))
	return err
}

// ThinkPad laptops expose fan levels through /proc/acpi/ibm/fan.
type ThinkpadFan struct {
	Available bool
	Level     string
	Speed     int
}

func ReadThinkpadFan() ThinkpadFan {
	s := ReadFile("/proc/acpi/ibm/fan")
	if s == "" {
		return ThinkpadFan{}
	}
	t := ThinkpadFan{Available: strings.Contains(s, "commands:")}
	for _, l := range strings.Split(s, "\n") {
		k, v, _ := strings.Cut(l, ":")
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "level":
			t.Level = v
		case "speed":
			t.Speed, _ = strconv.Atoi(v)
		}
	}
	return t
}

func SetThinkpadFan(level string) error {
	_, err := RunRoot("echo " + Quote("level "+level) + " > /proc/acpi/ibm/fan")
	return err
}

// NvidiaGPU reads temperature and fan speed from the proprietary driver.
type NvidiaGPU struct {
	Name    string
	Temp    int
	FanPct  int
	PowerW  float64
	UtilPct int
}

func ReadNvidia() []NvidiaGPU {
	if !Has("nvidia-smi") {
		return nil
	}
	out, err := Run("nvidia-smi", "--query-gpu=name,temperature.gpu,fan.speed,power.draw,utilization.gpu", "--format=csv,noheader,nounits")
	if err != nil {
		return nil
	}
	var gpus []NvidiaGPU
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(l, ",")
		if len(f) < 5 {
			continue
		}
		g := NvidiaGPU{Name: strings.TrimSpace(f[0])}
		g.Temp, _ = strconv.Atoi(strings.TrimSpace(f[1]))
		g.FanPct, _ = strconv.Atoi(strings.TrimSpace(f[2]))
		g.PowerW, _ = strconv.ParseFloat(strings.TrimSpace(f[3]), 64)
		g.UtilPct, _ = strconv.Atoi(strings.TrimSpace(f[4]))
		gpus = append(gpus, g)
	}
	return gpus
}
