package sys

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

// ---------------------------------------------------------------------------
// Screen resolution, refresh rate, scale and arrangement.
//
// There's no common API, so each compositor family has a backend:
//   GNOME (Mutter)   org.gnome.Mutter.DisplayConfig on the session bus
//   KDE Plasma       kscreen-doctor
//   wlroots (Sway, Hyprland, river, labwc...)  wlr-randr
//   X11 (Xfce, Cinnamon, MATE...)              xrandr
// Changes are always applied temporarily first; the UI asks the user to
// confirm and reverts after a timeout, so a bad mode can't strand them.
// ---------------------------------------------------------------------------

type ScreenMode struct {
	ID        string
	W, H      int
	Hz        float64
	Preferred bool
	Scales    []float64 // scales the compositor allows for this mode
}

type Screen struct {
	Connector string
	Title     string
	Builtin   bool
	Enabled   bool
	Modes     []ScreenMode
	Mode      string // current mode ID
	Scale     float64
	X, Y      int
	Primary   bool
	Transform uint32

	monID [4]string // Mutter's (connector, vendor, product, serial)
}

func (s Screen) CurrentMode() (ScreenMode, bool) {
	for _, m := range s.Modes {
		if m.ID == s.Mode {
			return m, true
		}
	}
	return ScreenMode{}, false
}

type DisplayBackend interface {
	Name() string
	Read() ([]Screen, error)
	// Apply sets the configuration. persist=false applies it for now only
	// (where the compositor distinguishes).
	Apply(screens []Screen, persist bool) error
	// CanScale reports whether non-1 scales are possible.
	CanScale() bool
	// Persistent reports whether changes survive logging out.
	Persistent() bool
	// LogicalLayout reports whether positions are in scaled pixels.
	LogicalLayout() bool
}

// DetectDisplayBackend picks the backend for the running session, or nil.
func DetectDisplayBackend() DisplayBackend {
	de := strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP"))
	wayland := os.Getenv("WAYLAND_DISPLAY") != ""
	if m := newMutter(); m != nil {
		return m
	}
	switch {
	case strings.Contains(de, "KDE") && Has("kscreen-doctor"):
		return kscreenBackend{}
	case wayland && Has("wlr-randr"):
		return wlrBackend{}
	case !wayland && os.Getenv("DISPLAY") != "" && Has("xrandr"):
		return xrandrBackend{}
	}
	return nil
}

// ArrangeLeftToRight places enabled screens side by side in the given
// order (connector names), top-aligned.
func ArrangeLeftToRight(screens []Screen, order []string, logical bool) {
	x := 0
	for _, name := range order {
		for i := range screens {
			s := &screens[i]
			if s.Connector != name || !s.Enabled {
				continue
			}
			s.X, s.Y = x, 0
			m, _ := s.CurrentMode()
			w := m.W
			if s.Transform%2 == 1 {
				w = m.H
			}
			if logical && s.Scale > 0 {
				w = int(math.Round(float64(w) / s.Scale))
			}
			x += w
		}
	}
}

// ScreenOrder returns enabled connectors sorted by their X position.
func ScreenOrder(screens []Screen) []string {
	var en []Screen
	for _, s := range screens {
		if s.Enabled {
			en = append(en, s)
		}
	}
	sort.SliceStable(en, func(i, j int) bool { return en[i].X < en[j].X })
	out := make([]string, len(en))
	for i, s := range en {
		out[i] = s.Connector
	}
	return out
}

func connectorTitle(c string, builtin bool) string {
	switch {
	case builtin:
		return "Built-in display"
	case strings.HasPrefix(c, "HDMI"):
		return "HDMI display"
	case strings.HasPrefix(c, "DP"):
		return "DisplayPort display"
	case strings.HasPrefix(c, "DVI"):
		return "DVI display"
	case strings.HasPrefix(c, "VGA"):
		return "VGA display"
	}
	return c
}

