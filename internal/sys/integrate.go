package sys

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// AppID is used for the desktop file name and the Wayland app_id, which is
// how the shell matches the running window to its icon in the dock.
const AppID = "io.github.linuxcentre.LinuxCentre"

func desktopFilePath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local/share/applications", AppID+".desktop")
}

func iconFilePath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local/share/icons/hicolor/256x256/apps", AppID+".png")
}

func selfPath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p
}

// IsIntegrated reports whether Linux Centre has a menu entry, either its
// own one or the one a distribution package installed.
func IsIntegrated() bool {
	if SystemInstalled() {
		return true
	}
	_, err := os.Stat(desktopFilePath())
	return err == nil
}

// SystemInstalled reports whether this copy came from a .deb, .rpm or AUR
// package (which provides its own menu entry and polkit policy).
func SystemInstalled() bool {
	return strings.HasPrefix(selfPath(), "/usr/") && fileExists("/usr/share/applications/"+AppID+".desktop")
}

// Integrate adds Linux Centre to the application menu (no root needed).
// It is safe to call repeatedly; the entry is rewritten so it always
// points at wherever the binary currently lives.
func Integrate(icon []byte) error {
	exe := selfPath()
	if exe == "" {
		return fmt.Errorf("could not find the Linux Centre executable")
	}
	if err := os.MkdirAll(filepath.Dir(iconFilePath()), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(iconFilePath(), icon, 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(desktopFilePath()), 0o755); err != nil {
		return err
	}
	entry := strings.Join([]string{
		"[Desktop Entry]",
		"Type=Application",
		"Name=Linux Centre",
		"GenericName=System Settings",
		"Comment=Control storage, hardware, network, apps and more in one place",
		"Exec=" + desktopQuote(exe),
		"Icon=" + iconFilePath(),
		"Terminal=false",
		"Categories=System;Settings;Utility;",
		"Keywords=settings;storage;disk;fan;temperature;battery;wifi;bluetooth;sound;apps;startup;processes;services;updates;",
		"StartupNotify=true",
		"StartupWMClass=" + AppID,
		"",
	}, "\n")
	if err := os.WriteFile(desktopFilePath(), []byte(entry), 0o755); err != nil {
		return err
	}
	if Has("update-desktop-database") {
		Run("update-desktop-database", filepath.Dir(desktopFilePath()))
	}
	return nil
}

// RefreshIntegration fixes the menu entry after the binary was moved.
func RefreshIntegration(icon []byte) {
	if SystemInstalled() {
		return
	}
	if _, err := os.Stat(desktopFilePath()); err != nil {
		return
	}
	data, _ := os.ReadFile(desktopFilePath())
	current, _ := os.ReadFile(iconFilePath())
	// Rewrite when the binary moved or a new version ships a new icon.
	if !strings.Contains(string(data), "Exec="+desktopQuote(selfPath())+"\n") || !bytes.Equal(current, icon) {
		Integrate(icon)
	}
}

func RemoveIntegration() error {
	os.Remove(iconFilePath())
	return os.Remove(desktopFilePath())
}

// desktopQuote quotes a path for an Exec= line per the Desktop Entry spec:
// reserved characters force quoting, a literal % is written %%, and a
// backslash needs four (string escaping first, then argument quoting).
func desktopQuote(p string) string {
	p = strings.ReplaceAll(p, "%", "%%")
	if !strings.ContainsAny(p, " \t\n\"'\\$`<>~|&;*?#()") {
		return p
	}
	r := strings.NewReplacer(`\`, `\\\\`, `"`, `\"`, "`", "\\`", "$", `\$`, "\n", `\n`)
	return `"` + r.Replace(p) + `"`
}
