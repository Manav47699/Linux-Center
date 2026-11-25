package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// healthPage is the "is my computer OK?" page: security status, failed
// services, errors from this boot, startup time and a help report.
type healthPage struct {
	a    *App
	list widget.List

	loaded  bool
	loading bool
	st      healthState
	failed  []*failedRow
	errs    []*errRow
	slow    []*slowRow
	refresh widget.Clickable

	firewallRow, reportRow widget.Clickable

	// failedCount feeds the sidebar badge and alerts the Overview banner;
	// both are refreshed in the background even while the page isn't open.
	failedCount int
	alerts      []string
}

type healthState struct {
	sb      sys.SecureBoot
	enc     sys.Encryption
	hsi     string
	fw      sys.FirewallState
	taint   []string
	boot    sys.BootTimes
	bootOK  bool
	slow    []sys.SlowUnit
	failed  []sys.FailedUnit
	errs    []sys.ErrorGroup
	isPi    bool
	pi      sys.PiThrottle
	lockdwn string
}

type failedRow struct {
	u                     sys.FailedUnit
	restart, log, dismiss widget.Clickable
	busy                  bool
}

type errRow struct {
	g     sys.ErrorGroup
	click widget.Clickable
}

type slowRow struct {
	u   sys.SlowUnit
	off widget.Clickable
}

func newHealthPage(a *App) Page {
	p := &healthPage{a: a}
	go p.watchFailed()
	return p
}

func (p *healthPage) Title() string { return "Health & security" }
func (p *healthPage) Subtitle() string {
	return "Problems, security status, startup time and help reports"
}
func (p *healthPage) Icon() *widget.Icon { return ui.IcShield }
func (p *healthPage) Keywords() string {
	return "health security secure boot encryption luks firmware hsi failed services errors journal log crash problems startup boot time slow report help forum troubleshoot taint raspberry pi under-voltage throttle"
}

// Badge is shown next to the page in the sidebar.
func (p *healthPage) Badge() int { return p.failedCount }

func (p *healthPage) watchFailed() {
	var driveAlerts []string
	for i := 0; ; i++ {
		// Drive health changes slowly; check it every ten minutes.
		if i%5 == 0 {
			driveAlerts = nil
			if hs, err := sys.DriveHealths(); err == nil {
				for _, h := range hs {
					if h.State == sys.HealthFailing {
						driveAlerts = append(driveAlerts, h.Title+" may be failing. Back up your files")
					}
				}
			}
		}
		alerts := append([]string(nil), driveAlerts...)
		if sys.IsRaspberryPi() && sys.ReadPiThrottle().UnderVoltNow {
			alerts = append(alerts, "The power supply is too weak for this Raspberry Pi")
		}
		n := len(sys.FailedUnits())
		if n == 1 {
			alerts = append(alerts, "A background service has failed")
		} else if n > 1 {
			alerts = append(alerts, fmt.Sprintf("%d background services have failed", n))
		}
		p.a.Post(func() { p.failedCount, p.alerts = n, alerts })
		time.Sleep(2 * time.Minute)
	}
}

// Alerts lists problems worth showing on the Overview.
func (p *healthPage) Alerts() []string { return p.alerts }

func (p *healthPage) Show() { p.load() }

func (p *healthPage) Tick() {}

func (p *healthPage) load() {
	if p.loading {
		return
	}
	p.loading = true
	Async(p.a, func() healthState {
		var s healthState
		s.sb = sys.SecureBootState()
		s.enc = sys.DiskEncryption()
		s.hsi = sys.HostSecurityID()
		s.fw = sys.ReadFirewall()
		s.taint = sys.KernelTaint()
		s.lockdwn = sys.KernelLockdown()
		s.boot, s.bootOK = sys.ReadBootTimes()
		s.slow = sys.SlowestUnits(5)
		s.failed = sys.FailedUnits()
		s.errs = sys.BootErrors(8)
		if s.isPi = sys.IsRaspberryPi(); s.isPi {
			s.pi = sys.ReadPiThrottle()
		}
		return s
	}, func(s healthState) {
		p.loading, p.loaded = false, true
		p.st = s
		p.failedCount = len(s.failed)
		p.failed = p.failed[:0]
		for _, u := range s.failed {
			p.failed = append(p.failed, &failedRow{u: u})
		}
		p.errs = p.errs[:0]
		for _, g := range s.errs {
			p.errs = append(p.errs, &errRow{g: g})
		}
		p.slow = p.slow[:0]
		for _, u := range s.slow {
			p.slow = append(p.slow, &slowRow{u: u})
		}
	})
}

