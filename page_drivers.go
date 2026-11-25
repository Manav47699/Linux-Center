package main

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type driverOptRow struct {
	dev     sys.DriverDevice
	opt     sys.DriverOption
	install widget.Clickable
	remove  widget.Clickable
}

type kernelRow struct {
	k    sys.Kernel
	once widget.Clickable
}

type driversPage struct {
	a    *App
	list widget.List

	loaded  bool
	backend sys.DriverSource
	devices []sys.DriverDevice
	opts    []*driverOptRow
	drvErr  error
	kernels []*kernelRow
	loader  sys.BootLoader
	busy    bool
	sbOn    bool
}

func newDriversPage(a *App) Page { return &driversPage{a: a} }

func (p *driversPage) Title() string { return "Drivers & kernels" }
func (p *driversPage) Subtitle() string {
	return "Extra hardware drivers and which Linux kernel starts"
}
func (p *driversPage) Icon() *widget.Icon { return ui.IcBuild }
func (p *driversPage) Keywords() string {
	return "driver drivers nvidia proprietary broadcom wifi additional kernel boot grub older previous rollback systemd-boot"
}

func (p *driversPage) Show() { p.load() }
func (p *driversPage) Tick() {}

func (p *driversPage) load() {
	type st struct {
		be     sys.DriverSource
		devs   []sys.DriverDevice
		err    error
		ks     []sys.Kernel
		loader sys.BootLoader
		sb     bool
	}
	Async(p.a, func() st {
		var s st
		s.be = sys.DriverBackend()
		s.devs, s.err = sys.AdditionalDrivers()
		s.ks = sys.InstalledKernels()
		s.loader = sys.DetectBootLoader()
		s.sb = sys.SecureBootState() == sys.SecureBootOn
		return s
	}, func(s st) {
		p.loaded = true
		p.backend, p.devices, p.drvErr, p.loader, p.sbOn = s.be, s.devs, s.err, s.loader, s.sb
		p.opts = p.opts[:0]
		for _, d := range s.devs {
			for _, o := range d.Options {
				p.opts = append(p.opts, &driverOptRow{dev: d, opt: o})
			}
		}
		p.kernels = p.kernels[:0]
		for _, k := range s.ks {
			p.kernels = append(p.kernels, &kernelRow{k: k})
		}
	})
}

func (p *driversPage) installDialog(pkg string) {
	a := p.a
	var lines []string
	finished, failed := false, false
	var list widget.List
	list.Axis = layout.Vertical
	d := &ui.Dialog{Title: "Installing " + pkg, Message: "This downloads the driver and can take several minutes. Keep the computer plugged in.",
		ConfirmText: "Close", CancelText: "-", Width: 640}
	d.OnConfirm = func() bool { return finished }
	d.Body = func(gtx C) D {
		th := a.th
		txt := strings.Join(lines, "\n")
		if txt == "" {
			txt = "Waiting for permission…"
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return logView(gtx, th, &list, txt, 280) }),
			layout.Rigid(func(gtx C) D {
				msg := "Working…"
				switch {
				case finished && failed:
					msg = "The install didn't finish. Nothing was switched over, so the computer keeps using its current driver."
				case finished:
					msg = "Done. Restart the computer to start using the new driver."
					if p.sbOn {
						msg += " Secure Boot is on: if a blue \"MOK management\" screen appears at startup, choose Enroll MOK and type the password you were asked for."
					}
				}
				return layout.Inset{Top: ui.S3}.Layout(gtx, th.Muted(msg).Layout)
			}),
		)
	}
	a.Dialog(d)
	p.busy = true
	go func() {
		err := sys.InstallDriver(pkg, func(l string) {
			a.Post(func() {
				lines = append(lines, l)
				if len(lines) > 400 {
					lines = lines[len(lines)-400:]
				}
				list.Position.First = len(lines)
			})
		})
		a.Post(func() {
			finished, failed, p.busy = true, err != nil, false
			if err != nil {
				lines = append(lines, "", "Error: "+err.Error())
			}
			p.load()
		})
	}()
}

