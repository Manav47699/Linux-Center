package sys

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func CanSetDarkMode() bool {
	return KeyExists(SchemaInterface, "color-scheme") || (IsKDE() && Has("plasma-apply-colorscheme"))
}

// parseYaru splits an Ubuntu Yaru theme name into its accent and variant:
// "Yaru" → ("", false), "Yaru-dark" → ("", true), "Yaru-blue-dark" →
// ("blue", true). (A regexp here once read "Yaru-dark" as an accent called
// "dark", so switching to light wrote "Yaru-dark" straight back.)
func parseYaru(theme string) (accent string, dark, ok bool) {
	if theme != "Yaru" && !strings.HasPrefix(theme, "Yaru-") {
		return "", false, false
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(theme, "Yaru"), "-")
	if rest == "dark" {
		return "", true, true
	}
	if strings.HasSuffix(rest, "-dark") {
		rest, dark = strings.TrimSuffix(rest, "-dark"), true
	}
	if rest != "" && !yaruAccentRe.MatchString(rest) {
		return "", false, false
	}
	return rest, dark, true
}

var yaruAccentRe = regexp.MustCompile(`^[a-z]+$`)

func yaruName(accent string, dark bool) string {
	n := "Yaru"
	if accent != "" {
		n += "-" + accent
	}
	if dark {
		n += "-dark"
	}
	return n
}

// SetDarkMode switches both the modern color-scheme key and, on Ubuntu,
// the Yaru theme variant so legacy GTK3 apps follow along.
func SetDarkMode(dark bool) error {
	if IsKDE() && Has("plasma-apply-colorscheme") {
		scheme := "BreezeLight"
		if dark {
			scheme = "BreezeDark"
		}
		_, err := Run("plasma-apply-colorscheme", scheme)
		return err
	}
	scheme := "default"
	if dark {
		scheme = "prefer-dark"
	}
	if err := GSet(SchemaInterface, "color-scheme", scheme); err != nil {
		return err
	}
	theme := GGet(SchemaInterface, "gtk-theme")
	switch {
	case isYaru(theme):
		accent, _, _ := parseYaru(theme)
		GSet(SchemaInterface, "gtk-theme", yaruName(accent, dark))
		if KeyExists(SchemaInterface, "icon-theme") {
			if _, _, ok := parseYaru(GGet(SchemaInterface, "icon-theme")); ok {
				GSet(SchemaInterface, "icon-theme", yaruName(accent, dark))
			}
		}
	case theme == "Adwaita" && dark:
		// GTK3 apps need Adwaita-dark explicitly.
		GSet(SchemaInterface, "gtk-theme", "Adwaita-dark")
	case theme == "Adwaita-dark" && !dark:
		GSet(SchemaInterface, "gtk-theme", "Adwaita")
	}
	return nil
}

type Accent struct {
	ID    string
	Name  string
	Color uint32 // 0xRRGGBB for the swatch
}

var gnomeAccents = []Accent{
	{"blue", "Blue", 0x3584e4}, {"teal", "Teal", 0x2190a4}, {"green", "Green", 0x3a944a},
	{"yellow", "Yellow", 0xc88800}, {"orange", "Orange", 0xed5b00}, {"red", "Red", 0xe62d42},
	{"pink", "Pink", 0xd56199}, {"purple", "Purple", 0x9141ac}, {"slate", "Slate", 0x6f8396},
}

var yaruAccents = []Accent{
	{"", "Orange", 0xe95420}, {"bark", "Bark", 0x787859}, {"sage", "Sage", 0x657b69},
	{"olive", "Olive", 0x4b8501}, {"viridian", "Viridian", 0x03875b}, {"prussiangreen", "Prussian green", 0x308280},
	{"blue", "Blue", 0x0073e5}, {"purple", "Purple", 0x7764d8}, {"magenta", "Magenta", 0xb34cb3}, {"red", "Red", 0xda3450},
}

