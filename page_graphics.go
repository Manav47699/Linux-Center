package main

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// graphicsPage shows what the GPU is doing and lets people choose how hard
// it may work: battery saver, balanced (the default), or maximum, which
// holds the clock at the hardware limit whenever the GPU is busy. On
// dual-GPU laptops it also picks which apps start on the dedicated GPU.
type graphicsPage struct {
	a    *App
	list widget.List

	sampler sys.GPUSampler
	loaded  bool
	loading bool
	gpus    []sys.GPU
	ctl     map[string]*gpuCtl // keyed by card path
	hasPP   bool

	dual      bool
	prime     string
	primeSeg  ui.Segmented
	apps      []gpuApp
	appsReady bool
	pick      widget.Clickable
	extra     gfxExtra
}

type gpuCtl struct {
	modes    [3]widget.Clickable
	busy     bool
	pending  sys.GPUMode // shown as selected while applying
	keep     widget.Bool
	lo, hi   widget.Float
	loD, hiD bool
	hist     history
	advanced bool
	advBtn   widget.Clickable
}

type gpuApp struct {
	entry sys.DesktopEntry
	on    widget.Bool
	icon  string
}

var gpuModes = []sys.GPUMode{sys.GPUSaver, sys.GPUBalanced, sys.GPUMax}

func newGraphicsPage(a *App) Page { return &graphicsPage{a: a, ctl: map[string]*gpuCtl{}} }

func (p *graphicsPage) Title() string      { return "Graphics" }
func (p *graphicsPage) Subtitle() string   { return "GPU speed, live activity and which GPU apps use" }
func (p *graphicsPage) Icon() *widget.Icon { return ui.IcGPU }
func (p *graphicsPage) Keywords() string {
	return "gpu graphics card integrated dedicated discrete nvidia amd intel iris performance boost gaming clock frequency mhz prime offload"
}

func (p *graphicsPage) Show() {
	p.loadExtra()
	p.Tick()
	Async(p.a, func() bool { return sys.GPUModeKept() }, func(k bool) {
		for _, c := range p.ctl {
			c.keep.Value = k
		}
	})
}

type graphicsState struct {
	gpus  []sys.GPU
	prime string
	pp    bool
}

func (p *graphicsPage) Tick() {
	if p.loading {
		return
	}
	p.loading = true
	Async(p.a, func() graphicsState {
		g := p.sampler.ReadGPUs()
		s := graphicsState{gpus: g, pp: sys.HasPowerProfiles()}
		if sys.HasDedicatedGPU(g) {
			s.prime = sys.PrimeMode()
		}
		return s
	}, func(s graphicsState) {
		first := !p.loaded
		p.loading, p.loaded = false, true
		p.gpus, p.prime, p.hasPP = s.gpus, s.prime, s.pp
		p.dual = sys.HasDedicatedGPU(s.gpus)
		for _, g := range s.gpus {
			c := p.ctl[g.Card]
			if c == nil {
				c = &gpuCtl{}
				p.ctl[g.Card] = c
			}
			if g.Busy >= 0 {
				c.hist.push(g.Busy)
			}
			if g.HwMax > g.HwMin && !c.busy && !c.lo.Dragging() && !c.hi.Dragging() && !c.loD && !c.hiD {
				span := float32(g.HwMax - g.HwMin)
				c.lo.Value = float32(g.Min-g.HwMin) / span
				c.hi.Value = float32(g.Max-g.HwMin) / span
			}
		}
		if first && p.dual {
			p.loadApps()
		}
	})
}

func (p *graphicsPage) loadApps() {
	Async(p.a, func() []gpuApp {
		var out []gpuApp
		for _, a := range sys.InstalledApps() {
			if sys.AppPrefersDedicatedGPU(a.DesktopEntry) {
				g := gpuApp{entry: a.DesktopEntry, icon: sys.FindIcon(a.Icon)}
				g.on.Value = true
				out = append(out, g)
			}
		}
		return out
	}, func(apps []gpuApp) { p.apps, p.appsReady = apps, true })
}