func isBuiltinConnector(c string) bool {
	return strings.HasPrefix(c, "eDP") || strings.HasPrefix(c, "LVDS") || strings.HasPrefix(c, "DSI")
}

// ---------------------------------------------------------------------------
// GNOME / Mutter
// ---------------------------------------------------------------------------

type mutterBackend struct {
	conn       *dbus.Conn
	layoutMode uint32
	scaleOK    bool
}

func newMutter() *mutterBackend {
	conn, err := dbus.SessionBus()
	if err != nil {
		return nil
	}
	var has bool
	if conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, "org.gnome.Mutter.DisplayConfig").Store(&has) != nil || !has {
		return nil
	}
	return &mutterBackend{conn: conn, layoutMode: 1}
}

func (m *mutterBackend) Name() string        { return "GNOME" }
func (m *mutterBackend) CanScale() bool      { return true }
func (m *mutterBackend) Persistent() bool    { return true }
func (m *mutterBackend) LogicalLayout() bool { return m.layoutMode == 1 }
func (m *mutterBackend) obj() dbus.BusObject {
	return m.conn.Object("org.gnome.Mutter.DisplayConfig", "/org/gnome/Mutter/DisplayConfig")
}

type mutterMonID struct{ Connector, Vendor, Product, Serial string }
type mutterMode struct {
	ID             string
	W, H           int32
	Refresh        float64
	PreferredScale float64
	Scales         []float64
	Props          map[string]dbus.Variant
}
type mutterMonitor struct {
	ID    mutterMonID
	Modes []mutterMode
	Props map[string]dbus.Variant
}
type mutterLogical struct {
	X, Y      int32
	Scale     float64
	Transform uint32
	Primary   bool
	Monitors  []mutterMonID
	Props     map[string]dbus.Variant
}

func (m *mutterBackend) state() (uint32, []mutterMonitor, []mutterLogical, map[string]dbus.Variant, error) {
	var serial uint32
	var mons []mutterMonitor
	var logical []mutterLogical
	var props map[string]dbus.Variant
	err := m.obj().Call("org.gnome.Mutter.DisplayConfig.GetCurrentState", 0).Store(&serial, &mons, &logical, &props)
	return serial, mons, logical, props, err
}

func (m *mutterBackend) Read() ([]Screen, error) {
	_, mons, logical, props, err := m.state()
	if err != nil {
		return nil, err
	}
	if v, ok := props["layout-mode"]; ok {
		if u, ok := v.Value().(uint32); ok {
			m.layoutMode = u
		}
	}
	var out []Screen
	for _, mon := range mons {
		s := Screen{Connector: mon.ID.Connector, monID: [4]string{mon.ID.Connector, mon.ID.Vendor, mon.ID.Product, mon.ID.Serial}}
		s.Builtin = vBool(mon.Props["is-builtin"])
		s.Title = connectorTitle(s.Connector, s.Builtin)
		if n := vString(mon.Props["display-name"]); n != "" && !s.Builtin {
			s.Title = n
		}
		for _, md := range mon.Modes {
			sm := ScreenMode{ID: md.ID, W: int(md.W), H: int(md.H), Hz: md.Refresh, Preferred: vBool(md.Props["is-preferred"]), Scales: md.Scales}
			s.Modes = append(s.Modes, sm)
			if vBool(md.Props["is-current"]) {
				s.Mode = md.ID
			}
		}
		for _, l := range logical {
			for _, id := range l.Monitors {
				if id.Connector == s.Connector {
					s.Enabled = true
					s.X, s.Y, s.Scale, s.Transform, s.Primary = int(l.X), int(l.Y), l.Scale, l.Transform, l.Primary
				}
			}
		}
		if s.Scale == 0 {
			s.Scale = 1
		}
		out = append(out, s)
	}
	return out, nil
}

