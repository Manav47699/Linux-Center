package sys

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseBootTimes(t *testing.T) {
	out := "Startup finished in 6.531s (firmware) + 2.568s (loader) + 2.024s (kernel) + 9.304s (userspace) = 20.429s \ngraphical.target reached after 9.280s in userspace."
	b, ok := parseBootTimes(out)
	if !ok {
		t.Fatal("not parsed")
	}
	if b.Firmware != 6531*time.Millisecond || b.Userspace != 9304*time.Millisecond || b.Total != 20429*time.Millisecond {
		t.Errorf("got %+v", b)
	}
	if b.Graphical != 9280*time.Millisecond {
		t.Errorf("graphical = %v", b.Graphical)
	}
	// Containers and VMs leave parts out; initrd appears on Fedora.
	b, ok = parseBootTimes("Startup finished in 1.2s (kernel) + 3.4s (initrd) + 1min 2.5s (userspace) = 1min 7.1s")
	if !ok || b.Initrd != 3400*time.Millisecond || b.Userspace != 62500*time.Millisecond || b.Total != 67100*time.Millisecond {
		t.Errorf("got %+v", b)
	}
	if _, ok := parseBootTimes("Bootup is not yet finished."); ok {
		t.Error("unfinished boot should not parse")
	}
}

func TestParseSystemdDuration(t *testing.T) {
	cases := map[string]time.Duration{
		"345ms":       345 * time.Millisecond,
		"1min 2.345s": time.Minute + 2345*time.Millisecond,
		"1h 2min":     time.Hour + 2*time.Minute,
		"12us":        12 * time.Microsecond,
		"garbage":     0,
		"5parsecs":    0,
	}
	for in, want := range cases {
		if got := parseSystemdDuration(in); got != want {
			t.Errorf("%q = %v, want %v", in, got, want)
		}
	}
}

func TestParseBlame(t *testing.T) {
	out := "4.993s NetworkManager-wait-online.service\n3.139s plymouth-quit-wait.service\n 936ms snapd.seeded.service\n1min 2s slow.service\n"
	u := parseBlame(out, 3)
	if len(u) != 3 || u[0].Unit != "NetworkManager-wait-online.service" || !u[0].SafeToDisable || u[1].SafeToDisable {
		t.Errorf("got %+v", u)
	}
	if u[2].Time != 936*time.Millisecond {
		t.Errorf("ms parse = %v", u[2].Time)
	}
}

func TestParseFailedList(t *testing.T) {
	out := "● bluetooth.service loaded failed failed Bluetooth service\nfoo.service loaded failed failed\n"
	f := parseFailedList(out)
	if len(f) != 2 || f[0].Unit != "bluetooth.service" || f[0].Description != "Bluetooth service" || f[1].Unit != "foo.service" {
		t.Errorf("got %+v", f)
	}
	if explainResult("start-limit-hit") == explainResult("bogus") {
		t.Error("start-limit-hit should have its own explanation")
	}
}

func TestGroupErrors(t *testing.T) {
	lines := strings.Join([]string{
		`{"MESSAGE":"ACPI BIOS Error (bug): Could not resolve symbol","SYSLOG_IDENTIFIER":"kernel"}`,
		`{"MESSAGE":"ACPI Error: Aborting method","SYSLOG_IDENTIFIER":"kernel"}`,
		`{"MESSAGE":"Buffer I/O error on dev sda1","SYSLOG_IDENTIFIER":"kernel"}`,
		`{"MESSAGE":[104,105],"_COMM":"weird"}`,
		`not json`,
	}, "\n")
	g := groupErrors(lines, 10)
	if len(g) != 3 {
		t.Fatalf("got %d groups: %+v", len(g), g)
	}
	// Harmless ACPI noise sorts last; the I/O error is a real problem.
	if g[len(g)-1].Source != "kernel" || !g[len(g)-1].Harmless || g[len(g)-1].Count != 2 {
		t.Errorf("ACPI group = %+v", g[len(g)-1])
	}
	found := false
	for _, e := range g {
		if e.Source == "weird" && e.Sample == "hi" {
			found = true
		}
	}
	if !found {
		t.Errorf("byte-array message not decoded: %+v", g)
	}
}

func TestDecodeTaint(t *testing.T) {
	got := decodeTaint(1<<0 | 1<<12 | 1<<13)
	if len(got) != 3 || !strings.Contains(got[0], "proprietary") {
		t.Errorf("got %v", got)
	}
	if decodeTaint(0) != nil {
		t.Error("untainted kernel should give nothing")
	}
}

func TestParsePiThrottle(t *testing.T) {
	p := parsePiThrottle("0x50005")
	if !p.Known || !p.UnderVoltNow || !p.ThrottledNow || !p.UnderVoltSeen || !p.ThrottledSeen || p.HotNow {
		t.Errorf("got %+v", p)
	}
	if parsePiThrottle("nope").Known {
		t.Error("garbage should be unknown")
	}
	if p := parsePiThrottle("0x0"); !p.Known || p.AnyNow() || p.AnySeen() {
		t.Errorf("zero = %+v", p)
	}
}

func TestHSILevel(t *testing.T) {
	if l, bad := HSILevel("HSI:2!"); l != 2 || !bad {
		t.Errorf("got %d %v", l, bad)
	}
	if l, _ := HSILevel(""); l != -1 {
		t.Errorf("empty = %d", l)
	}
}

func TestLsblkHasCrypt(t *testing.T) {
	if !lsblkHasCrypt("crypt \n└─nvme0n1p3 part crypto_LUKS\n  └─nvme0n1 disk") {
		t.Error("LUKS not detected")
	}
	if lsblkHasCrypt("part ext4\n└─disk") {
		t.Error("plain disk reported encrypted")
	}
}

func TestParseLspciK(t *testing.T) {
	out := `00:02.0 VGA compatible controller: Intel Corporation Iris Xe Graphics (rev 01)
	Subsystem: Lenovo Device 3801
	Kernel driver in use: i915
	Kernel modules: i915, xe
00:14.0 USB controller: Intel Corporation Tiger Lake USB
	Kernel driver in use: xhci_hcd
01:00.0 Network controller: Intel Corporation Wi-Fi 6 AX201
	Kernel modules: iwlwifi
`
	got := parseLspciK(out)
	if len(got) != 2 || got[0] != "VGA compatible controller: Intel Corporation Iris Xe Graphics (rev 01) [i915]" || !strings.HasSuffix(got[1], "[no driver]") {
		t.Errorf("got %q", got)
	}
}

func TestRedact(t *testing.T) {
	h, _ := os.Hostname()
	in := "host " + h + " mac aa:bb:cc:dd:ee:ff ip 192.168.1.20 lo 127.0.0.1 uuid 123e4567-e89b-12d3-a456-426614174000 time 12:34:56 v6 fe80::1:2:3:4"
	out := Redact(in)
	for _, leak := range []string{"aa:bb:cc", "192.168", "123e4567", "fe80::"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q leaked: %s", leak, out)
		}
	}
	if len(h) > 1 && strings.Contains(out, " "+h+" ") {
		t.Errorf("hostname leaked: %s", out)
	}
	if !strings.Contains(out, "127.0.0.1") || !strings.Contains(out, "12:34:56") {
		t.Errorf("over-redacted: %s", out)
	}
	if got := replaceWord("ACPI table al", "al", "[user]"); got != "ACPI table [user]" {
		t.Errorf("replaceWord = %q", got)
	}
}