// Accents returns the accent colours this desktop supports and the
// current one.
func Accents() ([]Accent, string) {
	if KeyExists(SchemaInterface, "accent-color") {
		return gnomeAccents, GGet(SchemaInterface, "accent-color")
	}
	theme := GGet(SchemaInterface, "gtk-theme")
	if accent, _, ok := parseYaru(theme); ok && dirExists("/usr/share/themes/Yaru-blue") {
		return yaruAccents, accent
	}
	return nil, ""
}

func SetAccent(id string) error {
	if KeyExists(SchemaInterface, "accent-color") {
		return GSet(SchemaInterface, "accent-color", id)
	}
	dark := DarkMode()
	name := "Yaru"
	if id != "" {
		name += "-" + id
	}
	if dark {
		name += "-dark"
	}
	if err := GSet(SchemaInterface, "gtk-theme", name); err != nil {
		return err
	}
	icon := "Yaru"
	if id != "" {
		icon += "-" + id
	}
	if dark {
		icon += "-dark"
	}
	GSet(SchemaInterface, "icon-theme", icon)
	return nil
}

func isYaru(theme string) bool { _, _, ok := parseYaru(theme); return ok }

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// Wallpapers lists images shipped with the system plus the user's Pictures.
func Wallpapers() []string {
	home, _ := os.UserHomeDir()
	var out []string
	seen := map[string]bool{}
	add := func(dir string, depth int) {
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if strings.Count(strings.TrimPrefix(p, dir), "/") >= depth {
					return filepath.SkipDir
				}
				return nil
			}
			ext := strings.ToLower(filepath.Ext(p))
			if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
				return nil
			}
			if st, err := d.Info(); err != nil || st.Size() < 50<<10 {
				return nil
			}
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
			return nil
		})
	}
	add("/usr/share/backgrounds", 3)
	add("/usr/share/wallpapers", 4)
	add(filepath.Join(home, "Pictures/Wallpapers"), 2)
	sort.Strings(out)
	if len(out) > 60 {
		out = out[:60]
	}
	return out
}

func CurrentWallpaper() string {
	key := "picture-uri"
	if DarkMode() && KeyExists(SchemaBackground, "picture-uri-dark") {
		key = "picture-uri-dark"
	}
	u := GGet(SchemaBackground, key)
	if p, err := url.PathUnescape(strings.TrimPrefix(u, "file://")); err == nil {
		return p
	}
	return ""
}

func SetWallpaper(path string) error {
	u := (&url.URL{Scheme: "file", Path: path}).String()
	if KeyExists(SchemaBackground, "picture-uri") {
		if err := GSet(SchemaBackground, "picture-uri", u); err != nil {
			return err
		}
		if KeyExists(SchemaBackground, "picture-uri-dark") {
			GSet(SchemaBackground, "picture-uri-dark", u)
		}
		return nil
	}
	if Has("plasma-apply-wallpaperimage") {
		_, err := Run("plasma-apply-wallpaperimage", path)
		return err
	}
	return nil
}

func CanSetWallpaper() bool {
	return KeyExists(SchemaBackground, "picture-uri") || Has("plasma-apply-wallpaperimage")
}

// PickFile shows a native file chooser (zenity/kdialog) and returns the path.
func PickFile(title string, imagesOnly bool) (string, error) {
	switch {
	case Has("zenity"):
		args := []string{"--file-selection", "--title=" + title}
		if imagesOnly {
			args = append(args, "--file-filter=Images | *.jpg *.jpeg *.png *.webp *.JPG *.PNG")
		}
		return RunTimeout(1<<40, "zenity", args...)
	case Has("kdialog"):
		filter := ""
		if imagesOnly {
			filter = "image/jpeg image/png image/webp"
		}
		return RunTimeout(1<<40, "kdialog", "--getopenfilename", ".", filter)
	}
	return "", os.ErrNotExist
}

func CanPickFile() bool { return Has("zenity") || Has("kdialog") }