// apply switches a GPU to a mode. Maximum also raises the system power
// mode to Performance: the GPU shares the processor's power budget, so it
// can't hold full speed while the platform is in Balanced.
func (p *graphicsPage) apply(g sys.GPU, c *gpuCtl, m sys.GPUMode, lo, hi int) {
	if c.busy {
		return
	}
	c.busy, c.pending = true, m
	keep := c.keep.Value
	pp := p.hasPP && m == sys.GPUMax
	msg := map[sys.GPUMode]string{
		sys.GPUSaver:    "Graphics set to battery saver",
		sys.GPUBalanced: "Graphics set to balanced",
		sys.GPUMax:      "Graphics set to maximum performance",
		sys.GPUCustom:   "GPU speed range updated",
	}[m]
	p.a.Do(msg, func() error {
		if err := sys.SetGPUMode(g, m, lo, hi, keep); err != nil {
			return err
		}
		if pp {
			sys.SetPowerProfile("performance")
		}
		return nil
	}, func(error) {
		c.busy = false
		p.loading = false
		p.Tick()
	})
}

func (p *graphicsPage) handle(gtx C) {
	for _, g := range p.gpus {
		c := p.ctl[g.Card]
		if c == nil {
			continue
		}
		for i := range c.modes {
			if c.modes[i].Clicked(gtx) && g.Mode != gpuModes[i] {
				p.apply(g, c, gpuModes[i], 0, 0)
			}
		}
		if c.keep.Update(gtx) && g.Mode != sys.GPUBalanced {
			lo, hi := g.Min, g.Max
			p.apply(g, c, g.Mode, lo, hi)
		}
		if c.advBtn.Clicked(gtx) {
			c.advanced = !c.advanced
		}
		if c.lo.Update(gtx) {
			c.loD = true
			c.hi.Value = max(c.hi.Value, c.lo.Value)
		}
		if c.hi.Update(gtx) {
			c.hiD = true
			c.lo.Value = min(c.lo.Value, c.hi.Value)
		}
		if (c.loD || c.hiD) && !c.lo.Dragging() && !c.hi.Dragging() && !c.busy {
			c.loD, c.hiD = false, false
			lo, hi := sliderMHz(g, c.lo.Value), sliderMHz(g, c.hi.Value)
			p.apply(g, c, sys.GPUCustom, lo, hi)
		}
	}
	if i, ok := p.primeSeg.Update(gtx); ok {
		mode := []string{"on-demand", "nvidia", "intel"}[i]
		if mode != p.prime {
			p.a.Confirm("Switch graphics mode?", "The new mode takes effect after you log out or restart.", "Switch", false, func() {
				p.a.Do("Graphics mode changed. Restart to finish.", func() error { return sys.SetPrimeMode(mode) }, func(error) {
					p.loading = false
					p.Tick()
				})
			})
		}
	}
	for i := range p.apps {
		ap := &p.apps[i]
		if ap.on.Update(gtx) {
			on, e := ap.on.Value, ap.entry
			p.a.Do("", func() error { return sys.SetAppDedicatedGPU(e, on) }, func(err error) {
				if err != nil {
					ap.on.Value = !on
				}
			})
		}
	}
	if p.pick.Clicked(gtx) {
		p.pickApp()
	}
}

// sliderMHz maps a 0..1 slider to the GPU's clock range in 50 MHz steps.
func sliderMHz(g sys.GPU, v float32) int {
	mhz := g.HwMin + int(v*float32(g.HwMax-g.HwMin)+0.5)
	mhz = (mhz + 25) / 50 * 50
	return min(max(mhz, g.HwMin), g.HwMax)
}

