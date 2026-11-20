package sys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParsePort(t *testing.T) {
	cases := []struct {
		kind    FirewallKind
		in, out string
		ok      bool
	}{
		{FirewallUFW, "22", "22", true},
		{FirewallUFW, " 8080/TCP ", "8080/tcp", true},
		{FirewallUFW, "6000-6010/udp", "6000:6010/udp", true},
		{FirewallUFW, "6000:6010", "", false}, // ufw needs a protocol for ranges
		{FirewallFirewalld, "22", "22/tcp", true},
		{FirewallFirewalld, "1714:1764/udp", "1714-1764/udp", true},
		{FirewallUFW, "0", "", false},
		{FirewallUFW, "70000", "", false},
		{FirewallUFW, "100-50/tcp", "", false},
		{FirewallUFW, "22; rm -rf /", "", false},
		{FirewallUFW, "$(reboot)", "", false},
		{FirewallUFW, "ssh", "", false},
	}
	for _, c := range cases {
		got, err := ParsePort(c.kind, c.in)
		if (err == nil) != c.ok || got != c.out {
			t.Errorf("ParsePort(%s, %q) = %q, %v", c.kind, c.in, got, err)
		}
	}
}

func TestParseUFWRules(t *testing.T) {
	out := `Status: active

     To                         Action      From
     --                         ------      ----
[ 1] 22/tcp                     ALLOW IN    Anywhere
[ 2] 1714:1764/udp              ALLOW IN    192.168.1.0/24
[10] 22/tcp (v6)                ALLOW IN    Anywhere (v6)
`
	r := parseUFWRules(out)
	if len(r) != 3 || r[0].ID != "1" || r[2].ID != "10" {
		t.Fatalf("got %+v", r)
	}
	if !strings.HasPrefix(r[1].Label, "1714:1764/udp · allow from 192.168.1.0/24") {
		t.Fatalf("label %q", r[1].Label)
	}
}

func TestParseFwupd(t *testing.T) {
	out := "Idle…: 0%\n" + `{"Devices":[{"Name":"UEFI dbx","Version":"1","Releases":[{"Version":"2"}]},{"Name":"Up to date","Releases":[]}]}`
	u := parseFwupd(out)
	if len(u) != 1 || u[0].Name != "UEFI dbx" || u[0].Version != "2" || u[0].Source != "Firmware" {
		t.Fatalf("got %+v", u)
	}
	if parseFwupd("No updatable devices") != nil {
		t.Fatal("expected nothing")
	}
}

func TestParsePackageLists(t *testing.T) {
	apt := "Listing...\nfirefox/noble-updates 133.0 amd64 [upgradable from: 132.0]\n"
	if u := parseAptUpgradable(apt); len(u) != 1 || u[0].Name != "firefox" || u[0].Version != "133.0" {
		t.Fatalf("apt %+v", u)
	}
	dnf := "\nkernel.x86_64    6.11.4-301.fc41    updates\nObsoleting Packages\nfoo.noarch 1-1 updates\n    bar.noarch 1-1 updates\n"
	if u := parseDnfCheckUpdate(dnf); len(u) != 2 || u[0].Name != "kernel" {
		t.Fatalf("dnf %+v", u)
	}
	pac := "linux 6.11.1.arch1-1 -> 6.11.2.arch1-1\nfoo 1-1 -> 2-1 [ignored]\ngarbage\n"
	if u := parsePacmanUpdates(pac); len(u) != 2 || u[0].Version != "6.11.2.arch1-1" {
		t.Fatalf("pacman %+v", u)
	}
	if n, v := splitPkgver("libgtk+3-3.24.43_1"); n != "libgtk+3" || v != "3.24.43_1" {
		t.Fatalf("xbps %s %s", n, v)
	}
}

func TestDesktopQuotePercent(t *testing.T) {
	if got := desktopQuote("/opt/100%/app"); got != "/opt/100%%/app" {
		t.Fatalf("got %s", got)
	}
	if got := desktopQuote("/a/b;c"); got != `"/a/b;c"` {
		t.Fatalf("got %s", got)
	}
}

func TestDeletePermanentlyRefusesSystemPaths(t *testing.T) {
	home, _ := os.UserHomeDir()
	for _, p := range []string{"/", "/usr", "/usr/bin/ls", "/etc/passwd", "/boot", "/home", "/var", "/var/lib/dpkg",
		"/usr/../etc", "relative/path", home, filepath.Dir(home)} {
		if err := DeletePermanently(p); err == nil {
			t.Errorf("DeletePermanently(%q) was allowed", p)
		}
	}
	// A normal file in a temp dir is removed.
	dir := t.TempDir()
	f := filepath.Join(dir, "x")
	os.WriteFile(f, []byte("x"), 0o644)
	if err := DeletePermanently(f); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); !os.IsNotExist(err) {
		t.Fatal("file still exists")
	}
}

func TestConfValue(t *testing.T) {
	text := "# comment\nENABLED=yes\nDEFAULT_INPUT_POLICY=\"DROP\"\n"
	if confValue(text, "ENABLED") != "yes" || confValue(text, "DEFAULT_INPUT_POLICY") != "DROP" || confValue(text, "X") != "" {
		t.Fatal("confValue")
	}
}
