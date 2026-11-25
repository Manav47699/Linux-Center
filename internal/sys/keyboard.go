package sys

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// ---------------------------------------------------------------------------
// Keyboard layouts and input methods
//
// Each desktop keeps its own list of layouts:
//   GNOME family  org.gnome.desktop.input-sources sources  [('xkb','us'),('ibus','mozc-jp')]
//   Cinnamon/MATE org.gnome.libgnomekbd.keyboard layouts   ['us', 'de\tnodeadkeys']
//   KDE Plasma    kxkbrc [Layout] LayoutList / VariantList
//   Xfce          xfconf keyboard-layout /Default/XkbLayout
// The login screen and text consoles use the system layout (localectl).
// ---------------------------------------------------------------------------

// InputSource is one layout ("xkb", "de+nodeadkeys") or input method
// ("ibus", "mozc-jp").
type InputSource struct {
	Type string
	ID   string
}

type XKBLayout struct {
	ID    string // "de" or "de+nodeadkeys"
	Title string // "German (no dead keys)"
}

var (
	xkbOnce    sync.Once
	xkbList    []XKBLayout
	xkbByID    map[string]string
	validXKBID = regexp.MustCompile(`^[A-Za-z0-9_-]+(\+[A-Za-z0-9_-]+)?$`)
)

// XKBLayouts lists every layout and variant the system knows about.
func XKBLayouts() []XKBLayout {
	xkbOnce.Do(func() {
		for _, p := range []string{"/usr/share/X11/xkb/rules/evdev.xml", "/usr/share/X11/xkb/rules/base.xml"} {
			if f, err := os.Open(p); err == nil {
				xkbList = parseXKBRules(f)
				f.Close()
				if len(xkbList) > 0 {
					break
				}
			}
		}
		xkbByID = map[string]string{}
		for _, l := range xkbList {
			xkbByID[l.ID] = l.Title
		}
	})
	return xkbList
}