func (p *graphicsPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Looking at your graphics…") })
	}
	p.handle(gtx)
	p.handleExtra(gtx)
	if len(p.gpus) == 0 {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Card(gtx, func(gtx C) D {
				return th.Empty(gtx, ui.IcGPU, "No graphics card found", "Linux didn't report a GPU this app can read.")
			})
		})
	}
	var blocks []W
	for _, g := range p.gpus {
		g := g
		c := p.ctl[g.Card]
		if c == nil {
			continue
		}
		if len(p.gpus) > 1 {
			blocks = append(blocks, func(gtx C) D { return th.Section(gtx, gpuRole(g)) })
		} else {
			blocks = append(blocks, func(gtx C) D { return ui.Spacer(0, 4)(gtx) })
		}
		blocks = append(blocks, func(gtx C) D { return p.hero(gtx, g, c) })
		if g.CanClock || len(g.Levels) > 0 {
			blocks = append(blocks,
				func(gtx C) D { return th.Section(gtx, "Performance") },
				func(gtx C) D { return p.modes(gtx, g, c) },
				func(gtx C) D { return layout.Spacer{Height: ui.S3}.Layout(gtx) },
				func(gtx C) D { return p.options(gtx, g, c) },
			)
		}
	}
	if p.dual {
		blocks = append(blocks, p.dualBlocks()...)
	} else {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "About your graphics") }, func(gtx C) D {
			return th.List(gtx, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcInfo, Wrap: true, Title: "One GPU, built into the processor",
					Subtitle: "There's no separate graphics card to switch on. To get the most out of this one, choose Maximum: it keeps the GPU at full speed while it's working and gives the processor's power budget to performance."})
			})
		})
	}
	blocks = append(blocks, p.extraBlocks()...)
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

func gpuRole(g sys.GPU) string {
	if g.Integrated {
		return "Built-in graphics"
	}
	return "Dedicated graphics"
}

func (p *graphicsPage) hero(gtx C, g sys.GPU, c *gpuCtl) D {
	th := p.a.th
	return th.Card(gtx, func(gtx C) D {
		return layout.UniformInset(ui.S5).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							frac, label := 0.0, "–"
							if g.Busy >= 0 {
								frac, label = g.Busy, fmt.Sprintf("%.0f%%", g.Busy*100)
							}
							return th.Ring(gtx, frac, th.P.Chart[3], 92, func(gtx C) D {
								return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx C) D {
										l := th.Text(ui.TextStyle{Size: 20, Weight: font.SemiBold}, th.P.Text, label)
										l.Alignment = text.Middle
										return l.Layout(gtx)
									}),
									layout.Rigid(th.Faint("busy").Layout),
								)
							})
						}),
						layout.Rigid(ui.Spacer(20, 0)),
						layout.Flexed(1, func(gtx C) D {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(ui.OneLine(th.Text(ui.THeadline, th.P.Text, g.Name)).Layout),
								layout.Rigid(ui.Spacer(0, 2)),
								layout.Rigid(th.Muted(gpuSubtitle(g)).Layout),
								layout.Rigid(ui.Spacer(0, 8)),
								layout.Rigid(func(gtx C) D {
									return layout.Flex{}.Layout(gtx,
										layout.Rigid(func(gtx C) D { return p.modeBadge(gtx, g, c) }),
										layout.Rigid(func(gtx C) D {
											if len(g.Throttle) == 0 || g.Idle {
												return D{}
											}
											return layout.Inset{Left: ui.S2}.Layout(gtx, func(gtx C) D {
												return th.Badge(gtx, "Held back: "+strings.Join(g.Throttle, ", "), th.P.Warning, ui.WithAlpha(th.P.Warning, 0x22))
											})
										}),
									)
								}),
							)
						}),
						layout.Rigid(func(gtx C) D {
							if g.CurMHz == 0 && g.HwMax == 0 {
								return D{}
							}
							return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
								layout.Rigid(th.Faint("Clock speed").Layout),
								layout.Rigid(func(gtx C) D {
									v := "Resting"
									switch {
									case g.CurMHz > 0:
										v = fmt.Sprintf("%d MHz", g.CurMHz)
									case !g.Idle && g.ReqMHz > 0:
										// Sampled between frames; show the speed it runs at.
										v = fmt.Sprintf("%d MHz", g.ReqMHz)
									}
									return th.Text(ui.TextStyle{Size: 20, Weight: font.SemiBold}, th.P.Text, v).Layout(gtx)
								}),
								layout.Rigid(func(gtx C) D {
									if g.HwMax == 0 {
										return D{}
									}
									return th.Faint(fmt.Sprintf("up to %d MHz", g.HwMax)).Layout(gtx)
								}),
							)
						}),
					)
				}),
				layout.Rigid(func(gtx C) D {
					if len(c.hist.vals) < 5 {
						return D{}
					}
					return layout.Inset{Top: ui.S4}.Layout(gtx, func(gtx C) D {
						return th.Sparkline(gtx, c.hist.vals, th.P.Chart[3], 40)
					})
				}),
			)
		})
	})
}

