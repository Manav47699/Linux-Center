package sys

import (
	"errors"
	"regexp"
	"strings"
)

// Firewall support covers the two front-ends mainstream distros ship:
// ufw (Ubuntu, Mint, Pop!_OS, Zorin, Debian, Manjaro, ...) and firewalld
// (Fedora, RHEL and clones, openSUSE). Both are only driven through their
// own command-line tools, so rules made here show up in Gufw or
// firewall-config too and vice versa.

type FirewallKind string

const (
	FirewallNone      FirewallKind = ""
	FirewallUFW       FirewallKind = "ufw"
	FirewallFirewalld FirewallKind = "firewalld"
)

type FirewallState struct {
	Kind    FirewallKind
	Enabled bool
	// Incoming is the default policy for new incoming connections
	// ("deny", "allow", "reject"); "" when it can't be read.
	Incoming string
	// Rules is filled in only when it can be read without asking for a
	// password (firewalld) or after administrator access was granted.
	Rules      []FirewallRule
	RulesKnown bool
	Zone       string // firewalld only
}

type FirewallRule struct {
	ID    string // ufw rule number or firewalld "port/proto" / service name
	Label string // human-readable
	Kind  string // "port" or "service"
}

// DetectFirewall returns the firewall front-end in use. When both are
// installed, the one whose service is running wins.
func DetectFirewall() FirewallKind {
	hasUFW, hasFWD := Has("ufw") || fileExists("/usr/sbin/ufw"), Has("firewall-cmd")
	switch {
	case hasUFW && hasFWD:
		if out, _ := Run("systemctl", "is-active", "firewalld"); strings.TrimSpace(out) == "active" {
			return FirewallFirewalld
		}
		return FirewallUFW
	case hasFWD:
		return FirewallFirewalld
	case hasUFW:
		return FirewallUFW
	}
	return FirewallNone
}

// FirewallInstallHint tells the user how to get a firewall on this distro.
func FirewallInstallHint() string {
	switch PackageManager() {
	case "apt-get":
		return "sudo apt install ufw"
	case "pacman":
		return "sudo pacman -S ufw"
	case "dnf":
		return "sudo dnf install firewalld"
	case "zypper":
		return "sudo zypper install firewalld"
	case "xbps-install":
		return "sudo xbps-install ufw"
	}
	return ""
}

// ReadFirewall reads the current state. ufw keeps its on/off switch and
// default policy in world-readable files, so no password is needed for
// the overview; its rule list is only readable by root.
func ReadFirewall() FirewallState {
	st := FirewallState{Kind: DetectFirewall()}
	switch st.Kind {
	case FirewallUFW:
		st.Enabled = confValue(ReadFile("/etc/ufw/ufw.conf"), "ENABLED") == "yes"
		switch strings.ToUpper(confValue(ReadFile("/etc/default/ufw"), "DEFAULT_INPUT_POLICY")) {
		case "DROP":
			st.Incoming = "deny"
		case "REJECT":
			st.Incoming = "reject"
		case "ACCEPT":
			st.Incoming = "allow"
		}
		if RootUnlocked() {
			if out, err := RunRoot("ufw status numbered"); err == nil {
				st.Rules, st.RulesKnown = parseUFWRules(out), true
			}
		}
	case FirewallFirewalld:
		out, _ := Run("firewall-cmd", "--state")
		st.Enabled = strings.TrimSpace(out) == "running"
		if !st.Enabled {
			return st
		}
		st.Incoming = "deny"
		zone, err := Run("firewall-cmd", "--get-default-zone")
		if err != nil {
			return st
		}
		st.Zone = strings.TrimSpace(zone)
		switch st.Zone {
		case "trusted":
			st.Incoming = "allow"
		case "block", "drop":
			st.Incoming = "deny"
		}
		svcs, err1 := Run("firewall-cmd", "--zone="+st.Zone, "--list-services")
		ports, err2 := Run("firewall-cmd", "--zone="+st.Zone, "--list-ports")
		if err1 == nil && err2 == nil {
			st.RulesKnown = true
			for _, s := range strings.Fields(svcs) {
				st.Rules = append(st.Rules, FirewallRule{ID: s, Label: s, Kind: "service"})
			}
			for _, p := range strings.Fields(ports) {
				st.Rules = append(st.Rules, FirewallRule{ID: p, Label: "Port " + p, Kind: "port"})
			}
		}
	}
	return st
}

