package main

import (
	"fmt"
	"strconv"

	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type laptopRow struct {
	s     sys.LaptopSetting
	b     widget.Bool
	seg   ui.Segmented
	f     widget.Float
	dirty bool
	reset widget.Clickable
	busy  bool
}

type laptopPage struct {
	a      *App
	list   widget.List
	loaded bool
	rows   []*laptopRow
	daemon string
}

func newLaptopPage(a *App) Page {
	p := &laptopPage{a: a}
	p.load() // so the sidebar can hide the page on laptops without extras
	return p
}

func (p *laptopPage) Title() string      { return "Laptop features" }
func (p *laptopPage) Subtitle() string   { return "Extra switches your laptop's maker built in" }
func (p *laptopPage) Icon() *widget.Icon { return ui.IcExtension }
func (p *laptopPage) Keywords() string {
	return "laptop vendor fn lock function keys usb charging camera switch reader mode fan mode cooler boost gpu mux dedicated power limit ppt asus rog lenovo legion ideapad msi lg gram huawei"
}

// Hidden reports whether the sidebar should leave this page out.
func (p *laptopPage) Hidden() bool { return p.loaded && len(p.rows) == 0 }

func (p *laptopPage) Show() { p.load() }
func (p *laptopPage) Tick() {}

func (p *laptopPage) load() {
	type st struct {
		s      []sys.LaptopSetting
		daemon string
	}
	Async(p.a, func() st { return st{sys.LaptopSettings(), sys.LaptopDaemon()} }, func(s st) {
		p.loaded, p.daemon = true, s.daemon
		p.rows = p.rows[:0]
		for _, x := range s.s {
			r := &laptopRow{s: x}
			r.b.Value = x.On()
			if x.Kind == sys.LaptopNumber {
				v, _ := strconv.Atoi(x.Value)
				r.f.Value = float32(v-x.Min) / float32(x.Max-x.Min)
			}
			p.rows = append(p.rows, r)
		}
	})
}

func (r *laptopRow) numberValue() int {
	s := r.s
	v := s.Min + int(r.f.Value*float32(s.Max-s.Min)+0.5)
	return s.Min + (v-s.Min)/s.Step*s.Step
}

func (p *laptopPage) set(r *laptopRow, value string) {
	a := p.a
	msg := ""
	if r.s.Reboot {
		msg = "Saved. Restart the computer for it to take effect"
	}
	r.busy = true
	s := r.s
	a.Do(msg, func() error { return sys.SetLaptopSetting(s, value) }, func(error) { r.busy = false; p.load() })
}

func (p *laptopPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	for _, r := range p.rows {
		r := r
		if r.busy {
			continue
		}
		switch r.s.Kind {
		case sys.LaptopToggle:
			if r.b.Update(gtx) {
				on := r.b.Value != r.s.Invert
				v := "0"
				if on {
					v = "1"
				}
				if r.s.Reboot {
					a.Confirm(r.s.Title+"?", "This takes effect after a restart.", "Change", false, func() { p.set(r, v) })
				} else {
					p.set(r, v)
				}
			}
		case sys.LaptopChoice:
			if i, ok := r.seg.Update(gtx); ok && i < len(r.s.Choices) && r.s.Choices[i] != r.s.Value {
				v := r.s.Choices[i]
				if r.s.Reboot {
					a.Confirm("Change "+r.s.Title+"?", "This takes effect after a restart. Don't switch while an external screen is the only one connected.", "Change", false, func() { p.set(r, v) })
				} else {
					p.set(r, v)
				}
			}
		case sys.LaptopNumber:
			if r.f.Update(gtx) {
				r.dirty = true
			}
			if r.dirty && !r.f.Dragging() {
				r.dirty = false
				p.set(r, strconv.Itoa(r.numberValue()))
			}
			if r.reset.Clicked(gtx) && r.s.Default != "" {
				p.set(r, r.s.Default)
			}
		}
	}
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Looking for laptop features…") })
	}
	if len(p.rows) == 0 {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Empty(gtx, ui.IcLaptop, "No extra features found",
				"This computer's drivers don't offer any vendor-specific switches.")
		})
	}
	var blocks []W
	if p.daemon != "" {
		blocks = append(blocks, func(gtx C) D {
			return th.List(gtx, statusRow(th, ui.IcInfo, p.daemon+" is running",
				"It manages some of these settings too and may change them back. Use one or the other.", nil))
		})
	}
	group := ""
	var rows []W
	flush := func() {
		if len(rows) == 0 {
			return
		}
		g, rs := group, rows
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, g) }, func(gtx C) D { return th.List(gtx, rs...) })
		rows = nil
	}
	for _, r := range p.rows {
		r := r
		if r.s.Group != group {
			flush()
			group = r.s.Group
		}
		rows = append(rows, func(gtx C) D {
			s := r.s
			sub := s.Subtitle
			if s.Reboot {
				sub = joinNonEmpty(". ", sub, "Needs a restart")
			}
			row := ui.Row{Icon: ui.IcTune, Title: s.Title, Subtitle: sub, Wrap: true}
			switch s.Kind {
			case sys.LaptopToggle:
				row.Trailing = func(gtx C) D {
					if r.busy {
						return th.Spinner(gtx, 18)
					}
					return th.Switch(gtx, &r.b)
				}
			case sys.LaptopChoice:
				sel := -1
				for i, c := range s.Choices {
					if c == s.Value {
						sel = i
					}
				}
				row.Below = func(gtx C) D { return th.Segmented(gtx, &r.seg, s.Labels, sel) }
			case sys.LaptopNumber:
				row.Trailing = th.Value(fmt.Sprintf("%d %s", r.numberValue(), s.Unit))
				row.Below = func(gtx C) D {
					return flexRow(gtx,
						func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Dp(280)
							gtx.Constraints.Max.X = gtx.Constraints.Min.X
							return th.Slider(gtx, &r.f)
						},
						func(gtx C) D {
							if s.Default == "" || s.Default == strconv.Itoa(r.numberValue()) {
								return D{}
							}
							return th.Button(&r.reset, "Default ("+s.Default+" "+s.Unit+")", ui.Ghost).WithSmall().Layout(gtx)
						})
				}
			}
			return th.Row(gtx, row)
		})
	}
	flush()
	return a.Content(gtx, p, &p.list, nil, blocks...)
}
