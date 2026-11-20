package main

import (
	"fmt"
	"sort"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type fanCtl struct {
	auto  widget.Bool
	speed widget.Float
	dirty bool
	busy  bool
}

type fansPage struct {
	a    *App
	list widget.List

	loaded, loading bool
	chips           []sys.SensorChip
	nvidia          []sys.NvidiaGPU
	tp              sys.ThinkpadFan
	tpSeg           ui.Segmented
	freqs           []int
	ctl             map[string]*fanCtl // keyed by PWM path
	showCores       bool
	coresBtn        widget.Clickable
}

var tpLevels = []string{"auto", "1", "3", "5", "7", "full-speed"}

func newFansPage(a *App) Page { return &fansPage{a: a, ctl: map[string]*fanCtl{}} }

func (p *fansPage) Title() string      { return "Fans & temperature" }
func (p *fansPage) Subtitle() string   { return "Live sensor readings and fan control" }
func (p *fansPage) Icon() *widget.Icon { return ui.IcFan }
func (p *fansPage) Keywords() string {
	return "fan speed rpm temperature heat thermal cooling sensors cpu gpu nvme ssd hot"
}

func (p *fansPage) Show() { p.Tick() }

type sensorState struct {
	chips  []sys.SensorChip
	nvidia []sys.NvidiaGPU
	tp     sys.ThinkpadFan
	freqs  []int
}

func (p *fansPage) Tick() {
	if p.loading {
		return
	}
	p.loading = true
	Async(p.a, func() sensorState {
		return sensorState{sys.ReadSensors(), sys.ReadNvidia(), sys.ReadThinkpadFan(), sys.CPUFreqs()}
	}, func(s sensorState) {
		p.loading, p.loaded = false, true
		p.chips, p.nvidia, p.tp, p.freqs = s.chips, s.nvidia, s.tp, s.freqs
		for _, c := range p.chips {
			for _, f := range c.Fans {
				if f.PWMPath == "" {
					continue
				}
				fc := p.ctl[f.PWMPath]
				if fc == nil {
					fc = &fanCtl{}
					p.ctl[f.PWMPath] = fc
				}
				if !fc.busy && !fc.speed.Dragging() && !fc.dirty {
					fc.auto.Value = !f.Manual
					fc.speed.Value = float32(f.PWM) / 255
				}
			}
		}
	})
}

func (p *fansPage) handle(gtx C) {
	a := p.a
	for _, c := range p.chips {
		for _, f := range c.Fans {
			fc := p.ctl[f.PWMPath]
			if fc == nil {
				continue
			}
			f := f
			if fc.auto.Update(gtx) {
				fc.busy = true
				if fc.auto.Value {
					a.Do("Fan returned to automatic control", func() error { return sys.SetFanAuto(f) }, func(error) { fc.busy = false })
				} else {
					pct := int(fc.speed.Value * 100)
					a.Do("", func() error { return sys.SetFanSpeed(f, pct) }, func(error) { fc.busy = false })
				}
			}
			if fc.speed.Update(gtx) {
				fc.dirty = true
			}
			if fc.dirty && !fc.speed.Dragging() && !fc.busy {
				fc.dirty = false
				fc.busy = true
				fc.auto.Value = false
				pct := int(fc.speed.Value * 100)
				a.Do("", func() error { return sys.SetFanSpeed(f, pct) }, func(error) { fc.busy = false })
			}
		}
	}
	if i, ok := p.tpSeg.Update(gtx); ok {
		lvl := tpLevels[i]
		a.Do("", func() error { return sys.SetThinkpadFan(lvl) }, nil)
	}
	if p.coresBtn.Clicked(gtx) {
		p.showCores = !p.showCores
	}
}

func (p *fansPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Reading sensors…") })
	}
	p.handle(gtx)
	var blocks []W

	// Fans first: that's what people come here for.
	var fanRows []W
	controllable := false
	for _, c := range p.chips {
		for _, f := range c.Fans {
			f := f
			if f.PWMPath != "" {
				controllable = true
			}
			fanRows = append(fanRows, func(gtx C) D { return p.fanRow(gtx, f) })
		}
	}
	if p.tp.Available {
		fanRows = append(fanRows, func(gtx C) D {
			sel := 0
			for i, l := range tpLevels {
				if l == p.tp.Level {
					sel = i
				}
			}
			return th.Row(gtx, ui.Row{Icon: ui.IcFan, Title: "ThinkPad fan level", Subtitle: fmt.Sprintf("%d RPM", p.tp.Speed),
				Below: func(gtx C) D {
					return th.Segmented(gtx, &p.tpSeg, []string{"Auto", "Low", "Medium", "High", "Max", "Full"}, sel)
				}})
		})
		controllable = true
	}
	for _, g := range p.nvidia {
		g := g
		fanRows = append(fanRows, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcFan, Title: g.Name + " fan", Trailing: th.Value(fmt.Sprintf("%d%%", g.FanPct))})
		})
	}
	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Fans") })
	if len(fanRows) == 0 {
		blocks = append(blocks, func(gtx C) D {
			return th.Card(gtx, func(gtx C) D {
				return th.Empty(gtx, ui.IcFan, "No fan sensors exposed",
					"Your computer's firmware manages its fans without reporting them to Linux. Temperatures below are still live.")
			})
		})
	} else {
		blocks = append(blocks, func(gtx C) D { return th.List(gtx, fanRows...) })
		if !controllable {
			blocks = append(blocks, func(gtx C) D {
				return layout.Inset{Top: ui.S2, Left: ui.S1}.Layout(gtx,
					th.Faint("These fans are controlled by your computer's firmware. Linux can read them but not change their speed.").Layout)
			})
		}
	}

	for _, c := range p.chips {
		if len(c.Temps) == 0 {
			continue
		}
		c := c
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, c.Title) }, func(gtx C) D {
			return th.List(gtx, p.tempRows(c)...)
		})
	}
	for _, g := range p.nvidia {
		g := g
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, g.Name) }, func(gtx C) D {
			return th.List(gtx,
				func(gtx C) D { return p.tempRow(gtx, "Temperature", float64(g.Temp), 95) },
				infoRow(th, "Utilisation", fmt.Sprintf("%d%%", g.UtilPct)),
				infoRow(th, "Power draw", fmt.Sprintf("%.0f W", g.PowerW)),
			)
		})
	}
	if len(p.freqs) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Processor speed") }, func(gtx C) D {
			fs := append([]int(nil), p.freqs...)
			sum, hi := 0, 0
			for _, f := range fs {
				sum += f
				hi = max(hi, f)
			}
			sort.Ints(fs)
			return th.List(gtx,
				func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcSpeed, Title: "Average clock speed",
						Subtitle: fmt.Sprintf("Fastest core %s · slowest %s", ghz(hi), ghz(fs[0])),
						Trailing: th.Value(ghz(sum / len(fs)))})
				})
		})
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