func (m *mutterBackend) Apply(screens []Screen, persist bool) error {
	method := uint32(1) // temporary
	if persist {
		method = 2
	}
	return m.apply(screens, method)
}

// Verify asks Mutter whether a configuration would work without applying
// it (method 0).
func (m *mutterBackend) Verify(screens []Screen) error { return m.apply(screens, 0) }

// VerifyDisplayConfig checks a configuration where the backend can do so
// without applying it; other backends always say yes.
func VerifyDisplayConfig(b DisplayBackend, screens []Screen) error {
	if v, ok := b.(interface{ Verify([]Screen) error }); ok {
		return v.Verify(screens)
	}
	return nil
}

func (m *mutterBackend) apply(screens []Screen, method uint32) error {
	serial, _, _, _, err := m.state()
	if err != nil {
		return err
	}
	type monArg struct {
		Connector string
		ModeID    string
		Props     map[string]dbus.Variant
	}
	type logicalArg struct {
		X, Y      int32
		Scale     float64
		Transform uint32
		Primary   bool
		Monitors  []monArg
	}
	var args []logicalArg
	hasPrimary := false
	for _, s := range screens {
		if s.Enabled && s.Primary {
			hasPrimary = true
		}
	}
	for _, s := range screens {
		if !s.Enabled {
			continue
		}
		primary := s.Primary
		if !hasPrimary {
			primary, hasPrimary = true, true
		}
		args = append(args, logicalArg{X: int32(s.X), Y: int32(s.Y), Scale: s.Scale, Transform: s.Transform, Primary: primary,
			Monitors: []monArg{{Connector: s.Connector, ModeID: s.Mode, Props: map[string]dbus.Variant{}}}})
	}
	if len(args) == 0 {
		return errors.New("at least one screen must stay on")
	}
	props := map[string]dbus.Variant{}
	return dbusErr(m.obj().Call("org.gnome.Mutter.DisplayConfig.ApplyMonitorsConfig", 0, serial, method, args, props).Err)
}

// ---------------------------------------------------------------------------
// KDE Plasma (kscreen-doctor)
// ---------------------------------------------------------------------------

type kscreenBackend struct{}

func (kscreenBackend) Name() string        { return "KDE Plasma" }
func (kscreenBackend) CanScale() bool      { return true }
func (kscreenBackend) Persistent() bool    { return true }
func (kscreenBackend) LogicalLayout() bool { return true }

func (kscreenBackend) Read() ([]Screen, error) {
	out, err := Run("kscreen-doctor", "-j")
	if err != nil {
		return nil, err
	}
	return parseKscreen(out)
}

