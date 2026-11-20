package sys

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	iconThemeOnce sync.Once
	iconRoots     []string // theme directories in lookup order
	iconMu        sync.Mutex
	iconCache     = map[string]string{}
)

func initIconThemes() {
	home, _ := os.UserHomeDir()
	bases := []string{filepath.Join(home, ".icons"), filepath.Join(home, ".local/share/icons")}
	for _, d := range dataDirs() {
		bases = append(bases, filepath.Join(d, "icons"))
	}
	theme := ""
	if KeyExists(SchemaInterface, "icon-theme") {
		theme = GGet(SchemaInterface, "icon-theme")
	}
	if theme == "" && IsKDE() {
		theme = "breeze"
	}
	var themes []string
	seen := map[string]bool{}
	var addTheme func(t string, depth int)
	addTheme = func(t string, depth int) {
		if t == "" || seen[t] || depth > 4 {
			return
		}
		seen[t] = true
		themes = append(themes, t)
		for _, b := range bases {
			idx := ReadFile(filepath.Join(b, t, "index.theme"))
			for _, l := range strings.Split(idx, "\n") {
				if strings.HasPrefix(l, "Inherits=") {
					for _, parent := range strings.Split(strings.TrimPrefix(l, "Inherits="), ",") {
						addTheme(strings.TrimSpace(parent), depth+1)
					}
					return
				}
			}
		}
	}
	addTheme(theme, 0)
	addTheme("hicolor", 0)
	addTheme("Adwaita", 0)
	for _, t := range themes {
		for _, b := range bases {
			d := filepath.Join(b, t)
			if st, err := os.Stat(d); err == nil && st.IsDir() {
				iconRoots = append(iconRoots, d)
			}
		}
	}
}

var iconSizes = []string{"64x64", "48x48", "96x96", "128x128", "256x256", "scalable", "512x512", "32x32", "48x48@2x", "64x64@2x"}
var iconCats = []string{"apps", "devices", "places", "categories", "mimetypes", "status", "legacy"}

// FindIcon resolves an icon name from a desktop file to an image file.
func FindIcon(name string) string {
	if name == "" {
		return ""
	}
	if filepath.IsAbs(name) {
		if _, err := os.Stat(name); err == nil {
			return name
		}
		return ""
	}
	iconMu.Lock()
	if p, ok := iconCache[name]; ok {
		iconMu.Unlock()
		return p
	}
	iconMu.Unlock()
	iconThemeOnce.Do(initIconThemes)
	p := findIcon(name)
	iconMu.Lock()
	iconCache[name] = p
	iconMu.Unlock()
	return p
}

func findIcon(name string) string {
	exts := []string{".png", ".svg"}
	if ext := filepath.Ext(name); ext == ".png" || ext == ".svg" || ext == ".xpm" {
		name = strings.TrimSuffix(name, ext)
	}
	for _, root := range iconRoots {
		for _, size := range iconSizes {
			for _, cat := range iconCats[:2] {
				for _, ext := range exts {
					// freedesktop layout: 48x48/apps/name.png
					p := filepath.Join(root, size, cat, name+ext)
					if fileExists(p) {
						return p
					}
					// breeze layout: apps/48/name.svg
					p = filepath.Join(root, cat, strings.Split(size, "x")[0], name+ext)
					if fileExists(p) {
						return p
					}
				}
			}
		}
	}
	for _, d := range append([]string{"/usr/share/pixmaps"}, iconRoots...) {
		for _, ext := range exts {
			p := filepath.Join(d, name+ext)
			if fileExists(p) {
				return p
			}
		}
	}
	return ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