func ghz(mhz int) string { return fmt.Sprintf("%.2f GHz", float64(mhz)/1000) }

func (p *fansPage) fanRow(gtx C, f sys.Fan) D {
	th := p.a.th
	sub := "Not spinning"
	if f.RPM > 0 {
		sub = fmt.Sprintf("%d RPM", f.RPM)
	} else if !f.FanPresent {
		sub = "No speed sensor"
	}
	title := f.Label
	fc := p.ctl[f.PWMPath]
	if fc == nil {
		return th.Row(gtx, ui.Row{Icon: ui.IcFan, Title: title, Subtitle: sub,
			Trailing: func(gtx C) D {
				if f.RPM > 0 {
					return th.Badge(gtx, "Running", th.P.Success, ui.WithAlpha(th.P.Success, 0x22))
				}
				return th.Badge(gtx, "Idle", th.P.TextMuted, th.P.SurfaceAlt)
			}})
	}
	mode := "Automatic"
	if !fc.auto.Value {
		mode = fmt.Sprintf("Manual · %d%%", int(fc.speed.Value*100))
	}
	return th.Row(gtx, ui.Row{Icon: ui.IcFan, Title: title, Subtitle: sub + " · " + mode,
		Trailing: func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.Muted("Auto").Layout),
				layout.Rigid(ui.Spacer(8, 0)),
				layout.Rigid(func(gtx C) D { return th.Switch(gtx, &fc.auto) }),
			)
		},
		Below: func(gtx C) D {
			if fc.auto.Value {
				return D{}
			}
			return th.Slider(gtx, &fc.speed)
		},
	})
}

func (p *fansPage) tempRows(c sys.SensorChip) []W {
	th := p.a.th
	temps := c.Temps
	var rows []W
	// Per-core readings are collapsed behind a toggle on many-core CPUs.
	var cores []sys.TempSensor
	var main []sys.TempSensor
	for _, t := range temps {
		if len(t.Label) > 5 && t.Label[:5] == "Core " {
			cores = append(cores, t)
		} else {
			main = append(main, t)
		}
	}
	for _, t := range main {
		t := t
		rows = append(rows, func(gtx C) D { return p.tempRow(gtx, t.Label, t.Celsius, crit(t)) })
	}
	if len(cores) > 0 {
		hottest := cores[0]
		for _, t := range cores {
			if t.Celsius > hottest.Celsius {
				hottest = t
			}
		}
		rows = append(rows, func(gtx C) D {
			label := "Show all cores"
			if p.showCores {
				label = "Hide cores"
			}
			return th.Row(gtx, ui.Row{Title: fmt.Sprintf("%d cores", len(cores)),
				Subtitle: fmt.Sprintf("Hottest: %s at %.0f °C", hottest.Label, hottest.Celsius),
				Trailing: th.Button(&p.coresBtn, label, ui.Ghost).WithSmall().Layout})
		})
		if p.showCores {
			for _, t := range cores {
				t := t
				rows = append(rows, func(gtx C) D { return p.tempRow(gtx, t.Label, t.Celsius, crit(t)) })
			}
		}
	}
	_ = th
	return rows
}

func crit(t sys.TempSensor) float64 {
	switch {
	case t.Critical > 0:
		return t.Critical
	case t.High > 0:
		return t.High
	}
	return 100
}

func (p *fansPage) tempRow(gtx C, label string, c, critical float64) D {
	th := p.a.th
	col := tempColor(th, c)
	if critical > 0 && critical < 100 {
		// Scale thresholds for parts with a low maximum (e.g. SSDs at 70 °C).
		ratio := c / critical
		switch {
		case ratio >= 0.95:
			col = th.P.Danger
		case ratio >= 0.85:
			col = th.P.Warning
		default:
			col = th.P.Success
		}
	}
	return th.Row(gtx, ui.Row{Icon: ui.IcThermo, IconColor: col, Title: label,
		Trailing: func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(140)
					gtx.Constraints.Max.X = gtx.Dp(140)
					return th.Bar(gtx, c/critical, col, 6)
				}),
				layout.Rigid(ui.Spacer(14, 0)),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(56)
					return th.Text(ui.TBodyMed, th.P.Text, fmt.Sprintf("%.0f °C", c)).Layout(gtx)
				}),
			)
		}})
}