func (p *healthPage) handle(gtx C) {
	a := p.a
	if p.refresh.Clicked(gtx) {
		p.load()
	}
	if p.firewallRow.Clicked(gtx) {
		for _, pg := range a.pages {
			if _, ok := pg.(*firewallPage); ok {
				a.Navigate(pg)
			}
		}
	}
	if p.reportRow.Clicked(gtx) {
		p.reportDialog()
	}
	for _, r := range p.failed {
		r := r
		svc := r.u.Service
		if r.restart.Clicked(gtx) && !r.busy {
			r.busy = true
			a.Do(svc.Unit+" restarted", func() error { return sys.ServiceAction(svc, "restart") }, func(error) { r.busy = false; p.load() })
		}
		if r.dismiss.Clicked(gtx) && !r.busy {
			r.busy = true
			a.Do("", func() error { return sys.ResetFailed(svc) }, func(error) { r.busy = false; p.load() })
		}
		if r.log.Clicked(gtx) {
			p.logDialog(r.u)
		}
	}
	for _, r := range p.errs {
		if r.click.Clicked(gtx) {
			g := r.g
			msg := g.Sample
			if g.Hint != "" {
				msg = g.Hint + "\n\nMost recent message:\n" + g.Sample
			}
			a.Dialog(&ui.Dialog{Title: g.Source, Message: msg, ConfirmText: "Close", CancelText: "-", Width: 520, OnConfirm: func() bool { return true }})
		}
	}
	for _, r := range p.slow {
		if r.off.Clicked(gtx) {
			unit := r.u.Unit
			a.Confirm("Turn off "+strings.TrimSuffix(unit, ".service")+"?",
				"This service only makes startup wait until the network is connected. Desktops and laptops rarely need it. Apps still get the network as soon as it's up. You can turn it back on from the Services page.",
				"Turn off", false, func() {
					a.Do("Startup won't wait for the network any more", func() error {
						return sys.ServiceAction(sys.Service{Unit: unit}, "disable")
					}, func(error) { p.load() })
				})
		}
	}
}

func (p *healthPage) logDialog(u sys.FailedUnit) {
	a := p.a
	var text string
	var list widget.List
	list.Axis = layout.Vertical
	d := &ui.Dialog{Title: u.Unit, Message: u.Why, ConfirmText: "Close", CancelText: "-", Width: 640, OnConfirm: func() bool { return true }}
	d.Body = func(gtx C) D {
		if text == "" {
			return a.th.Spinner(gtx, 20)
		}
		return logView(gtx, a.th, &list, text, 320)
	}
	a.Dialog(d)
	Async(a, func() string {
		out := sys.UnitLog(u.Service, 40)
		if out == "" {
			out = "No log lines are visible to your account for this service."
		}
		return out
	}, func(s string) { text = s })
}

// logView shows multi-line text in a scrollable, fixed-height box.
func logView(gtx C, th *ui.Theme, list *widget.List, text string, height unit.Dp) D {
	lines := strings.Split(text, "\n")
	gtx.Constraints.Max.Y = gtx.Dp(height)
	gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return th.Card(gtx, func(gtx C) D {
		return layout.UniformInset(ui.S3).Layout(gtx, func(gtx C) D {
			l := material.List(th.Theme, list)
			styleScrollbar(&l, th)
			return l.Layout(gtx, len(lines), func(gtx C, i int) D {
				return th.Text(ui.TSmall, th.P.Text, lines[i]).Layout(gtx)
			})
		})
	})
}