func gpuSubtitle(g sys.GPU) string {
	var parts []string
	if g.Integrated {
		parts = append(parts, "Built into the processor")
	} else {
		parts = append(parts, "Dedicated graphics card")
	}
	if g.Driver != "" {
		parts = append(parts, g.Driver+" driver")
	}
	if g.PowerCapW > 0 {
		limit := fmt.Sprintf("power limit %.0f W", g.PowerCapW)
		if g.PowerCapMaxW > g.PowerCapW {
			limit += fmt.Sprintf(" (up to %.0f W)", g.PowerCapMaxW)
		}
		parts = append(parts, limit)
	}
	if g.Idle {
		parts = append(parts, "asleep while idle")
	}
	return strings.Join(parts, " · ")
}

func (p *graphicsPage) shownMode(g sys.GPU, c *gpuCtl) sys.GPUMode {
	if c.busy {
		return c.pending
	}
	return g.Mode
}

func (p *graphicsPage) modeBadge(gtx C, g sys.GPU, c *gpuCtl) D {
	th := p.a.th
	label := map[sys.GPUMode]string{sys.GPUSaver: "Battery saver", sys.GPUBalanced: "Balanced", sys.GPUMax: "Maximum performance", sys.GPUCustom: "Custom speed"}[p.shownMode(g, c)]
	if label == "" || (!g.CanClock && len(g.Levels) == 0) {
		return D{}
	}
	return th.Badge(gtx, label, th.P.Accent, th.P.AccentSoft)
}

func (p *graphicsPage) modes(gtx C, g sys.GPU, c *gpuCtl) D {
	cur := p.shownMode(g, c)
	saverDesc := "Lower clocks. Cooler, quieter and easier on the battery."
	maxDesc := "Full speed whenever the GPU is working. Uses more power and runs warmer."
	if g.CanClock {
		_, hi := sys.ClockTargets(g, sys.GPUSaver)
		saverDesc = fmt.Sprintf("Caps the GPU at %d MHz. Cooler, quieter and easier on the battery.", hi)
		maxDesc = fmt.Sprintf("Holds %d MHz whenever the GPU is working. Uses more power and runs warmer.", g.HwMax)
	}
	if p.hasPP {
		maxDesc += " Also sets the power mode to Performance."
	}
	tiles := []struct {
		ic          *widget.Icon
		title, desc string
	}{
		{ui.IcBatterySaver, "Battery saver", saverDesc},
		{ui.IcBalance, "Balanced", "Speeds up only when needed. The normal setting."},
		{ui.IcBolt, "Maximum", maxDesc},
	}
	var cells []W
	for i, t := range tiles {
		i, t := i, t
		cells = append(cells, func(gtx C) D {
			return p.modeTile(gtx, &c.modes[i], t.ic, t.title, t.desc, cur == gpuModes[i], c.busy && cur == gpuModes[i], i == 2)
		})
	}
	return grid(gtx, columnsFor(gtx, 220, 3), 12, cells)
}