func parseKscreen(out string) ([]Screen, error) {
	var doc struct {
		Outputs []struct {
			Name          string `json:"name"`
			Enabled       bool   `json:"enabled"`
			Connected     bool   `json:"connected"`
			Priority      int    `json:"priority"`
			Primary       bool   `json:"primary"`
			CurrentModeID string `json:"currentModeId"`
			Scale         float64
			Rotation      int `json:"rotation"`
			Pos           struct{ X, Y int }
			Type          int `json:"type"`
			Modes         []struct {
				ID          string  `json:"id"`
				RefreshRate float64 `json:"refreshRate"`
				Size        struct {
					Width  int `json:"width"`
					Height int `json:"height"`
				} `json:"size"`
			} `json:"modes"`
			PreferredModes []string `json:"preferredModes"`
		} `json:"outputs"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		return nil, err
	}
	var res []Screen
	for _, o := range doc.Outputs {
		if !o.Connected {
			continue
		}
		s := Screen{Connector: o.Name, Enabled: o.Enabled, Mode: o.CurrentModeID, Scale: o.Scale, X: o.Pos.X, Y: o.Pos.Y,
			Primary: o.Priority == 1 || o.Primary, Builtin: isBuiltinConnector(o.Name)}
		if s.Scale == 0 {
			s.Scale = 1
		}
		s.Title = connectorTitle(s.Connector, s.Builtin)
		pref := map[string]bool{}
		for _, p := range o.PreferredModes {
			pref[p] = true
		}
		for _, md := range o.Modes {
			s.Modes = append(s.Modes, ScreenMode{ID: md.ID, W: md.Size.Width, H: md.Size.Height, Hz: md.RefreshRate, Preferred: pref[md.ID],
				Scales: []float64{1, 1.25, 1.5, 1.75, 2, 2.5, 3}})
		}
		res = append(res, s)
	}
	return res, nil
}

func (kscreenBackend) Apply(screens []Screen, _ bool) error {
	return runDisplayArgs("kscreen-doctor", kscreenArgs(screens))
}

func kscreenArgs(screens []Screen) []string {
	var args []string
	for _, s := range screens {
		o := "output." + s.Connector + "."
		if !s.Enabled {
			args = append(args, o+"disable")
			continue
		}
		args = append(args, o+"enable", o+"mode."+s.Mode, o+"scale."+trimFloat(s.Scale),
			fmt.Sprintf("%sposition.%d,%d", o, s.X, s.Y))
		if s.Primary {
			args = append(args, o+"priority.1")
		}
	}
	return args
}

// ---------------------------------------------------------------------------
// wlroots compositors (wlr-randr)
// ---------------------------------------------------------------------------

type wlrBackend struct{}

func (wlrBackend) Name() string        { return "wlroots" }
func (wlrBackend) CanScale() bool      { return true }
func (wlrBackend) Persistent() bool    { return false }
func (wlrBackend) LogicalLayout() bool { return true }

func (wlrBackend) Read() ([]Screen, error) {
	out, err := Run("wlr-randr", "--json")
	if err != nil {
		return nil, err
	}
	return parseWlrRandr(out)
}

func parseWlrRandr(out string) ([]Screen, error) {
	var doc []struct {
		Name     string `json:"name"`
		Enabled  bool   `json:"enabled"`
		Make     string `json:"make"`
		Model    string `json:"model"`
		Position struct{ X, Y int }
		Scale    float64 `json:"scale"`
		Modes    []struct {
			Width     int     `json:"width"`
			Height    int     `json:"height"`
			Refresh   float64 `json:"refresh"`
			Preferred bool    `json:"preferred"`
			Current   bool    `json:"current"`
		} `json:"modes"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		return nil, err
	}
	var res []Screen
	for _, o := range doc {
		s := Screen{Connector: o.Name, Enabled: o.Enabled, Scale: o.Scale, X: o.Position.X, Y: o.Position.Y, Builtin: isBuiltinConnector(o.Name)}
		if s.Scale == 0 {
			s.Scale = 1
		}
		s.Title = connectorTitle(o.Name, s.Builtin)
		if !s.Builtin && strings.TrimSpace(o.Make+" "+o.Model) != "" {
			s.Title = strings.TrimSpace(o.Make + " " + o.Model)
		}
		for _, md := range o.Modes {
			id := fmt.Sprintf("%dx%d@%.3f", md.Width, md.Height, md.Refresh)
			s.Modes = append(s.Modes, ScreenMode{ID: id, W: md.Width, H: md.Height, Hz: md.Refresh, Preferred: md.Preferred,
				Scales: []float64{1, 1.25, 1.5, 1.75, 2, 2.5, 3}})
			if md.Current {
				s.Mode = id
			}
		}
		res = append(res, s)
	}
	return res, nil
}

func (wlrBackend) Apply(screens []Screen, _ bool) error {
	var args []string
	for _, s := range screens {
		args = append(args, "--output", s.Connector)
		if !s.Enabled {
			args = append(args, "--off")
			continue
		}
		m, _ := s.CurrentMode()
		args = append(args, "--on", "--mode", fmt.Sprintf("%dx%d@%.3fHz", m.W, m.H, m.Hz),
			"--pos", fmt.Sprintf("%d,%d", s.X, s.Y), "--scale", trimFloat(s.Scale))
	}
	return runDisplayArgs("wlr-randr", args)
}