func (p *healthPage) reportDialog() {
	a := p.a
	var full string
	redact := widget.Bool{Value: true}
	var list widget.List
	list.Axis = layout.Vertical
	var copyBtn, saveBtn widget.Clickable
	current := func() string {
		if redact.Value {
			return sys.Redact(full)
		}
		return full
	}
	cached, cachedFor := "", -1
	text := func() string {
		k := 0
		if redact.Value {
			k = 1
		}
		if k != cachedFor {
			cached, cachedFor = current(), k
		}
		return cached
	}
	d := &ui.Dialog{Title: "Help report",
		Message:     "A summary of your system to paste into a help forum or bug report. Nothing is sent anywhere.",
		ConfirmText: "Done", CancelText: "-", Width: 680, OnConfirm: func() bool { return true }}
	d.Body = func(gtx C) D {
		th := a.th
		if full == "" {
			return layout.Inset{Top: ui.S3}.Layout(gtx, func(gtx C) D { return th.Loading(gtx, "Collecting details…") })
		}
		redact.Update(gtx)
		if copyBtn.Clicked(gtx) {
			gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text()))})
			a.Toast("Report copied")
		}
		if saveBtn.Clicked(gtx) {
			s := text()
			a.Do("", func() error {
				path, err := saveReport(s)
				if err == nil {
					a.Post(func() { a.Toast("Saved to " + path) })
				}
				return err
			}, nil)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcVisibilityOff, Title: "Hide personal details",
					Subtitle: "Masks your name, computer name, network names and addresses", Wrap: true,
					Trailing: func(gtx C) D { return th.Switch(gtx, &redact) }})
			}),
			layout.Rigid(func(gtx C) D { return logView(gtx, th, &list, text(), 300) }),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: ui.S3}.Layout(gtx, func(gtx C) D {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(th.Button(&copyBtn, "Copy", ui.Primary).WithIcon(ui.IcCopy).Layout),
						layout.Rigid(ui.Spacer(8, 0)),
						layout.Rigid(th.Button(&saveBtn, "Save as file", ui.Secondary).WithIcon(ui.IcFile).Layout),
					)
				})
			}),
		)
	}
	a.Dialog(d)
	Async(a, func() string { return sys.BuildReport(version, false) }, func(s string) { full = s })
}

func saveReport(text string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Documents")
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = home
	}
	path := filepath.Join(dir, "linux-centre-report-"+time.Now().Format("2006-01-02-1504")+".txt")
	return path, os.WriteFile(path, []byte(text), 0o600)
}

