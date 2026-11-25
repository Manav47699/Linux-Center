package main

import (
	"fmt"

	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// GPU power limits and gaming helpers on the Graphics page.

type powerLimitRow struct {
	l     sys.GPUPowerLimit
	f     widget.Float
	dirty bool
	reset widget.Clickable
	busy  bool
}

type gfxExtra struct {
	limits  []*powerLimitRow
	gaming  sys.GamingStatus
	loaded  bool
	mango   widget.Bool
	install widget.Clickable
	busy    bool
}

func (p *graphicsPage) loadExtra() {
	type st struct {
		l []sys.GPUPowerLimit
		g sys.GamingStatus
	}
	Async(p.a, func() st { return st{sys.ReadGPUPowerLimits(), sys.ReadGamingStatus()} }, func(s st) {
		x := &p.extra
		x.loaded, x.gaming = true, s.g
		x.mango.Value = s.g.MangoHudGlobal
		x.limits = x.limits[:0]
		for _, l := range s.l {
			r := &powerLimitRow{l: l}
			r.f.Value = float32((l.CurW - l.MinW) / (l.MaxW - l.MinW))
			x.limits = append(x.limits, r)
		}
	})
}

func (r *powerLimitRow) watts() float64 {
	return float64(int(r.l.MinW + float64(r.f.Value)*(r.l.MaxW-r.l.MinW) + 0.5))
}

func (p *graphicsPage) handleExtra(gtx C) {
	a, x := p.a, &p.extra
	for _, r := range x.limits {
		r := r
		if r.f.Update(gtx) {
			r.dirty = true
		}
		set := func(w float64) {
			r.busy = true
			l := r.l
			a.Do(fmt.Sprintf("Power limit set to %.0f W until restart", w), func() error { return sys.SetGPUPowerLimit(l, w) }, func(error) {
				r.busy = false
				p.loadExtra()
			})
		}
		if r.dirty && !r.f.Dragging() && !r.busy {
			r.dirty = false
			set(r.watts())
		}
		if r.reset.Clicked(gtx) && !r.busy && r.l.DefW > 0 {
			set(r.l.DefW)
		}
	}
	if x.mango.Update(gtx) {
		on := x.mango.Value
		msg := "The MangoHud overlay will show in games after you log in again"
		if !on {
			msg = "MangoHud overlay turned off from the next login"
		}
		a.Do(msg, func() error { return sys.SetMangoHudGlobal(on) }, nil)
	}
	if x.install.Clicked(gtx) && !x.busy {
		x.busy = true
		var pkgs []string
		if !x.gaming.GameMode {
			pkgs = append(pkgs, "gamemode")
		}
		if !x.gaming.MangoHud {
			pkgs = append(pkgs, "mangohud")
		}
		a.Do("Gaming tools installed", func() error { return sys.InstallPackages(pkgs...) }, func(error) { x.busy = false; p.loadExtra() })
	}
}

func (p *graphicsPage) extraBlocks() []W {
	th, x := p.a.th, &p.extra
	if !x.loaded {
		return nil
	}
	var blocks []W
	if len(x.limits) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Power limit") }, func(gtx C) D {
			rows := make([]W, len(x.limits))
			for i, r := range x.limits {
				r := r
				rows[i] = func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcBolt, Title: r.l.Name,
						Subtitle: "Lower uses less power and runs cooler and quieter, with a little less speed. Goes back to normal when you restart.", Wrap: true,
						Trailing: th.Value(fmt.Sprintf("%.0f W", r.watts())),
						Below: func(gtx C) D {
							return flexRow(gtx,
								func(gtx C) D {
									gtx.Constraints.Min.X = gtx.Dp(300)
									gtx.Constraints.Max.X = gtx.Constraints.Min.X
									return th.Slider(gtx, &r.f)
								},
								func(gtx C) D {
									if r.l.DefW <= 0 || r.watts() == r.l.DefW {
										return D{}
									}
									return th.Button(&r.reset, fmt.Sprintf("Default (%.0f W)", r.l.DefW), ui.Ghost).WithSmall().Layout(gtx)
								})
						}})
				}
			}
			return th.List(gtx, rows...)
		})
	}
	g := x.gaming
	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Gaming") }, func(gtx C) D {
		var rows []W
		if g.GameMode {
			rows = append(rows, func(gtx C) D {
				sub := "Installed. Games that support it switch the computer to full speed while they run"
				if g.GameModeClients > 0 {
					sub = fmt.Sprintf("Active for %d game(s) right now", g.GameModeClients)
				}
				return th.Row(gtx, ui.Row{Icon: ui.IcGPU, Title: "GameMode", Subtitle: sub, Wrap: true})
			})
		}
		if g.MangoHud {
			rows = append(rows, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcSpeed, Title: "Show frame rate in games (MangoHud)",
					Subtitle: "Shows FPS, temperatures and load on top of every game and Vulkan app. Takes effect after logging in again", Wrap: true,
					Trailing: func(gtx C) D { return th.Switch(gtx, &x.mango) }})
			})
		}
		if g.GameMode || g.MangoHud {
			opts := "%command%"
			if g.MangoHud {
				opts = "mangohud " + opts
			}
			if g.GameMode {
				opts = "gamemoderun " + opts
			}
			rows = append(rows, statusRow(th, ui.IcInfo, "Using them with Steam",
				"In a game's Properties, set Launch Options to: "+opts, nil))
		}
		if !g.GameMode || !g.MangoHud {
			rows = append(rows, func(gtx C) D {
				var trail W
				if sys.CanInstallPackages() {
					trail = th.Button(&x.install, "Install", ui.Secondary).WithSmall().WithBusy(x.busy).Layout
				}
				return th.Row(gtx, ui.Row{Icon: ui.IcAdd, Title: "Add gaming tools",
					Subtitle: "GameMode boosts performance while you play; MangoHud shows the frame rate", Wrap: true, Trailing: trail})
			})
		}
		return th.List(gtx, rows...)
	})
	return blocks
}
