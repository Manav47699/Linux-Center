package sys

import (
	"errors"
	"strings"
)

// InstallPackages installs distribution packages with whatever package
// manager this system uses. Names must be the same across distros (the
// callers only use ones that are, like ddcutil or timeshift).
func InstallPackages(names ...string) error {
	for _, n := range names {
		if !validPkg.MatchString(n) {
			return errors.New("invalid package name")
		}
	}
	list := strings.Join(names, " ")
	var script string
	switch {
	case Has("apt-get"):
		script = "apt-get update -q && apt-get install -y " + list
	case Has("rpm-ostree"):
		return errors.New("on this system, install " + list + " with rpm-ostree and restart")
	case Has("dnf"):
		script = "dnf install -y " + list
	case Has("pacman"):
		script = "pacman -S --needed --noconfirm " + list
	case Has("zypper"):
		script = "zypper --non-interactive install " + list
	case Has("xbps-install"):
		script = "xbps-install -y " + list
	default:
		return errors.New("no supported package manager found")
	}
	_, err := RunRoot(script)
	return err
}

// CanInstallPackages reports whether InstallPackages can work here.
func CanInstallPackages() bool {
	return (Has("apt-get") || Has("dnf") || Has("pacman") || Has("zypper") || Has("xbps-install")) && !Has("rpm-ostree")
}
