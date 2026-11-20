package sys

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Audio talks to PipeWire through wpctl, falling back to pactl for
// PulseAudio-only systems.

type AudioDevice struct {
	ID      string // wpctl node id or pactl sink name
	Name    string
	Default bool
}

type AudioState struct {
	Available bool
	Volume    float64 // 0..1.5
	Muted     bool
	MicVolume float64
	MicMuted  bool
	Outputs   []AudioDevice
	Inputs    []AudioDevice
	Backend   string
}

func audioBackend() string {
	switch {
	case Has("wpctl"):
		return "wpctl"
	case Has("pactl"):
		return "pactl"
	}
	return ""
}

func ReadAudio() AudioState {
	s := AudioState{Backend: audioBackend()}
	switch s.Backend {
	case "wpctl":
		s.Available = true
		s.Volume, s.Muted = wpVolume("@DEFAULT_AUDIO_SINK@")
		s.MicVolume, s.MicMuted = wpVolume("@DEFAULT_AUDIO_SOURCE@")
		s.Outputs, s.Inputs = wpDevices()
	case "pactl":
		s.Available = true
		s.Volume, s.Muted = paVolume("sink", "@DEFAULT_SINK@")
		s.MicVolume, s.MicMuted = paVolume("source", "@DEFAULT_SOURCE@")
		s.Outputs = paDevices("sinks")
		s.Inputs = paDevices("sources")
	}
	return s
}

func wpVolume(target string) (float64, bool) {
	out, err := Run("wpctl", "get-volume", target)
	if err != nil {
		return 0, false
	}
	// "Volume: 0.40 [MUTED]"
	f := strings.Fields(out)
	if len(f) < 2 {
		return 0, false
	}
	v, _ := strconv.ParseFloat(f[1], 64)
	return v, strings.Contains(out, "MUTED")
}

var wpLine = regexp.MustCompile(`^\s*(\*)?\s*(\d+)\.\s+(.+?)(\s+\[vol:.*\])?\s*$`)

func wpDevices() (outputs, inputs []AudioDevice) {
	out, err := Run("wpctl", "status")
	if err != nil {
		return
	}
	section := ""
	inAudio := false
	for _, raw := range strings.Split(out, "\n") {
		line := strings.Map(func(r rune) rune {
			if r == '│' || r == '├' || r == '└' || r == '─' {
				return ' '
			}
			return r
		}, raw)
		trim := strings.TrimSpace(line)
		switch {
		case trim == "Audio":
			inAudio = true
			continue
		case trim == "Video" || trim == "Settings":
			inAudio = false
			continue
		}
		if !inAudio {
			continue
		}
		if strings.HasSuffix(trim, ":") {
			section = strings.TrimSuffix(trim, ":")
			continue
		}
		if section != "Sinks" && section != "Sources" {
			continue
		}
		m := wpLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		d := AudioDevice{ID: m[2], Name: cleanAudioName(m[3]), Default: m[1] == "*"}
		if section == "Sinks" {
			outputs = append(outputs, d)
		} else {
			inputs = append(inputs, d)
		}
	}
	return
}

// cleanAudioName removes the sound-card prefix that ALSA repeats on every
// device ("Raptor Lake-P/U/H cAVS Speaker + Headphones" -> "Speaker + Headphones").
func cleanAudioName(n string) string {
	for _, sep := range []string{" cAVS ", " HD Audio Controller ", " Audio Controller "} {
		if i := strings.Index(n, sep); i > 0 {
			return strings.TrimSpace(n[i+len(sep):])
		}
	}
	return n
}

func paVolume(kind, target string) (float64, bool) {
	out, err := Run("pactl", "get-"+kind+"-volume", target)
	if err != nil {
		return 0, false
	}
	v := 0.0
	if i := strings.Index(out, "%"); i > 0 {
		j := i
		for j > 0 && out[j-1] >= '0' && out[j-1] <= '9' {
			j--
		}
		p, _ := strconv.Atoi(out[j:i])
		v = float64(p) / 100
	}
	m, _ := Run("pactl", "get-"+kind+"-mute", target)
	return v, strings.Contains(m, "yes")
}

func paDevices(kind string) []AudioDevice {
	def := ""
	if kind == "sinks" {
		def, _ = Run("pactl", "get-default-sink")
	} else {
		def, _ = Run("pactl", "get-default-source")
	}
	out, err := Run("pactl", "list", kind)
	if err != nil {
		return nil
	}
	var devs []AudioDevice
	var cur *AudioDevice
	for _, l := range strings.Split(out, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "Name: "):
			devs = append(devs, AudioDevice{ID: strings.TrimPrefix(t, "Name: ")})
			cur = &devs[len(devs)-1]
			cur.Default = cur.ID == def
		case strings.HasPrefix(t, "Description: ") && cur != nil:
			cur.Name = strings.TrimPrefix(t, "Description: ")
		}
	}
	// Monitor sources are loopbacks of outputs; not something to pick.
	var outDevs []AudioDevice
	for _, d := range devs {
		if !strings.HasSuffix(d.ID, ".monitor") {
			outDevs = append(outDevs, d)
		}
	}
	return outDevs
}

func SetVolume(input bool, v float64) error {
	if v < 0 {
		v = 0
	}
	switch audioBackend() {
	case "wpctl":
		t := "@DEFAULT_AUDIO_SINK@"
		if input {
			t = "@DEFAULT_AUDIO_SOURCE@"
		}
		_, err := Run("wpctl", "set-volume", "-l", "1.5", t, fmt.Sprintf("%.2f", v))
		return err
	case "pactl":
		kind, t := "sink", "@DEFAULT_SINK@"
		if input {
			kind, t = "source", "@DEFAULT_SOURCE@"
		}
		_, err := Run("pactl", "set-"+kind+"-volume", t, fmt.Sprintf("%d%%", int(v*100)))
		return err
	}
	return errors.New("no audio system found")
}

func SetMuted(input bool, muted bool) error {
	val := "0"
	if muted {
		val = "1"
	}
	switch audioBackend() {
	case "wpctl":
		t := "@DEFAULT_AUDIO_SINK@"
		if input {
			t = "@DEFAULT_AUDIO_SOURCE@"
		}
		_, err := Run("wpctl", "set-mute", t, val)
		return err
	case "pactl":
		kind, t := "sink", "@DEFAULT_SINK@"
		if input {
			kind, t = "source", "@DEFAULT_SOURCE@"
		}
		_, err := Run("pactl", "set-"+kind+"-mute", t, val)
		return err
	}
	return errors.New("no audio system found")
}

func SetDefaultAudio(input bool, id string) error {
	switch audioBackend() {
	case "wpctl":
		_, err := Run("wpctl", "set-default", id)
		return err
	case "pactl":
		cmd := "set-default-sink"
		if input {
			cmd = "set-default-source"
		}
		_, err := Run("pactl", cmd, id)
		return err
	}
	return errors.New("no audio system found")
}
