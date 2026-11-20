package sys

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type DesktopEntry struct {
	ID               string // file name, e.g. org.gnome.Nautilus.desktop
	Path             string
	Name             string
	Comment          string
	Exec             string
	Icon             string
	NoDisplay        bool
	Hidden           bool
	Terminal         bool
	OnlyShowIn       string
	AutostartEnabled bool // X-GNOME-Autostart-enabled (defaults to true)
	FlatpakID        string
	SnapName         string
	MimeTypes        []string
}

func ParseDesktopFile(path string) (DesktopEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return DesktopEntry{}, err
	}
	defer f.Close()
	e := DesktopEntry{ID: filepath.Base(path), Path: path, AutostartEnabled: true}
	lang := userLang()
	inMain := false
	var localName, localComment string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	typ := ""
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			inMain = line == "[Desktop Entry]"
			continue
		}
		if !inMain {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "Type":
			typ = v
		case "Name":
			e.Name = v
		case "Comment":
			e.Comment = v
		case "Exec":
			e.Exec = v
		case "Icon":
			e.Icon = v
		case "NoDisplay":
			e.NoDisplay = v == "true"
		case "Hidden":
			e.Hidden = v == "true"
		case "Terminal":
			e.Terminal = v == "true"
		case "OnlyShowIn":
			e.OnlyShowIn = v
		case "X-GNOME-Autostart-enabled":
			e.AutostartEnabled = v != "false"
		case "X-Flatpak":
			e.FlatpakID = v
		case "X-SnapInstanceName":
			e.SnapName = v
		case "MimeType":
			for _, m := range strings.Split(v, ";") {
				if m != "" {
					e.MimeTypes = append(e.MimeTypes, m)
				}
			}
		default:
			if lang != "" {
				if k == "Name["+lang+"]" {
					localName = v
				} else if k == "Comment["+lang+"]" {
					localComment = v
				}
			}
		}
	}
	if typ != "" && typ != "Application" {
		return e, errors.New("not an application")
	}
	if localName != "" {
		e.Name = localName
	}
	if localComment != "" {
		e.Comment = localComment
	}
	if e.Name == "" {
		e.Name = strings.TrimSuffix(e.ID, ".desktop")
	}
	return e, nil
}

func userLang() string {
	l := os.Getenv("LANG")
	if i := strings.IndexAny(l, "_.@"); i > 0 {
		l = l[:i]
	}
	if l == "C" || l == "en" {
		return ""
	}
	return l
}

