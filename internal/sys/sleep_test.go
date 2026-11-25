package sys

import (
	"bufio"
	"strings"
	"testing"
	"time"
)

func TestParseBracketList(t *testing.T) {
	cur, all := parseBracketList("[s2idle] deep")
	if cur != "s2idle" || len(all) != 2 || all[1] != "deep" {
		t.Errorf("got %q %v", cur, all)
	}
}

func TestSleepDrain(t *testing.T) {
	journal := "1000.0 host kernel: PM: suspend entry (deep)\n" +
		"8200.5 host kernel: PM: suspend exit\n" +
		"9000 host systemd-sleep[1]: Entering sleep state 'suspend'...\n" +
		"9100 host systemd-sleep[1]: System returned from sleep state.\n" +
		"9200.4 host systemd-sleep[2]: Performing sleep operation 'suspend'...\n" +
		"9300.5 host systemd-sleep[2]: System returned from sleep operation 'suspend'.\n"
	p := parseSleepPeriods(journal)
	if len(p) != 3 || p[0][1].Sub(p[0][0]) != 7200*time.Second {
		t.Fatalf("periods = %v", p)
	}
	hist := parseChargeHistory(bufio.NewScanner(strings.NewReader("900\t80.000\tdischarging\n8300\t76.000\tdischarging\nbad line\n")))
	from, ok1 := chargeAt(hist, p[0][0], false)
	to, ok2 := chargeAt(hist, p[0][1], true)
	if !ok1 || !ok2 || from != 80 || to != 76 {
		t.Fatalf("from %v %v to %v %v", from, ok1, to, ok2)
	}
	d := SleepDrain{Start: p[0][0], End: p[0][1], FromPct: from, ToPct: to}
	if d.PerHour() != 2 {
		t.Errorf("per hour = %v", d.PerHour())
	}
	// No reading near the time: unknown rather than a wrong number.
	if _, ok := chargeAt(hist, time.Unix(100000, 0), true); ok {
		t.Error("reading far away should not count")
	}
}

func TestParseACPIWakeup(t *testing.T) {
	in := "Device\tS-state\t  Status   Sysfs node\nXHC\t  S3\t*enabled   pci:0000:00:14.0\nRP01\t  S4\t*disabled\nLID0\t  S3\t*enabled   platform:PNP0C0D:00\n"
	d := parseACPIWakeup(in)
	if len(d) != 3 || d[0].Title != "USB ports" || !d[0].Enabled || d[1].Enabled || d[1].Title != "PCIe device (RP01)" {
		t.Errorf("got %+v", d)
	}
}

func TestParseProcSwaps(t *testing.T) {
	in := "Filename\t\t\t\tType\t\tSize\t\tUsed\t\tPriority\n/swap.img                               file\t\t4194300\t\t280\t\t-2\n/dev/zram0                              partition\t8388604\t\t0\t\t100\n"
	s := parseProcSwaps(in)
	if len(s) != 2 || s[0].Type != "file" || s[0].Size != 4194300*1024 || s[1].Type != "zram" {
		t.Errorf("got %+v", s)
	}
}

func TestHibernateBlockers(t *testing.T) {
	gb := uint64(1 << 30)
	if b := hibernateBlockers(16*gb, 20*gb, "none", "root=/dev/x resume=UUID=y", true); len(b) != 0 {
		t.Errorf("ready system reported %v", b)
	}
	b := hibernateBlockers(16*gb, 4*gb, "integrity", "root=/dev/x", true)
	if len(b) != 3 {
		t.Errorf("expected lockdown, size and resume problems, got %v", b)
	}
	if b := hibernateBlockers(16*gb, 0, "none", "", true); len(b) != 1 || !strings.Contains(b[0], "no swap") {
		t.Errorf("no swap: %v", b)
	}
}