func (p *graphicsPage) modeTile(gtx C, click *widget.Clickable, ic *widget.Icon, title, desc string, selected, working, hot bool) D {
	th := p.a.th
	return click.Layout(gtx, func(gtx C) D {
		w := gtx.Constraints.Max.X
		r := gtx.Dp(ui.RadiusCard)
		accent := th.P.Accent
		if hot {
			accent = th.P.Chart[2]
		}
		m := op.Record(gtx.Ops)
		dims := layout.UniformInset(ui.S4).Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return th.IconTile(gtx, ic, accent, 36) }),
						layout.Rigid(func(gtx C) D {
							switch {
							case working:
								return th.Spinner(gtx, 18)
							case selected:
								return ui.Icon(gtx, ui.IcCheckCircle, 22, th.P.Accent)
							}
							return D{}
						}),
					)
				}),
				layout.Rigid(ui.Spacer(0, 12)),
				layout.Rigid(th.Text(ui.TTitle, th.P.Text, title).Layout),
				layout.Rigid(ui.Spacer(0, 2)),
				layout.Rigid(th.Muted(desc).Layout),
			)
		})
		call := m.Stop()
		h := max(dims.Size.Y, gtx.Constraints.Min.Y)
		rect := image.Rectangle{Max: image.Pt(w, h)}
		border, bg := th.P.Border, th.P.Surface
		bw := max(1, gtx.Dp(1))
		switch {
		case selected:
			border, bw = th.P.Accent, gtx.Dp(2)
			bg = ui.Mix(th.P.Surface, th.P.Accent, 0.06)
		case click.Hovered():
			bg = ui.Mix(th.P.Surface, th.P.Text, 0.03)
		}
		ui.FillRRect(gtx.Ops, rect, r, border)
		ui.FillRRect(gtx.Ops, rect.Inset(bw), max(0, r-bw), bg)
		call.Add(gtx.Ops)
		ui.Pointer(gtx, rect.Max)
		return D{Size: rect.Max}
	})
}

func (p *graphicsPage) options(gtx C, g sys.GPU, c *gpuCtl) D {
	th := p.a.th
	rows := []W{
		func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcHistory, Title: "Keep after restart", Wrap: true,
				Subtitle: "Off: the GPU goes back to Balanced when you restart. Changing the mode needs administrator permission.",
				Trailing: func(gtx C) D { return th.SwitchState(gtx, &c.keep, c.busy) }})
		},
	}
	if g.CanClock {
		rows = append(rows, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcTune, Title: "Custom speed range", Subtitle: fmt.Sprintf("Now %d–%d MHz", g.Min, g.Max),
				Click: &c.advBtn, Trailing: func(gtx C) D {
					ic := ui.IcChevronRight
					if c.advanced {
						ic = ui.IcExpandMore
					}
					return ui.Icon(gtx, ic, 20, th.P.TextFaint)
				}})
		})
		if c.advanced {
			slider := func(title string, f *widget.Float) W {
				return func(gtx C) D {
					return th.Row(gtx, ui.Row{Title: title, Trailing: th.Value(fmt.Sprintf("%d MHz", sliderMHz(g, f.Value))),
						Below: func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return th.Slider(gtx, f)
						}})
				}
			}
			rows = append(rows, slider("Lowest speed", &c.lo), slider("Highest speed", &c.hi))
		}
	}
	return th.List(gtx, rows...)
}