func dataDirs() []string {
	home, _ := os.UserHomeDir()
	dirs := []string{filepath.Join(home, ".local/share")}
	xdg := os.Getenv("XDG_DATA_DIRS")
	if xdg == "" {
		xdg = "/usr/local/share:/usr/share"
	}
	dirs = append(dirs, strings.Split(xdg, ":")...)
	dirs = append(dirs, filepath.Join(home, ".local/share/flatpak/exports/share"), "/var/lib/flatpak/exports/share", "/var/lib/snapd/desktop")
	seen := map[string]bool{}
	var out []string
	for _, d := range dirs {
		d = filepath.Clean(d)
		if d != "." && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

type AppSource string

const (
	SourceSystem   AppSource = "System package"
	SourceFlatpak  AppSource = "Flatpak"
	SourceSnap     AppSource = "Snap"
	SourceLocal    AppSource = "Local"
	SourceAppImage AppSource = "AppImage"
)

type App struct {
	DesktopEntry
	Source  AppSource
	Package string // package / flatpak id / snap name, resolved lazily
	Size    uint64
}

// InstalledApps lists launchable applications, de-duplicated by desktop ID
// (the first directory in XDG order wins, exactly like the desktop does).
func InstalledApps() []App {
	home, _ := os.UserHomeDir()
	seen := map[string]bool{}
	var apps []App
	for _, d := range dataDirs() {
		dir := filepath.Join(d, "applications")
		if d == "/var/lib/snapd/desktop" {
			dir = filepath.Join(d, "applications")
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range entries {
			if !strings.HasSuffix(f.Name(), ".desktop") || seen[f.Name()] {
				continue
			}
			seen[f.Name()] = true
			e, err := ParseDesktopFile(filepath.Join(dir, f.Name()))
			if err != nil || e.NoDisplay || e.Hidden || e.Exec == "" {
				continue
			}
			if e.OnlyShowIn != "" && !showInCurrentDesktop(e.OnlyShowIn) {
				continue
			}
			a := App{DesktopEntry: e}
			switch {
			case strings.Contains(dir, "flatpak") || e.FlatpakID != "":
				a.Source = SourceFlatpak
				a.Package = e.FlatpakID
				if a.Package == "" {
					a.Package = strings.TrimSuffix(e.ID, ".desktop")
				}
			case strings.HasPrefix(dir, "/var/lib/snapd") || e.SnapName != "":
				a.Source = SourceSnap
				a.Package = e.SnapName
				if a.Package == "" {
					a.Package = strings.SplitN(strings.TrimSuffix(e.ID, ".desktop"), "_", 2)[0]
				}
			case strings.Contains(strings.ToLower(e.Exec), ".appimage"):
				a.Source = SourceAppImage
			case strings.HasPrefix(dir, home):
				a.Source = SourceLocal
			default:
				a.Source = SourceSystem
			}
			apps = append(apps, a)
		}
	}
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps
}

func showInCurrentDesktop(only string) bool {
	cur := strings.Split(strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP")), ":")
	for _, o := range strings.Split(strings.ToUpper(only), ";") {
		for _, c := range cur {
			if o != "" && o == c {
				return true
			}
		}
	}
	return false
}

// ResolveApp fills in the owning package and installed size. It may take a
// moment, so the UI calls it when the user opens an app.
func ResolveApp(a App) App {
	switch a.Source {
	case SourceFlatpak:
		if out, err := Run("flatpak", "info", "--", a.Package); err == nil {
			for _, l := range strings.Split(out, "\n") {
				k, v, _ := strings.Cut(strings.TrimSpace(l), ":")
				if k == "Installed" {
					a.Size = parseHumanSize(strings.TrimSpace(v))
				}
			}
		}
	case SourceSnap:
		if m, _ := filepath.Glob("/var/lib/snapd/snaps/" + a.Package + "_*.snap"); len(m) > 0 {
			for _, p := range m {
				if st, err := os.Stat(p); err == nil {
					a.Size += uint64(st.Size())
				}
			}
		}
	case SourceSystem:
		a.Package = ownerPackage(a.Path)
		if a.Package != "" && Has("dpkg-query") {
			if out, err := Run("dpkg-query", "-W", "-f=${Installed-Size}", a.Package); err == nil {
				kb, _ := strconv.ParseUint(strings.TrimSpace(out), 10, 64)
				a.Size = kb * 1024
			}
		} else if a.Package != "" && Has("rpm") {
			if out, err := Run("rpm", "-q", "--qf", "%{SIZE}", a.Package); err == nil {
				a.Size, _ = strconv.ParseUint(strings.TrimSpace(out), 10, 64)
			}
		} else if a.Package != "" && Has("pacman") {
			if out, err := Run("pacman", "-Qi", a.Package); err == nil {
				for _, l := range strings.Split(out, "\n") {
					k, v, _ := strings.Cut(l, ":")
					if strings.TrimSpace(k) == "Installed Size" {
						a.Size = parseHumanSize(strings.TrimSpace(v))
					}
				}
			}
		}
	case SourceAppImage:
		if p := appImagePath(a.Exec); p != "" {
			if st, err := os.Stat(p); err == nil {
				a.Size = uint64(st.Size())
				a.Package = p
			}
		}
	}
	return a
}

func appImagePath(exec string) string {
	for _, f := range strings.Fields(exec) {
		f = strings.Trim(f, `"'`)
		if strings.HasSuffix(strings.ToLower(f), ".appimage") {
			return f
		}
	}
	return ""
}

func ownerPackage(path string) string {
	switch {
	case Has("dpkg-query"):
		out, err := Run("dpkg-query", "-S", "--", path)
		if err == nil {
			pkg, _, _ := strings.Cut(out, ":")
			return strings.TrimSpace(strings.Split(pkg, ",")[0])
		}
	case Has("rpm"):
		out, err := Run("rpm", "-qf", "--qf", "%{NAME}", path)
		if err == nil {
			return out
		}
	case Has("pacman"):
		out, err := Run("pacman", "-Qqo", path)
		if err == nil {
			return out
		}
	case Has("xbps-query"):
		// "pkgname-1.0_1: /usr/share/applications/x.desktop"
		out, err := Run("xbps-query", "-o", path)
		if err == nil {
			pkgver, _, _ := strings.Cut(out, ":")
			name, _ := splitPkgver(strings.TrimSpace(pkgver))
			return name
		}
	}
	return ""
}

func parseHumanSize(s string) uint64 {
	s = strings.ReplaceAll(s, " ", " ")
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(f[0], ",", "."), 64)
	if err != nil {
		return 0
	}
	unit := ""
	if len(f) > 1 {
		unit = strings.ToLower(f[1])
	}
	mult := 1.0
	switch {
	case strings.HasPrefix(unit, "k"):
		mult = 1e3
	case strings.HasPrefix(unit, "m"):
		mult = 1e6
	case strings.HasPrefix(unit, "g"):
		mult = 1e9
	}
	if strings.Contains(unit, "i") {
		mult = map[float64]float64{1e3: 1024, 1e6: 1 << 20, 1e9: 1 << 30, 1: 1}[mult]
	}
	return uint64(v * mult)
}

// UninstallPreview describes what removing an app will do, so the user is
// never surprised by a package manager taking half the desktop with it.
func UninstallPreview(a App) (string, error) {
	if a.Source != SourceSystem || a.Package == "" {
		return "", nil
	}
	if Has("apt-get") {
		out, err := Run("apt-get", "-s", "remove", "--", a.Package)
		if err != nil {
			return "", err
		}
		var removed []string
		for _, l := range strings.Split(out, "\n") {
			if f := strings.Fields(l); len(f) > 1 && f[0] == "Remv" {
				removed = append(removed, f[1])
			}
		}
		if len(removed) > 1 {
			return fmt.Sprintf("This will also remove %d package(s): %s", len(removed)-1, strings.Join(removed[1:min(len(removed), 12)], ", ")), nil
		}
	}
	return "", nil
}

func UninstallApp(a App) error {
	switch a.Source {
	case SourceFlatpak:
		_, err := RunTimeout(5*time.Minute, "flatpak", "uninstall", "-y", "--noninteractive", "--", a.Package)
		return err
	case SourceSnap:
		_, err := RunRoot("snap remove -- " + Quote(a.Package))
		return err
	case SourceAppImage:
		if a.Package != "" {
			os.Remove(a.Package)
		}
		return os.Remove(a.Path)
	case SourceLocal:
		return os.Remove(a.Path)
	case SourceSystem:
		if a.Package == "" {
			return errors.New("could not find the package that provides this app")
		}
		q := Quote(a.Package)
		var script string
		switch PackageManager() {
		case "apt-get":
			script = "DEBIAN_FRONTEND=noninteractive apt-get remove -y " + aptLock + "-- " + q
		case "dnf":
			script = "dnf remove -y -- " + q
		case "pacman":
			script = "pacman -R --noconfirm -- " + q
		case "zypper":
			script = "zypper -n remove -- " + q
		case "xbps-install":
			script = "xbps-remove -y -- " + q
		case "rpm-ostree":
			// Only layered packages can be removed; the base image stays.
			script = "rpm-ostree uninstall -- " + q
		}
		if script != "" {
			_, err := RunRoot(script)
			return err
		}
	}
	return errors.New("don't know how to uninstall this app")
}

// LaunchApp starts an application through its desktop file.
func LaunchApp(e DesktopEntry) error {
	if Has("gio") {
		if err := Start("gio", "launch", e.Path); err == nil {
			return nil
		}
	}
	if Has("gtk-launch") {
		return Start("gtk-launch", strings.TrimSuffix(e.ID, ".desktop"))
	}
	// Last resort: strip field codes and run Exec ourselves.
	var args []string
	for _, f := range strings.Fields(e.Exec) {
		if strings.HasPrefix(f, "%") {
			continue
		}
		args = append(args, strings.Trim(f, `"`))
	}
	if len(args) == 0 {
		return errors.New("nothing to run")
	}
	return Start(args[0], args[1:]...)
}

// ---------------------------------------------------------------------------
// Startup applications
// ---------------------------------------------------------------------------

type StartupItem struct {
	DesktopEntry
	Enabled  bool
	UserOnly bool // exists only in ~/.config/autostart (can be removed)
	System   bool // provided by the OS
}

func autostartDir() string {
	cfg, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		cfg = filepath.Join(home, ".config")
	}
	return filepath.Join(cfg, "autostart")
}

func StartupItems() []StartupItem {
	items := map[string]*StartupItem{}
	sysDirs := []string{"/etc/xdg/autostart"}
	if x := os.Getenv("XDG_CONFIG_DIRS"); x != "" {
		sysDirs = nil
		for _, d := range strings.Split(x, ":") {
			sysDirs = append(sysDirs, filepath.Join(d, "autostart"))
		}
	}
	for _, dir := range sysDirs {
		entries, _ := os.ReadDir(dir)
		for _, f := range entries {
			if !strings.HasSuffix(f.Name(), ".desktop") || items[f.Name()] != nil {
				continue
			}
			e, err := ParseDesktopFile(filepath.Join(dir, f.Name()))
			if err != nil {
				continue
			}
			if e.OnlyShowIn != "" && !showInCurrentDesktop(e.OnlyShowIn) {
				continue
			}
			items[f.Name()] = &StartupItem{DesktopEntry: e, System: true, Enabled: !e.Hidden && e.AutostartEnabled}
		}
	}
	entries, _ := os.ReadDir(autostartDir())
	for _, f := range entries {
		if !strings.HasSuffix(f.Name(), ".desktop") {
			continue
		}
		e, err := ParseDesktopFile(filepath.Join(autostartDir(), f.Name()))
		if err != nil {
			continue
		}
		it := items[f.Name()]
		if it == nil {
			it = &StartupItem{UserOnly: true}
			items[f.Name()] = it
		}
		sys := it.System
		*it = StartupItem{DesktopEntry: e, System: sys, UserOnly: !sys, Enabled: !e.Hidden && e.AutostartEnabled}
	}
	var out []StartupItem
	for _, it := range items {
		out = append(out, *it)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// SetStartupEnabled writes a user-level override, which is how every
// desktop's own "startup applications" tool does it.
func SetStartupEnabled(it StartupItem, on bool) error {
	dir := autostartDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(dir, it.ID)
	src := it.Path
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	var out []string
	inMain := false
	inserted := false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") {
			if inMain && !inserted {
				out = append(out, autostartKeys(on)...)
				inserted = true
			}
			inMain = t == "[Desktop Entry]"
			out = append(out, l)
			continue
		}
		if inMain && (strings.HasPrefix(t, "Hidden=") || strings.HasPrefix(t, "X-GNOME-Autostart-enabled=")) {
			continue
		}
		out = append(out, l)
	}
	if !inserted {
		// Insert before trailing blank lines.
		out = append(out, autostartKeys(on)...)
	}
	return os.WriteFile(dst, []byte(strings.Join(out, "\n")), 0o644)
}

func autostartKeys(on bool) []string {
	return []string{"Hidden=" + strconv.FormatBool(!on), "X-GNOME-Autostart-enabled=" + strconv.FormatBool(on)}
}

func AddStartupApp(e DesktopEntry) error {
	dir := autostartDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := os.ReadFile(e.Path)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, e.ID), data, 0o644)
}