func (p *driversPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	for _, r := range p.opts {
		r := r
		if r.install.Clicked(gtx) && !p.busy {
			msg := "Linux Centre will install " + r.opt.Package + " using your distribution's own packages."
			if p.sbOn {
				msg += " Secure Boot is on, so you may be asked to set a one-time password and confirm it on a blue screen when the computer restarts."
			}
			a.Confirm("Install "+r.opt.Package+"?", msg, "Install", false, func() { p.installDialog(r.opt.Package) })
		}
		if r.remove.Clicked(gtx) && !p.busy {
			pkg := r.opt.Package
			a.Confirm("Remove "+pkg+"?", "The computer goes back to the open-source driver after a restart.", "Remove", true, func() {
				p.busy = true
				a.Do(pkg+" removed. Restart to finish", func() error { return sys.RemoveDriver(pkg) }, func(error) { p.busy = false; p.load() })
			})
		}
	}
	for _, r := range p.kernels {
		if r.once.Clicked(gtx) {
			v := r.k.Version
			a.Confirm("Start with Linux "+v+" next time?",
				"Only the next start uses it. After that the computer goes back to the newest kernel, so this is safe to try.",
				"Use next time", false, func() {
					a.Do("The next start will use Linux "+v, func() error { return sys.BootOnce(v) }, nil)
				})
		}
	}
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Checking your hardware…") })
	}
	var blocks []W
	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Additional drivers") }, func(gtx C) D {
		var rows []W
		switch {
		case p.backend == sys.DriversNone:
			rows = append(rows, statusRow(th, ui.IcInfo, "Not available on this distribution",
				"Driver installs are supported on Ubuntu and its relatives, Fedora and Arch.", nil))
		case p.drvErr != nil:
			rows = append(rows, statusRow(th, ui.IcWarning, "Couldn't check for drivers", p.drvErr.Error(), nil))
		case len(p.opts) == 0:
			rows = append(rows, statusRow(th, ui.IcCheckCircle, "No extra drivers needed",
				"All your hardware works with the drivers that come with Linux.", nil))
		}
		for _, r := range p.opts {
			r := r
			rows = append(rows, func(gtx C) D {
				o := r.opt
				sub := joinNonEmpty(" · ", strings.TrimSpace(r.dev.Vendor+" "+r.dev.Model), o.Note)
				if o.Free {
					sub = joinNonEmpty(" · ", sub, "open source")
				}
				var trail W
				switch {
				case o.Installed && o.Note == "built in":
					trail = func(gtx C) D { return th.Badge(gtx, "In use", th.P.Success, ui.WithAlpha(th.P.Success, 0x22)) }
				case o.Installed:
					trail = func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return th.Badge(gtx, "Installed", th.P.Success, ui.WithAlpha(th.P.Success, 0x22)) }),
							layout.Rigid(ui.Spacer(8, 0)),
							layout.Rigid(th.Button(&r.remove, "Remove", ui.Ghost).WithSmall().Layout))
					}
				case o.Note == "built in":
					trail = nil
				default:
					kind := ui.Secondary
					if o.Recommended {
						kind = ui.Primary
					}
					trail = th.Button(&r.install, "Install", kind).WithSmall().WithBusy(p.busy).Layout
				}
				title := o.Package
				if o.Recommended {
					title += " (recommended)"
				}
				return th.Row(gtx, ui.Row{Icon: ui.IcBuild, Title: title, Subtitle: sub, Wrap: true, Trailing: trail})
			})
		}
		return th.List(gtx, rows...)
	})

	if len(p.kernels) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Linux kernels") }, func(gtx C) D {
			var rows []W
			if v := sys.PendingRestartKernel(kernelsOf(p.kernels)); v != "" {
				rows = append(rows, statusRow(th, ui.IcRestart, "Restart to use Linux "+v, "A newer kernel was installed by an update.",
					func(gtx C) D { return th.Badge(gtx, "Update waiting", th.P.Accent, th.P.AccentSoft) }))
			}
			for _, r := range p.kernels {
				r := r
				rows = append(rows, func(gtx C) D {
					var trail W
					sub := "Installed"
					switch {
					case r.k.Running:
						sub = "Running now"
						trail = func(gtx C) D { return th.Badge(gtx, "In use", th.P.Success, ui.WithAlpha(th.P.Success, 0x22)) }
					case p.loader != sys.BootUnknown:
						trail = th.Button(&r.once, "Use next time", ui.Secondary).WithSmall().Layout
					}
					return th.Row(gtx, ui.Row{Icon: ui.IcCode, Title: "Linux " + r.k.Version, Subtitle: sub, Trailing: trail})
				})
			}
			if len(p.kernels) == 1 {
				rows = append(rows, statusRow(th, ui.IcInfo, "Only one kernel is installed",
					"After the next kernel update you'll be able to go back to this one here if something stops working.", nil))
			}
			return th.List(gtx, rows...)
		})
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

func kernelsOf(rows []*kernelRow) []sys.Kernel {
	out := make([]sys.Kernel, len(rows))
	for i, r := range rows {
		out[i] = r.k
	}
	return out
}
