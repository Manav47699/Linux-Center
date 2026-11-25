package main

import (
	"fmt"
	"time"

	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// External monitor brightness (DDC/CI) on the Display page.

type ddcRow struct {
	d       sys.DDCDisplay
	f       widget.Float
	dirty   bool
	lastSet time.Time
}

type ddcUI struct {
	state    sys.DDCState
	loaded   bool
	loading  bool
	rows     []*ddcRow
	external bool // an external screen is connected
	setup    widget.Clickable
	install  widget.Clickable
	busy     bool
}

func (p *displayPage) loadDDC() {
	d := &p.ddc
	if d.loading {
		return
	}
	d.loading = true
	type st struct {
		state sys.DDCState
		ds    []sys.DDCDisplay
		ext   bool
		accel bool
	}
	Async(p.a, func() st {
		var s st
		for _, m := range sys.Monitors() {
			if !m.Builtin {
				s.ext = true
			}
		}
		s.accel = sys.HasAccelerometer()
		s.state = sys.DDCStatus()
		if s.ext && s.state == sys.DDCReady {
			s.ds = sys.DDCDisplays()
		}
		return s
	}, func(s st) {
		d.loading, d.loaded = false, true
		d.state, d.external = s.state, s.ext
		p.hasAccelerometer = s.accel
		d.rows = d.rows[:0]
		for _, x := range s.ds {
			r := &ddcRow{d: x}
			if x.Max > 0 && x.Brightness >= 0 {
				r.f.Value = float32(x.Brightness) / float32(x.Max)
			}
			d.rows = append(d.rows, r)
		}
	})
}

func (p *displayPage) handleDDC(gtx C) {
	a, d := p.a, &p.ddc
	if d.setup.Clicked(gtx) && !d.busy {
		d.busy = true
		a.Do("External monitors are ready", sys.SetupDDC, func(error) { d.busy = false; p.loadDDC() })
	}
	if d.install.Clicked(gtx) && !d.busy {
		d.busy = true
		a.Do("ddcutil installed", func() error { return sys.InstallPackages("ddcutil") }, func(error) { d.busy = false; p.loadDDC() })
	}
	for _, r := range d.rows {
		r := r
		if r.f.Update(gtx) {
			r.dirty = true
		}
		// DDC is slow and some monitors choke on rapid writes, so send at
		// most one change every 400 ms and the final value on release.
		if r.dirty && (!r.f.Dragging() || gtx.Now.Sub(r.lastSet) > 400*time.Millisecond) {
			r.dirty = false
			r.lastSet = gtx.Now
			v := int(r.f.Value*float32(r.d.Max) + 0.5)
			num := r.d.Num
			go func() {
				if err := sys.SetDDCBrightness(num, v); err != nil {
					a.Post(func() { a.Error(fmt.Errorf("the monitor didn't accept the change: %w", err)) })
				}
			}()
		} else if r.dirty {
			gtx.Execute(invalidateSoon(gtx))
		}
	}
}

func (p *displayPage) ddcBlocks() []W {
	th, d := p.a.th, &p.ddc
	if !d.loaded || !d.external {
		return nil
	}
	var rows []W
	switch d.state {
	case sys.DDCNotInstalled:
		rows = append(rows, func(gtx C) D {
			var trail W
			if sys.CanInstallPackages() {
				trail = th.Button(&d.install, "Install", ui.Secondary).WithSmall().WithBusy(d.busy).Layout
			}
			return th.Row(gtx, ui.Row{Icon: ui.IcMonitor, Title: "Control external monitor brightness",
				Subtitle: "Needs the small ddcutil tool. Your monitor must also have DDC/CI turned on in its own menu.", Wrap: true, Trailing: trail})
		})
	case sys.DDCNeedsSetup:
		rows = append(rows, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcMonitor, Title: "Control external monitor brightness",
				Subtitle: "One-time setup lets your account talk to monitors over the cable.", Wrap: true,
				Trailing: th.Button(&d.setup, "Set up", ui.Secondary).WithSmall().WithBusy(d.busy).Layout})
		})
	default:
		if len(d.rows) == 0 {
			rows = append(rows, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcMonitor, Title: "No monitor answered",
					Subtitle: "Turn on DDC/CI in your monitor's on-screen menu. Some docks and adapters don't pass it through.", Wrap: true})
			})
		}
		for _, r := range d.rows {
			r := r
			rows = append(rows, func(gtx C) D {
				title := r.d.Model
				if title == "" {
					title = fmt.Sprintf("Monitor %d", r.d.Num)
				}
				if r.d.Max <= 0 {
					return th.Row(gtx, ui.Row{Icon: ui.IcMonitor, Title: title, Subtitle: "Doesn't report its brightness"})
				}
				return th.Row(gtx, ui.Row{Icon: ui.IcMonitor, Title: title, Trailing: th.Value(fmt.Sprintf("%.0f%%", r.f.Value*100)),
					Below: func(gtx C) D { return th.Slider(gtx, &r.f) }})
			})
		}
	}
	return []W{func(gtx C) D { return th.Section(gtx, "External monitors") }, func(gtx C) D { return th.List(gtx, rows...) }}
}
