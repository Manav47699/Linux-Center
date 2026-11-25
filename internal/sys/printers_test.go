package sys

import "testing"

func TestParsePrinters(t *testing.T) {
	p := "printer Office is idle.  enabled since Mon 01 Jan\nprinter Home now printing Home-7.  enabled since x\n\tPrinting page 1\nprinter Old disabled since x -\n\tPaused\nsystem default destination: Home\n"
	v := "device for Office: ipp://10.0.0.5/ipp/print\ndevice for Home: dnssd://HP%20Laser._ipp._tcp.local/\n"
	o := "Home-7 alice 1024 Mon 01 Jan\nOffice-3 bob 2048 x\n"
	pr := parsePrinters(p, v, o)
	if len(pr) != 3 {
		t.Fatalf("got %+v", pr)
	}
	if pr[0].URI != "ipp://10.0.0.5/ipp/print" || pr[0].Default || len(pr[0].Jobs) != 1 {
		t.Errorf("office = %+v", pr[0])
	}
	if !pr[1].Default || pr[1].State != "printing" || pr[1].Message != "Printing page 1" || pr[1].Jobs[0].ID != "Home-7" {
		t.Errorf("home = %+v", pr[1])
	}
	if pr[2].State != "disabled" {
		t.Errorf("old = %+v", pr[2])
	}
}

func TestParseLpinfo(t *testing.T) {
	out := `Device: uri = ipp
        class = network
        info = Internet Printing Protocol (ipp)
Device: uri = dnssd://HP%20LaserJet%20M15._ipp._tcp.local/?uuid=1
        class = network
        info = HP LaserJet M15
        make-and-model = HP LaserJet M15
Device: uri = usb://Brother/HL-L2350DW?serial=X
        class = direct
        info = Unknown
Device: uri = serial:/dev/ttyS0?baud=115200
        class = serial
        info = Serial Port #1
`
	f := parseLpinfo(out)
	if len(f) != 2 || f[0].Title != "HP LaserJet M15" || f[1].Kind != "direct" || f[1].Title != "Brother" {
		t.Errorf("got %+v", f)
	}
	if QueueName("HP LaserJet (Office) #2") != "HP_LaserJet_Office_2" {
		t.Errorf("queue = %s", QueueName("HP LaserJet (Office) #2"))
	}
	if u, err := PrinterAddress("192.168.1.20"); err != nil || u != "ipp://192.168.1.20/ipp/print" {
		t.Errorf("addr = %s %v", u, err)
	}
	if _, err := PrinterAddress("x; rm -rf"); err == nil {
		t.Error("bad address accepted")
	}
}

func TestSnapshotParsers(t *testing.T) {
	sn := parseSnapperJSON(`{"root":[{"number":0,"date":"","description":"current"},{"number":5,"date":"2026-11-01 10:00:00","description":"before update"}]}`)
	if len(sn) != 1 || sn[0].ID != "5" || sn[0].When.Day() != 1 {
		t.Errorf("snapper = %+v", sn)
	}
	ts := parseTimeshiftList("Num     Name                 Tags  Description\n------------------------------\n0    >  2026-05-01_10-00-01  O     Before update\n1    >  2026-05-02_10-00-01  D\n")
	if len(ts) != 2 || ts[0].Description != "Before update" || ts[1].When.Day() != 2 {
		t.Errorf("timeshift = %+v", ts)
	}
}

func TestDriversAndKernels(t *testing.T) {
	out := `== /sys/devices/pci0000:00/0000:00:01.0/0000:01:00.0 ==
modalias : pci:v000010DEd00001F99sv
vendor   : NVIDIA Corporation
model    : TU117M
driver   : nvidia-driver-470 - distro non-free
driver   : nvidia-driver-535 - distro non-free recommended
driver   : nvidia-driver-535-server - distro non-free
driver   : xserver-xorg-video-nouveau - distro free builtin
`
	d := parseUbuntuDrivers(out)
	if len(d) != 1 || d[0].Model != "TU117M" || d[0].Options[0].Package != "nvidia-driver-535" || !d[0].Options[0].Recommended {
		t.Fatalf("got %+v", d)
	}
	for _, o := range d[0].Options {
		if o.Package == "xserver-xorg-video-nouveau" && (!o.Free || o.Note != "built in") {
			t.Errorf("nouveau = %+v", o)
		}
	}

	cfg := `menuentry 'Ubuntu' --class ubuntu $menuentry_id_option 'gnulinux-simple-abc' {
	linux /boot/vmlinuz-6.17.0-35-generic
}
submenu 'Advanced options for Ubuntu' $menuentry_id_option 'gnulinux-advanced-abc' {
	menuentry 'Ubuntu, with Linux 6.17.0-35-generic' --class ubuntu $menuentry_id_option 'gnulinux-6.17.0-35-generic-advanced-abc' {
		linux /boot/vmlinuz-6.17.0-35-generic
	}
	menuentry 'Ubuntu, with Linux 6.14.0-1-generic (recovery mode)' $menuentry_id_option 'gnulinux-6.14.0-1-generic-recovery-abc' {
	}
	menuentry 'Ubuntu, with Linux 6.14.0-1-generic' $menuentry_id_option 'gnulinux-6.14.0-1-generic-advanced-abc' {
	}
}
menuentry 'UEFI Firmware Settings' $menuentry_id_option 'uefi-firmware' {
}`
	if id := findGrubEntry(cfg, "6.14.0-1-generic"); id != "gnulinux-advanced-abc>gnulinux-6.14.0-1-generic-advanced-abc" {
		t.Errorf("grub id = %q", id)
	}
	if id := findGrubEntry(cfg, "9.9"); id != "" {
		t.Errorf("missing kernel = %q", id)
	}
	if id := findBootctlEntry(`[{"id":"arch-lts.conf","version":"6.6.1-lts"},{"id":"arch.conf","version":"6.17.1-arch1"}]`, "6.6.1-lts"); id != "arch-lts.conf" {
		t.Errorf("bootctl = %q", id)
	}
	if !versionLess("6.9.0-1-generic", "6.17.0-35-generic") || versionLess("6.17.0-35", "6.17.0-4") {
		t.Error("versionLess")
	}
}