func (p *healthPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	p.handle(gtx)
	action := func(gtx C) D {
		return th.Button(&p.refresh, "Check again", ui.Secondary).WithIcon(ui.IcRefresh).WithBusy(p.loading).Layout(gtx)
	}
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Checking your computer…") })
	}
	s := p.st
	good := func(txt string) W {
		return func(gtx C) D { return th.Badge(gtx, txt, th.P.Success, ui.WithAlpha(th.P.Success, 0x22)) }
	}
	warn := func(txt string) W {
		return func(gtx C) D { return th.Badge(gtx, txt, th.P.Warning, ui.WithAlpha(th.P.Warning, 0x22)) }
	}
	neutral := func(txt string) W {
		return func(gtx C) D { return th.Badge(gtx, txt, th.P.TextMuted, th.P.SurfaceAlt) }
	}

	var blocks []W

	// --- Problems -------------------------------------------------------
	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Problems") })
	if s.isPi && s.pi.Known && (s.pi.AnyNow() || s.pi.AnySeen()) {
		blocks = append(blocks, func(gtx C) D { return layout.Inset{Bottom: ui.S3}.Layout(gtx, p.piCard) })
	}
	if len(p.failed) == 0 {
		blocks = append(blocks, func(gtx C) D {
			return th.List(gtx, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcCheckCircle, IconColor: th.P.Success, Title: "All services are running",
					Subtitle: "No background service has failed since you started the computer", Wrap: true})
			})
		})
	} else {
		blocks = append(blocks, func(gtx C) D {
			rows := make([]W, len(p.failed))
			for i, r := range p.failed {
				r := r
				rows[i] = func(gtx C) D { return p.failedRow(gtx, r) }
			}
			return th.List(gtx, rows...)
		})
	}

	if len(p.errs) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Errors since startup") }, func(gtx C) D {
			rows := make([]W, len(p.errs))
			for i, r := range p.errs {
				r := r
				rows[i] = func(gtx C) D {
					g := r.g
					sub := g.Hint
					if sub == "" {
						sub = g.Sample
					}
					trail := warn(fmt.Sprintf("%d×", g.Count))
					ic, col := ui.IcWarning, th.P.Warning
					if g.Harmless {
						trail, ic, col = neutral("Usually harmless"), ui.IcInfo, th.P.TextMuted
					}
					return th.Row(gtx, ui.Row{Icon: ic, IconColor: col, Title: g.Source, Subtitle: sub, Wrap: true,
						Click: &r.click, Trailing: trail})
				}
			}
			return th.List(gtx, rows...)
		})
	}

	// --- Security -------------------------------------------------------
	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Security") }, func(gtx C) D {
		var rows []W
		switch s.sb {
		case sys.SecureBootOn:
			rows = append(rows, statusRow(th, ui.IcShield, "Secure Boot", "Only signed software can start the computer", good("On")))
		case sys.SecureBootOff:
			rows = append(rows, statusRow(th, ui.IcShield, "Secure Boot",
				"Can be turned on in your BIOS/UEFI settings. Some drivers (such as NVIDIA's) then need an extra step", neutral("Off")))
		case sys.SecureBootNoUEFI:
			rows = append(rows, statusRow(th, ui.IcShield, "Secure Boot", "This computer starts in legacy BIOS mode, which doesn't have Secure Boot", neutral("Not available")))
		}
		if s.enc.Known {
			sub, badge := "If this computer is lost or stolen, your files can be read by plugging the drive into another computer", warn("Not encrypted")
			switch {
			case s.enc.Root && s.enc.Home:
				sub, badge = "Your files can't be read without your disk password", good("Encrypted")
			case s.enc.Home:
				sub, badge = "Your home folder is encrypted; the system folders aren't", good("Home encrypted")
			}
			rows = append(rows, statusRow(th, ui.IcLock, "Disk encryption", sub, badge))
		}
		rows = append(rows, func(gtx C) D {
			sub, badge := "No firewall is installed", warn("Missing")
			switch {
			case s.fw.Kind != sys.FirewallNone && s.fw.Enabled:
				sub, badge = "Blocks connections from other devices that you haven't allowed", good("On")
			case s.fw.Kind != sys.FirewallNone:
				sub, badge = "Installed but switched off", warn("Off")
			}
			return th.Row(gtx, ui.Row{Icon: ui.IcFirewall, Title: "Firewall", Subtitle: sub, Wrap: true, Click: &p.firewallRow, Chevron: true, Trailing: badge})
		})
		if lvl, issues := sys.HSILevel(s.hsi); lvl >= 0 {
			sub := map[int]string{
				0: "The firmware is missing protections that fwupd checks for. This is common on consumer laptops",
				1: "Basic protections are in place",
				2: "Good protection against common firmware attacks",
				3: "Strong protection",
				4: "Very strong protection",
				5: "Very strong protection",
			}[lvl]
			if issues {
				sub += ". Some protections are switched off while the system is running"
			}
			b := neutral(fmt.Sprintf("Level %d of 5", lvl))
			if lvl >= 2 {
				b = good(fmt.Sprintf("Level %d of 5", lvl))
			}
			rows = append(rows, statusRow(th, ui.IcFirmware, "Firmware security", sub, b))
		}
		if len(s.taint) > 0 {
			rows = append(rows, statusRow(th, ui.IcInfo, "Kernel notes", "Because "+strings.Join(s.taint, "; ")+". Bug reports may ask about this", nil))
		}
		return th.List(gtx, rows...)
	})

	// --- Startup --------------------------------------------------------
	if s.bootOK {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Startup") }, func(gtx C) D {
			b := s.boot
			var parts []string
			add := func(name string, d time.Duration) {
				if d > 0 {
					parts = append(parts, fmt.Sprintf("%s %s", name, secs(d)))
				}
			}
			add("firmware", b.Firmware)
			add("boot loader", b.Loader)
			add("kernel", b.Kernel)
			add("initrd", b.Initrd)
			add("system", b.Userspace)
			rows := []W{func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcTimer, Title: "Startup took " + secs(b.Total),
					Subtitle: strings.Join(parts, " · ") + ". Firmware time is spent before Linux starts", Wrap: true})
			}}
			for _, r := range p.slow {
				r := r
				rows = append(rows, func(gtx C) D {
					sub := "Slowest at startup"
					var trail W = th.Value(secs(r.u.Time))
					if r.u.SafeToDisable {
						sub = "Took " + secs(r.u.Time) + ", only to wait for the network. Usually safe to turn off"
						trail = th.Button(&r.off, "Turn off", ui.Secondary).WithSmall().Layout
					}
					return th.Row(gtx, ui.Row{Icon: ui.IcServices, Title: strings.TrimSuffix(r.u.Unit, ".service"), Subtitle: sub, Wrap: true, Trailing: trail})
				})
			}
			return th.List(gtx, rows...)
		})
	}

	if s.isPi && s.pi.Known && !(s.pi.AnyNow() || s.pi.AnySeen()) {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Raspberry Pi") }, p.piCard)
	}

	// --- Help -----------------------------------------------------------
	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Get help") }, func(gtx C) D {
		return th.List(gtx, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcDoc, Title: "Create a help report",
				Subtitle: "A summary to paste when asking for help on a forum. You can see everything before you copy it", Wrap: true,
				Click: &p.reportRow, Chevron: true})
		})
	})
	return a.Content(gtx, p, &p.list, action, blocks...)
}