func confValue(text, key string) string {
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if k, v, ok := strings.Cut(l, "="); ok && strings.TrimSpace(k) == key {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

var ufwRuleRe = regexp.MustCompile(`^\[\s*(\d+)\]\s+(.+?)\s{2,}(ALLOW|DENY|REJECT|LIMIT)(?: IN| OUT| FWD)?\s+(.+)$`)

func parseUFWRules(out string) []FirewallRule {
	var rules []FirewallRule
	for _, l := range strings.Split(out, "\n") {
		m := ufwRuleRe.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		label := strings.TrimSpace(m[2]) + " · " + strings.ToLower(m[3]) + " from " + strings.TrimSpace(m[4])
		rules = append(rules, FirewallRule{ID: m[1], Label: label, Kind: "port"})
	}
	return rules
}

func SetFirewallEnabled(kind FirewallKind, on bool) error {
	switch kind {
	case FirewallUFW:
		if on {
			_, err := RunRoot("ufw --force enable")
			return err
		}
		_, err := RunRoot("ufw disable")
		return err
	case FirewallFirewalld:
		if on {
			_, err := RunRoot("systemctl unmask firewalld 2>/dev/null; systemctl enable --now firewalld")
			return err
		}
		_, err := RunRoot("systemctl disable --now firewalld")
		return err
	}
	return errors.New("no firewall is installed")
}

// portRe accepts "22", "22/tcp", "8000:8100/udp" (ufw) — firewalld spells
// ranges with a dash, which is converted below.
var portRe = regexp.MustCompile(`^([0-9]{1,5})(?:[:-]([0-9]{1,5}))?(?:/(tcp|udp))?$`)

// ParsePort validates user input and returns it normalised for the given
// firewall. It is the only way user text reaches a root command here.
func ParsePort(kind FirewallKind, s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	m := portRe.FindStringSubmatch(s)
	if m == nil {
		return "", errors.New("Enter a port like 22, 8080/tcp or 6000-6010/udp")
	}
	lo, hi := parseUint(m[1]), parseUint(m[2])
	if lo < 1 || lo > 65535 || (m[2] != "" && (hi < lo || hi > 65535)) {
		return "", errors.New("Ports go from 1 to 65535")
	}
	proto := m[3]
	if m[2] != "" && proto == "" && kind == FirewallUFW {
		return "", errors.New("Port ranges need a protocol, like 6000-6010/tcp")
	}
	if proto == "" && kind == FirewallFirewalld {
		proto = "tcp"
	}
	sep := ":"
	if kind == FirewallFirewalld {
		sep = "-"
	}
	out := m[1]
	if m[2] != "" {
		out += sep + m[2]
	}
	if proto != "" {
		out += "/" + proto
	}
	return out, nil
}

// AllowPort opens a port (already validated by ParsePort) for incoming
// connections, permanently.
func AllowPort(kind FirewallKind, port string) error {
	if _, err := ParsePort(kind, port); err != nil {
		return err
	}
	switch kind {
	case FirewallUFW:
		_, err := RunRoot("ufw allow " + Quote(port))
		return err
	case FirewallFirewalld:
		_, err := RunRoot("firewall-cmd --permanent --add-port=" + Quote(port) + " && firewall-cmd --reload")
		return err
	}
	return errors.New("no firewall is installed")
}

var serviceNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

// RemoveFirewallRule deletes a rule shown by ReadFirewall.
func RemoveFirewallRule(kind FirewallKind, r FirewallRule) error {
	switch kind {
	case FirewallUFW:
		if parseUint(r.ID) < 1 {
			return errors.New("unknown rule")
		}
		_, err := RunRoot("ufw --force delete " + r.ID)
		return err
	case FirewallFirewalld:
		var flag string
		switch r.Kind {
		case "service":
			if !serviceNameRe.MatchString(r.ID) {
				return errors.New("unknown rule")
			}
			flag = "--remove-service="
		default:
			if _, err := ParsePort(kind, r.ID); err != nil {
				return err
			}
			flag = "--remove-port="
		}
		_, err := RunRoot("firewall-cmd --permanent " + flag + Quote(r.ID) + " && firewall-cmd --reload")
		return err
	}
	return errors.New("no firewall is installed")
}

// UnlockFirewallRules asks for administrator access so ufw's rules can be
// listed. firewalld rules are readable without it.
func UnlockFirewallRules() error {
	_, err := RunRoot("true")
	return err
}
