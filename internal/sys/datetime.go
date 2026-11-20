package sys

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type TimeSettings struct {
	Timezone     string
	NTP          bool
	CanNTP       bool
	Synchronized bool
	LocalRTC     bool
}

func ReadTimeSettings() TimeSettings {
	var t TimeSettings
	out, err := Run("timedatectl", "show")
	if err != nil {
		t.Timezone = time.Local.String()
		return t
	}
	for _, l := range strings.Split(out, "\n") {
		k, v, _ := strings.Cut(l, "=")
		switch k {
		case "Timezone":
			t.Timezone = v
		case "NTP":
			t.NTP = v == "yes"
		case "CanNTP":
			t.CanNTP = v == "yes"
		case "NTPSynchronized":
			t.Synchronized = v == "yes"
		case "LocalRTC":
			t.LocalRTC = v == "yes"
		}
	}
	return t
}

func Timezones() []string {
	out, err := Run("timedatectl", "list-timezones")
	if err == nil && out != "" {
		return strings.Split(out, "\n")
	}
	var zones []string
	root := "/usr/share/zoneinfo"
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if strings.Contains(rel, "/") && !strings.HasPrefix(rel, "posix") && !strings.HasPrefix(rel, "right") && !strings.HasPrefix(rel, "Etc") {
			zones = append(zones, rel)
		}
		return nil
	})
	return zones
}

func SetTimezone(tz string) error {
	_, err := RunTimeout(60*time.Second, "timedatectl", "set-timezone", tz)
	return err
}

func SetNTP(on bool) error {
	v := "false"
	if on {
		v = "true"
	}
	_, err := RunTimeout(60*time.Second, "timedatectl", "set-ntp", v)
	return err
}

func SetSystemTime(t time.Time) error {
	_, err := RunTimeout(60*time.Second, "timedatectl", "set-time", t.Format("2006-01-02 15:04:05"))
	return err
}

func SetHostname(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("the name can't be empty")
	}
	if len(name) > 64 || strings.ContainsAny(name, "\n\r\t") {
		return errors.New("use a shorter name on a single line")
	}
	// hostnamectl accepts a "pretty" name and derives a valid static one.
	_, err := RunTimeout(60*time.Second, "hostnamectl", "set-hostname", "--", name)
	return err
}