func (p *healthPage) failedRow(gtx C, r *failedRow) D {
	th := p.a.th
	u := r.u
	title := u.Description
	if title == "" || title == u.Unit {
		title = strings.TrimSuffix(u.Unit, ".service")
	}
	sub := u.Why + " (" + u.Unit
	if u.User {
		sub += ", your account"
	}
	sub += ")"
	return th.Row(gtx, ui.Row{Icon: ui.IcError, IconColor: th.P.Danger, Title: title, Subtitle: sub, Wrap: true,
		Trailing: func(gtx C) D { return th.Badge(gtx, "Failed", th.P.Danger, ui.WithAlpha(th.P.Danger, 0x22)) },
		Below: func(gtx C) D {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(th.Button(&r.restart, "Try again", ui.Secondary).WithIcon(ui.IcRestart).WithSmall().WithBusy(r.busy).Layout),
				layout.Rigid(ui.Spacer(8, 0)),
				layout.Rigid(th.Button(&r.log, "Show log", ui.Ghost).WithIcon(ui.IcDoc).WithSmall().Layout),
				layout.Rigid(ui.Spacer(8, 0)),
				layout.Rigid(th.Button(&r.dismiss, "Dismiss", ui.Ghost).WithSmall().Layout),
			)
		}})
}

func (p *healthPage) piCard(gtx C) D {
	th := p.a.th
	pi := p.st.pi
	var rows []W
	switch {
	case pi.UnderVoltNow:
		rows = append(rows, statusRow(th, ui.IcBolt, "Power supply is too weak",
			"The Pi isn't getting enough power right now, which slows it down and can corrupt the SD card. Use the official power supply or a shorter, thicker cable",
			func(gtx C) D { return th.Badge(gtx, "Now", th.P.Danger, ui.WithAlpha(th.P.Danger, 0x22)) }))
	case pi.UnderVoltSeen:
		rows = append(rows, statusRow(th, ui.IcBolt, "Power dipped since startup",
			"The supply couldn't keep up at some point. If it keeps happening, try a better power supply or cable",
			func(gtx C) D { return th.Badge(gtx, "Earlier", th.P.Warning, ui.WithAlpha(th.P.Warning, 0x22)) }))
	default:
		rows = append(rows, statusRow(th, ui.IcBolt, "Power supply", "No under-voltage since startup",
			func(gtx C) D { return th.Badge(gtx, "OK", th.P.Success, ui.WithAlpha(th.P.Success, 0x22)) }))
	}
	switch {
	case pi.ThrottledNow || pi.HotNow || pi.CappedNow:
		rows = append(rows, statusRow(th, ui.IcThermo, "Running slower to stay cool",
			fmt.Sprintf("%.0f °C. A heatsink or fan helps", pi.TempC),
			func(gtx C) D { return th.Badge(gtx, "Throttled", th.P.Warning, ui.WithAlpha(th.P.Warning, 0x22)) }))
	case pi.ThrottledSeen || pi.HotSeen || pi.CappedSeen:
		rows = append(rows, statusRow(th, ui.IcThermo, "Slowed down earlier", fmt.Sprintf("Now %.0f °C", pi.TempC), nil))
	default:
		rows = append(rows, statusRow(th, ui.IcThermo, "Temperature", fmt.Sprintf("%.0f °C, running at full speed", pi.TempC), nil))
	}
	return th.List(gtx, rows...)
}

func statusRow(th *ui.Theme, ic *widget.Icon, title, sub string, trailing W) W {
	return func(gtx C) D {
		return th.Row(gtx, ui.Row{Icon: ic, Title: title, Subtitle: sub, Wrap: true, Trailing: trailing})
	}
}

func secs(d time.Duration) string {
	if d >= time.Minute {
		return fmt.Sprintf("%d min %d s", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%.1f s", d.Seconds())
}
