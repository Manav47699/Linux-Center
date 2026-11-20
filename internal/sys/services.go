package sys

import (
	"errors"
	"sort"
	"strings"
	"time"
)

type Service struct {
	Unit        string
	Description string
	Active      string // active, inactive, failed
	Sub         string // running, exited, dead
	Enabled     string // enabled, disabled, static, masked
	User        bool
}

func (s Service) Running() bool { return s.Active == "active" && s.Sub == "running" }

// Services lists system (or user) services, merging runtime state with
// the enablement state from unit files.
func Services(user bool) []Service {
	scope := []string{}
	if user {
		scope = append(scope, "--user")
	}
	units, err := RunTimeout(20*time.Second, "systemctl", append(scope, "list-units", "--type=service", "--all", "--no-legend", "--plain", "--no-pager")...)
	if err != nil {
		return nil
	}
	byName := map[string]*Service{}
	var list []*Service
	for _, l := range strings.Split(units, "\n") {
		f := strings.Fields(l)
		if len(f) < 4 {
			continue
		}
		if f[0] == "●" || f[0] == "*" {
			f = f[1:]
		}
		if len(f) < 4 || f[1] == "not-found" {
			continue
		}
		s := &Service{Unit: f[0], Active: f[2], Sub: f[3], User: user}
		if len(f) > 4 {
			s.Description = strings.Join(f[4:], " ")
		}
		byName[s.Unit] = s
		list = append(list, s)
	}
	files, _ := RunTimeout(20*time.Second, "systemctl", append(scope, "list-unit-files", "--type=service", "--no-legend", "--no-pager")...)
	for _, l := range strings.Split(files, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 || strings.Contains(f[0], "@.service") {
			continue
		}
		if s, ok := byName[f[0]]; ok {
			s.Enabled = f[1]
			continue
		}
		if f[1] == "enabled" || f[1] == "disabled" {
			s := &Service{Unit: f[0], Active: "inactive", Sub: "dead", Enabled: f[1], User: user}
			byName[s.Unit] = s
			list = append(list, s)
		}
	}
	out := make([]Service, 0, len(list))
	for _, s := range list {
		if s.Enabled == "" {
			s.Enabled = "static"
		}
		if s.Description == "" {
			s.Description = strings.TrimSuffix(s.Unit, ".service")
		}
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Unit < out[j].Unit })
	return out
}

// ServiceAction runs start/stop/restart/enable/disable. systemctl talks to
// polkit itself, so the desktop's password prompt appears when needed.
func ServiceAction(s Service, action string) error {
	args := []string{}
	if s.User {
		args = append(args, "--user")
	}
	switch action {
	case "enable", "disable":
		args = append(args, action, "--now", "--", s.Unit)
	case "start", "stop", "restart":
		args = append(args, action, "--", s.Unit)
	default:
		return errors.New("unknown service action")
	}
	_, err := RunTimeout(90*time.Second, "systemctl", args...)
	return err
}