func parseXKBRules(r interface{ Read([]byte) (int, error) }) []XKBLayout {
	type configItem struct {
		Name        string `xml:"name"`
		Description string `xml:"description"`
	}
	var doc struct {
		Layouts []struct {
			Config   configItem `xml:"configItem"`
			Variants []struct {
				Config configItem `xml:"configItem"`
			} `xml:"variantList>variant"`
		} `xml:"layoutList>layout"`
	}
	if xml.NewDecoder(r).Decode(&doc) != nil {
		return nil
	}
	var out []XKBLayout
	for _, l := range doc.Layouts {
		out = append(out, XKBLayout{ID: l.Config.Name, Title: l.Config.Description})
		for _, v := range l.Variants {
			out = append(out, XKBLayout{ID: l.Config.Name + "+" + v.Config.Name, Title: v.Config.Description})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out
}

// SourceTitle gives a readable name for a source.
func SourceTitle(s InputSource) string {
	if s.Type == "xkb" {
		XKBLayouts()
		if t := xkbByID[s.ID]; t != "" {
			return t
		}
		return s.ID
	}
	return s.ID + " (input method)"
}

type kbBackend int

const (
	kbNone kbBackend = iota
	kbGNOME
	kbGnomeKbd // Cinnamon, MATE
	kbKDE
	kbXfce
)

func keyboardBackend() kbBackend {
	de := strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP"))
	switch {
	case strings.Contains(de, "KDE") && (Has("kwriteconfig6") || Has("kwriteconfig5")):
		return kbKDE
	case strings.Contains(de, "XFCE") && Has("xfconf-query"):
		return kbXfce
	case (strings.Contains(de, "CINNAMON") || strings.Contains(de, "MATE")) && KeyExists("org.gnome.libgnomekbd.keyboard", "layouts"):
		return kbGnomeKbd
	case KeyExists("org.gnome.desktop.input-sources", "sources"):
		return kbGNOME
	}
	return kbNone
}

// KeyboardLayoutsSupported reports whether this desktop's layout list can
// be edited here.
func KeyboardLayoutsSupported() bool { return keyboardBackend() != kbNone }

var gvSourceRe = regexp.MustCompile(`\('([^']*)',\s*'([^']*)'\)`)

func parseGnomeSources(v string) []InputSource {
	var out []InputSource
	for _, m := range gvSourceRe.FindAllStringSubmatch(v, -1) {
		out = append(out, InputSource{Type: m[1], ID: m[2]})
	}
	return out
}

func formatGnomeSources(s []InputSource) string {
	parts := make([]string, len(s))
	for i, x := range s {
		parts[i] = fmt.Sprintf("('%s', '%s')", x.Type, x.ID)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

var gvStringRe = regexp.MustCompile(`'((?:[^'\\]|\\.)*)'`)

// joinLayoutVariant turns "us,de" + ",nodeadkeys" into [us de+nodeadkeys].
func joinLayoutVariant(layouts, variants string) []InputSource {
	ls, vs := strings.Split(layouts, ","), strings.Split(variants, ",")
	var out []InputSource
	for i, l := range ls {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		id := l
		if i < len(vs) && strings.TrimSpace(vs[i]) != "" {
			id += "+" + strings.TrimSpace(vs[i])
		}
		out = append(out, InputSource{Type: "xkb", ID: id})
	}
	return out
}

func splitLayoutVariant(s []InputSource) (layouts, variants string) {
	var ls, vs []string
	for _, x := range s {
		if x.Type != "xkb" {
			continue
		}
		l, v, _ := strings.Cut(x.ID, "+")
		ls, vs = append(ls, l), append(vs, v)
	}
	return strings.Join(ls, ","), strings.Join(vs, ",")
}

func kdeConfigTools() (read, write string) {
	if Has("kwriteconfig6") {
		return "kreadconfig6", "kwriteconfig6"
	}
	return "kreadconfig5", "kwriteconfig5"
}

// InputSources returns the current layouts in order (the first is the
// default).
func InputSources() []InputSource {
	switch keyboardBackend() {
	case kbGNOME:
		return parseGnomeSources(GGet("org.gnome.desktop.input-sources", "sources"))
	case kbGnomeKbd:
		var out []InputSource
		for _, m := range gvStringRe.FindAllStringSubmatch(GGet("org.gnome.libgnomekbd.keyboard", "layouts"), -1) {
			id := strings.ReplaceAll(m[1], `\t`, "+")
			out = append(out, InputSource{Type: "xkb", ID: id})
		}
		if len(out) == 0 {
			// An empty list means "use the system layout".
			return systemSources()
		}
		return out
	case kbKDE:
		r, _ := kdeConfigTools()
		l, _ := Run(r, "--file", "kxkbrc", "--group", "Layout", "--key", "LayoutList")
		v, _ := Run(r, "--file", "kxkbrc", "--group", "Layout", "--key", "VariantList")
		if l == "" {
			return systemSources()
		}
		return joinLayoutVariant(l, v)
	case kbXfce:
		l, _ := Run("xfconf-query", "-c", "keyboard-layout", "-p", "/Default/XkbLayout")
		v, _ := Run("xfconf-query", "-c", "keyboard-layout", "-p", "/Default/XkbVariant")
		if l == "" {
			return systemSources()
		}
		return joinLayoutVariant(l, v)
	}
	return nil
}

func SetInputSources(s []InputSource) error {
	if len(s) == 0 {
		return errors.New("keep at least one keyboard layout")
	}
	for _, x := range s {
		if x.Type == "xkb" && !validXKBID.MatchString(x.ID) || strings.ContainsAny(x.ID+x.Type, "'\"\\") {
			return errors.New("invalid layout name")
		}
	}
	switch keyboardBackend() {
	case kbGNOME:
		return GSet("org.gnome.desktop.input-sources", "sources", formatGnomeSources(s))
	case kbGnomeKbd:
		parts := make([]string, 0, len(s))
		for _, x := range s {
			if x.Type == "xkb" {
				parts = append(parts, "'"+strings.Replace(x.ID, "+", `\t`, 1)+"'")
			}
		}
		return GSet("org.gnome.libgnomekbd.keyboard", "layouts", "["+strings.Join(parts, ", ")+"]")
	case kbKDE:
		_, w := kdeConfigTools()
		l, v := splitLayoutVariant(s)
		for _, kv := range [][2]string{{"Use", "true"}, {"LayoutList", l}, {"VariantList", v}} {
			if _, err := Run(w, "--file", "kxkbrc", "--group", "Layout", "--key", kv[0], kv[1]); err != nil {
				return err
			}
		}
		// Ask Plasma's keyboard module to reload kxkbrc.
		if Has("dbus-send") {
			Run("dbus-send", "--session", "--type=signal", "/Layouts", "org.kde.keyboard.reloadConfig")
		}
		return nil
	case kbXfce:
		l, v := splitLayoutVariant(s)
		Run("xfconf-query", "-c", "keyboard-layout", "-p", "/Default/XkbDisable", "-n", "-t", "bool", "-s", "false")
		if _, err := Run("xfconf-query", "-c", "keyboard-layout", "-p", "/Default/XkbLayout", "-n", "-t", "string", "-s", l); err != nil {
			return err
		}
		_, err := Run("xfconf-query", "-c", "keyboard-layout", "-p", "/Default/XkbVariant", "-n", "-t", "string", "-s", v)
		return err
	}
	return errors.New("this desktop's keyboard layouts can't be changed here")
}

// SwitchShortcut returns how to switch layouts, for display.
func SwitchShortcut() string {
	if keyboardBackend() != kbGNOME {
		return ""
	}
	m := gvStringRe.FindStringSubmatch(GGet("org.gnome.desktop.wm.keybindings", "switch-input-source"))
	if m == nil {
		return ""
	}
	s := strings.NewReplacer("<Super>", "Super+", "<Shift>", "Shift+", "<Control>", "Ctrl+", "<Primary>", "Ctrl+", "<Alt>", "Alt+").Replace(m[1])
	if s == "Super+space" {
		s = "Super+Space"
	}
	return s
}

// ---------------------------------------------------------------------------
// System (login screen and console) layout
// ---------------------------------------------------------------------------

func systemSources() []InputSource {
	l, v := SystemLayout()
	if l == "" {
		return nil
	}
	return joinLayoutVariant(l, v)
}

// SystemLayout reads the X11 layout from localectl.
func SystemLayout() (layout, variant string) {
	layout, variant, _ = systemKeymap()
	return
}

func systemKeymap() (layout, variant, model string) {
	out, err := Run("localectl", "status")
	if err != nil {
		return
	}
	for _, l := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "X11 Layout":
			layout = strings.TrimSpace(v)
		case "X11 Variant":
			variant = strings.TrimSpace(v)
		case "X11 Model":
			model = strings.TrimSpace(v)
		}
	}
	return
}

// SetSystemLayout makes the given layouts the login-screen default.
// localectl asks polkit for permission itself.
func SetSystemLayout(s []InputSource) error {
	l, v := splitLayoutVariant(s)
	if l == "" {
		return errors.New("no keyboard layout to use")
	}
	_, _, model := systemKeymap()
	if model == "" {
		model = "pc105"
	}
	args := []string{"set-x11-keymap", l, model}
	if strings.Trim(v, ",") != "" {
		args = append(args, v)
	}
	_, err := Run("localectl", args...)
	return err
}

// InputMethodHint tells CJK users what to install when no input method
// framework is present.
func InputMethodFramework() string {
	switch {
	case Has("fcitx5"):
		return "fcitx5"
	case Has("ibus-daemon") || Has("ibus"):
		return "ibus"
	}
	return ""
}