// ---------------------------------------------------------------------------
// X11 (xrandr)
// ---------------------------------------------------------------------------

type xrandrBackend struct{}

func (xrandrBackend) Name() string        { return "X11" }
func (xrandrBackend) CanScale() bool      { return false }
func (xrandrBackend) Persistent() bool    { return false }
func (xrandrBackend) LogicalLayout() bool { return false }

func (xrandrBackend) Read() ([]Screen, error) {
	out, err := Run("xrandr", "--query")
	if err != nil {
		return nil, err
	}
	return parseXrandr(out), nil
}

var xrGeom = regexp.MustCompile(`(\d+)x(\d+)\+(\d+)\+(\d+)`)

func parseXrandr(out string) []Screen {
	var res []Screen
	var cur *Screen
	flush := func() {
		if cur != nil {
			res = append(res, *cur)
		}
		cur = nil
	}
	for _, l := range strings.Split(out, "\n") {
		if l == "" {
			continue
		}
		if l[0] != ' ' && l[0] != '\t' {
			flush()
			f := strings.Fields(l)
			if len(f) < 2 || f[1] != "connected" {
				continue
			}
			cur = &Screen{Connector: f[0], Scale: 1, Builtin: isBuiltinConnector(f[0]), Primary: strings.Contains(l, " primary ")}
			cur.Title = connectorTitle(cur.Connector, cur.Builtin)
			if m := xrGeom.FindStringSubmatch(l); m != nil {
				cur.Enabled = true
				cur.X, _ = strconv.Atoi(m[3])
				cur.Y, _ = strconv.Atoi(m[4])
			}
			continue
		}
		if cur == nil {
			continue
		}
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		var w, h int
		if _, err := fmt.Sscanf(f[0], "%dx%d", &w, &h); err != nil {
			continue
		}
		for _, r := range f[1:] {
			current, pref := strings.Contains(r, "*"), strings.Contains(r, "+")
			// xrandr sometimes prints the markers as separate words ("60.00 +").
			if strings.Trim(r, "*+") == "" && len(cur.Modes) > 0 {
				last := &cur.Modes[len(cur.Modes)-1]
				last.Preferred = last.Preferred || pref
				if current {
					cur.Mode = last.ID
				}
				continue
			}
			hz, err := strconv.ParseFloat(strings.Trim(r, "*+"), 64)
			if err != nil {
				continue
			}
			id := fmt.Sprintf("%dx%d@%.2f", w, h, hz)
			cur.Modes = append(cur.Modes, ScreenMode{ID: id, W: w, H: h, Hz: hz, Preferred: pref, Scales: []float64{1}})
			if current {
				cur.Mode = id
			}
		}
	}
	flush()
	return res
}

func (xrandrBackend) Apply(screens []Screen, _ bool) error {
	var args []string
	for _, s := range screens {
		args = append(args, "--output", s.Connector)
		if !s.Enabled {
			args = append(args, "--off")
			continue
		}
		m, _ := s.CurrentMode()
		args = append(args, "--mode", fmt.Sprintf("%dx%d", m.W, m.H), "--rate", fmt.Sprintf("%.2f", m.Hz),
			"--pos", fmt.Sprintf("%dx%d", s.X, s.Y))
		if s.Primary {
			args = append(args, "--primary")
		}
	}
	return runDisplayArgs("xrandr", args)
}

func runDisplayArgs(tool string, args []string) error {
	for _, a := range args {
		if strings.ContainsAny(a, "\n\x00") {
			return errors.New("invalid display setting")
		}
	}
	_, err := Run(tool, args...)
	return err
}

func trimFloat(f float64) string {
	return strconv.FormatFloat(math.Round(f*1000)/1000, 'f', -1, 64)
}