func RemoveStartupApp(it StartupItem) error {
	return os.Remove(filepath.Join(autostartDir(), it.ID))
}

// ---------------------------------------------------------------------------
// Default applications
// ---------------------------------------------------------------------------

type DefaultKind struct {
	ID    string
	Title string
	Mimes []string // first entry is queried; all are set
}

var DefaultKinds = []DefaultKind{
	{"web", "Web browser", []string{"x-scheme-handler/https", "x-scheme-handler/http", "text/html"}},
	{"mail", "Email", []string{"x-scheme-handler/mailto"}},
	{"files", "Files", []string{"inode/directory"}},
	{"music", "Music", []string{"audio/mpeg", "audio/flac", "audio/x-vorbis+ogg", "audio/x-wav"}},
	{"video", "Videos", []string{"video/mp4", "video/x-matroska", "video/webm"}},
	{"photos", "Photos", []string{"image/jpeg", "image/png", "image/webp", "image/gif"}},
	{"pdf", "PDF documents", []string{"application/pdf"}},
	{"text", "Text files", []string{"text/plain"}},
}

// DefaultApp returns the desktop ID currently handling a mime type.
func DefaultApp(mime string) string {
	out, err := Run("xdg-mime", "query", "default", mime)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func SetDefaultApp(k DefaultKind, desktopID string) error {
	if k.ID == "web" && Has("xdg-settings") {
		if _, err := Run("xdg-settings", "set", "default-web-browser", desktopID); err == nil {
			return nil
		}
	}
	args := append([]string{"default", desktopID}, k.Mimes...)
	_, err := Run("xdg-mime", args...)
	return err
}

// AppsFor lists installed apps that declare support for a mime type.
func AppsFor(apps []App, mime string) []App {
	var out []App
	for _, a := range apps {
		for _, m := range a.MimeTypes {
			if m == mime {
				out = append(out, a)
				break
			}
		}
	}
	return out
}
