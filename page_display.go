package main

import (
	"fmt"
	"time"

	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type displayPage struct {
	a    *App
	list widget.List

	loaded       bool
	backlight    sys.Backlight
	hasBL        bool
	bright       widget.Float
	throttle     ui.Throttle
	applying     bool
	monitors     []sys.Monitor
	openSettings widget.Clickable

	night     gToggle
	nightAuto gToggle
	nightTemp gSlider

	scr              screensUI
	hasAccelerometer bool
	ddc              ddcUI
	rot              gToggle
}

func newDisplayPage(a *App) Page {
	return &displayPage{a: a,
		night:     gToggle{schema: sys.SchemaNightLight, key: "night-light-enabled"},
		nightAuto: gToggle{schema: sys.SchemaNightLight, key: "night-light-schedule-automatic"},
		nightTemp: gSlider{schema: sys.SchemaNightLight, key: "night-light-temperature", min: 4700, max: 1700, uint: true},
		rot:       gToggle{schema: "org.gnome.settings-daemon.peripherals.touchscreen", key: "orientation-lock"},
	}
}

func (p *displayPage) Title() string      { return "Display" }
func (p *displayPage) Subtitle() string   { return "Brightness, night light, resolution and arrangement" }
func (p *displayPage) Icon() *widget.Icon { return ui.IcDisplay }
func (p *displayPage) Keywords() string {
	return "screen monitor brightness night light blue light warm resolution refresh rate hz scale scaling hidpi arrangement multiple monitors hdmi external ddc rotation"
}

func (p *displayPage) Show() {
	p.a.loadSettings([]*gToggle{&p.night, &p.nightAuto, &p.rot}, nil, []*gSlider{&p.nightTemp})
	p.loadScreens()
	p.loadDDC()
	type st struct {
		bl   sys.Backlight
		ok   bool
		mons []sys.Monitor
	}
	Async(p.a, func() st {
		bl, ok := sys.ReadBacklight()
		return st{bl, ok, sys.Monitors()}
	}, func(s st) {
		p.loaded = true
		p.backlight, p.hasBL, p.monitors = s.bl, s.ok, s.mons
		if !p.bright.Dragging() {
			p.bright.Value = float32(s.bl.Fraction())
		}
	})
}

func (p *displayPage) Tick() {
	// Pick up brightness changes from keyboard keys.
	if p.hasBL && !p.bright.Dragging() && !p.applying && !p.throttle.Pending() {
		Async(p.a, func() sys.Backlight { b, _ := sys.ReadBacklight(); return b }, func(b sys.Backlight) {
			if !p.bright.Dragging() && b.Max > 0 {
				p.backlight = b
				p.bright.Value = float32(b.Fraction())
			}
		})
	}
}

func (p *displayPage) applyBrightness() {
	if p.applying {
		return
	}
	p.applying = true
	v := float64(p.bright.Value)
	bl := p.backlight
	Async(p.a, func() error { return sys.SetBrightness(bl, v) }, func(err error) {
		p.applying = false
		if err != nil {
			p.a.Error(fmt.Errorf("couldn't change brightness: %w", err))
		}
	})
}

func (p *displayPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if p.bright.Update(gtx) {
		if p.throttle.Ready(gtx.Now, 60*time.Millisecond) {
			p.applyBrightness()
		}
	}
	if p.throttle.Pending() && !p.bright.Dragging() && !p.applying {
		p.throttle.Ready(gtx.Now, 0)
		p.applyBrightness()
	} else if p.throttle.Pending() {
		gtx.Execute(invalidateSoon(gtx))
	}
	p.handleScreens(gtx)
	p.handleDDC(gtx)
	if p.openSettings.Clicked(gtx) {
		a.Do("", sys.OpenDisplaySettings, nil)
	}

	var blocks []W
	if p.hasBL {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Brightness") }, func(gtx C) D {
			return th.List(gtx, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcBrightness, Title: "Screen brightness",
					Trailing: th.Value(fmt.Sprintf("%.0f%%", p.bright.Value*100)),
					Below:    func(gtx C) D { return th.Slider(gtx, &p.bright) }})
			})
		})
	}
	nightRows := []W{a.toggleRow(&p.night, ui.IcNight, "Night light", "Warmer colours in the evening are easier on your eyes")}
	if p.night.ok && p.night.b.Value {
		nightRows = append(nightRows,
			a.toggleRow(&p.nightAuto, ui.IcClock, "Sunset to sunrise", "Turn on automatically based on your location"),
			a.sliderRow(&p.nightTemp, ui.IcThermo, "Warmth", func(v float64) string { return fmt.Sprintf("%.0f K", v) }),
		)
	}
	if p.night.ok {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Night light") }, func(gtx C) D { return th.List(gtx, nightRows...) })
	}
	blocks = append(blocks, p.ddcBlocks()...)
	if p.hasAccelerometer && p.rot.ok {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Rotation") }, func(gtx C) D {
			return th.List(gtx, a.toggleRow(&p.rot, ui.IcRotation, "Rotation lock", "Stop the screen turning when you rotate the device"))
		})
	}
	if sb := p.screenBlocks(); len(sb) > 0 {
		blocks = append(blocks, sb...)
	} else {
		blocks = append(blocks, func(gtx C) D {
			return th.SectionWith(gtx, "Screens", func(gtx C) D {
				return th.Button(&p.openSettings, "Resolution & arrangement", ui.Ghost).WithIcon(ui.IcOpen).WithSmall().Layout(gtx)
			})
		})
		if len(p.monitors) == 0 {
			blocks = append(blocks, func(gtx C) D {
				return th.Card(gtx, func(gtx C) D {
					if !p.loaded {
						return th.Loading(gtx, "Detecting screens…")
					}
					return th.Empty(gtx, ui.IcDisplay, "No screen information", "Your graphics driver doesn't report connected screens.")
				})
			})
		} else {
			blocks = append(blocks, func(gtx C) D {
				rows := make([]W, len(p.monitors))
				for i, m := range p.monitors {
					m := m
					rows[i] = func(gtx C) D {
						ic := ui.IcDisplay
						if m.Builtin {
							ic = ui.IcLaptop
						}
						sub := m.Connector
						if m.Resolution != "" {
							sub = m.Resolution + " · " + m.Connector
						}
						return th.Row(gtx, ui.Row{Leading: func(gtx C) D { return th.IconTile(gtx, ic, th.P.Accent, 36) }, Title: m.Title, Subtitle: sub})
					}
				}
				return th.List(gtx, rows...)
			})
		}
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}