func (p *graphicsPage) dualBlocks() []W {
	th := p.a.th
	var blocks []W
	if p.prime != "" {
		sel := map[string]int{"on-demand": 0, "nvidia": 1, "intel": 2}[p.prime]
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Graphics mode") }, func(gtx C) D {
			return th.List(gtx, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcSwap, Title: "Which GPU runs the desktop", Wrap: true,
					Subtitle: "On demand uses the dedicated GPU only for apps you choose. NVIDIA always uses it; best performance, shortest battery. Changes need a restart.",
					Below: func(gtx C) D {
						return th.Segmented(gtx, &p.primeSeg, []string{"On demand", "NVIDIA always", "Built-in only"}, sel)
					}})
			})
		})
	}
	blocks = append(blocks, func(gtx C) D {
		return th.SectionWith(gtx, "Apps on the dedicated GPU", func(gtx C) D {
			return th.Button(&p.pick, "Choose app…", ui.Ghost).WithIcon(ui.IcAdd).WithSmall().Layout(gtx)
		})
	}, func(gtx C) D {
		if !p.appsReady {
			return th.Card(gtx, func(gtx C) D { return th.Loading(gtx, "Reading apps…") })
		}
		if len(p.apps) == 0 {
			return th.List(gtx, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcGPU, Wrap: true, Title: "No apps chosen yet",
					Subtitle: "Games and 3D apps you add here always start on the dedicated GPU. Everything else stays on the built-in one to save battery."})
			})
		}
		var rows []W
		for i := range p.apps {
			ap := &p.apps[i]
			rows = append(rows, func(gtx C) D {
				return th.Row(gtx, ui.Row{Leading: func(gtx C) D { return p.a.appIcon(gtx, ap.iconPath(), ap.entry.Name, 32) },
					Title: ap.entry.Name, Subtitle: "Starts on the dedicated GPU",
					Trailing: func(gtx C) D { return th.Switch(gtx, &ap.on) }})
			})
		}
		return th.List(gtx, rows...)
	})
	return blocks
}

func (g *gpuApp) iconPath() string { return g.icon }

func (p *graphicsPage) pickApp() {
	var search widget.Editor
	search.SingleLine = true
	var all []sys.App
	var icons []string
	var clicks []widget.Clickable
	Async(p.a, func() []sys.App { return sys.InstalledApps() }, func(apps []sys.App) {
		all = apps
		icons = make([]string, len(apps))
		clicks = make([]widget.Clickable, len(apps))
		Async(p.a, func() []string {
			out := make([]string, len(apps))
			for i, a := range apps {
				out[i] = sys.FindIcon(a.Icon)
			}
			return out
		}, func(ic []string) { icons = ic })
	})
	list := widget.List{List: layout.List{Axis: layout.Vertical}}
	d := &ui.Dialog{Title: "Choose an app", Message: "It will start on the dedicated GPU from now on.", CancelText: "Close", Width: 460}
	focused := false
	d.Body = func(gtx C) D {
		th := p.a.th
		if !focused {
			gtx.Execute(keyFocus(&search))
			focused = true
		}
		q := strings.ToLower(strings.TrimSpace(search.Text()))
		var vis []int
		for i, a := range all {
			if q == "" || strings.Contains(strings.ToLower(a.Name), q) {
				vis = append(vis, i)
			}
		}
		for _, i := range vis {
			if clicks[i].Clicked(gtx) {
				e := all[i].DesktopEntry
				icon := icons[i]
				p.a.ov.Close(d)
				p.a.Do(e.Name+" will use the dedicated GPU", func() error { return sys.SetAppDedicatedGPU(e, true) }, func(err error) {
					if err != nil {
						return
					}
					for _, ap := range p.apps {
						if ap.entry.ID == e.ID {
							return
						}
					}
					ap := gpuApp{entry: e, icon: icon}
					ap.on.Value = true
					p.apps = append(p.apps, ap)
				})
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return th.Field(gtx, &search, "Search apps", ui.IcSearch) }),
			layout.Rigid(ui.Spacer(0, 10)),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.Y = gtx.Dp(340)
				gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
				return th.Card(gtx, func(gtx C) D {
					if all == nil {
						return th.Loading(gtx, "Reading apps…")
					}
					return list.List.Layout(gtx, len(vis), func(gtx C, k int) D {
						i := vis[k]
						return th.Row(gtx, ui.Row{Leading: func(gtx C) D { return p.a.appIcon(gtx, icons[i], all[i].Name, 28) },
							Title: all[i].Name, Click: &clicks[i]})
					})
				})
			}),
		)
	}
	p.a.Dialog(d)
}
