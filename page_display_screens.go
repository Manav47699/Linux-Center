package main

import (
	"fmt"
	"math"
	"sort"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// Resolution, refresh rate, scale and arrangement on the Display page.

type screenCtl struct {
	res, main, left widget.Clickable
	on              widget.Bool
	hzSeg, scaleSeg ui.Segmented
}

type screensUI struct {
	backend sys.DisplayBackend
	loaded  bool
	screens []sys.Screen
	ctl     map[string]*screenCtl
	busy    bool
}

func (p *displayPage) loadScreens() {
	Async(p.a, func() screensUI {
		var s screensUI
		s.backend = sys.DetectDisplayBackend()
		if s.backend != nil {
			s.screens, _ = s.backend.Read()
		}
		return s
	}, func(s screensUI) {
		if p.scr.ctl == nil {
			p.scr.ctl = map[string]*screenCtl{}
		}
		p.scr.backend, p.scr.screens, p.scr.loaded = s.backend, s.screens, true
		for _, sc := range s.screens {
			c := p.scr.ctl[sc.Connector]
			if c == nil {
				c = &screenCtl{}
				p.scr.ctl[sc.Connector] = c
			}
			c.on.Value = sc.Enabled
		}
	})
}

func cloneScreens(s []sys.Screen) []sys.Screen {
	out := make([]sys.Screen, len(s))
	copy(out, s)
	return out
}

// distinct resolutions, largest first.
func resolutions(s sys.Screen) [][2]int {
	seen := map[[2]int]bool{}
	var out [][2]int
	for _, m := range s.Modes {
		k := [2]int{m.W, m.H}
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i][0]*out[i][1] > out[j][0]*out[j][1] })
	return out
}

// ratesFor lists refresh-rate modes for the current resolution, one per
// whole-number rate, fastest first.
func ratesFor(s sys.Screen) []sys.ScreenMode {
	cur, _ := s.CurrentMode()
	seen := map[int]bool{}
	var out []sys.ScreenMode
	for _, m := range s.Modes {
		if m.W != cur.W || m.H != cur.H {
			continue
		}
		hz := int(math.Round(m.Hz))
		if seen[hz] && m.ID != cur.ID {
			continue
		}
		if seen[hz] {
			// Keep the current mode as the representative of its rate.
			for i := range out {
				if int(math.Round(out[i].Hz)) == hz {
					out[i] = m
				}
			}
			continue
		}
		seen[hz] = true
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Hz > out[j].Hz })
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

var nicePercents = map[int]bool{100: true, 125: true, 150: true, 175: true, 200: true, 250: true, 300: true}

func scalesFor(s sys.Screen) []float64 {
	cur, _ := s.CurrentMode()
	var out []float64
	for _, sc := range cur.Scales {
		pct := int(math.Round(sc*100/25) * 25)
		if nicePercents[pct] || math.Abs(sc-s.Scale) < 0.01 {
			out = append(out, sc)
		}
	}
	if len(out) == 0 {
		out = []float64{1}
	}
	return out
}

// pickMode finds the mode for a resolution, keeping the refresh rate as
// close as possible to what it was.
func pickMode(s sys.Screen, w, h int) string {
	cur, _ := s.CurrentMode()
	best, bestD := "", math.MaxFloat64
	for _, m := range s.Modes {
		if m.W != w || m.H != h {
			continue
		}
		d := math.Abs(m.Hz - cur.Hz)
		if m.Preferred {
			d -= 0.5
		}
		if d < bestD {
			best, bestD = m.ID, d
		}
	}
	return best
}

// fixScale snaps the scale to one the new mode allows.
func fixScale(s *sys.Screen) {
	m, _ := s.CurrentMode()
	if len(m.Scales) == 0 {
		return
	}
	best, bestD := m.Scales[0], math.MaxFloat64
	for _, sc := range m.Scales {
		if d := math.Abs(sc - s.Scale); d < bestD {
			best, bestD = sc, d
		}
	}
	s.Scale = best
}

// tryScreens applies a new configuration temporarily and asks the user to
// keep it; otherwise it goes back after 15 seconds.
func (p *displayPage) tryScreens(next []sys.Screen, order []string) {
	a, sc := p.a, &p.scr
	b := sc.backend
	old := cloneScreens(sc.screens)
	sys.ArrangeLeftToRight(next, order, b.LogicalLayout())
	sc.busy = true
	Async(a, func() error {
		if err := sys.VerifyDisplayConfig(b, next); err != nil {
			return err
		}
		return b.Apply(next, false)
	}, func(err error) {
		if err != nil {
			sc.busy = false
			a.Error(fmt.Errorf("that setting didn't work: %w", err))
			p.loadScreens()
			return
		}
		p.loadScreens()
		deadline := time.Now().Add(15 * time.Second)
		done := false
		revert := func() {
			if done {
				return
			}
			done = true
			a.Do("Screen settings put back", func() error { return b.Apply(old, false) }, func(error) {
				sc.busy = false
				p.loadScreens()
			})
		}
		var d *ui.Dialog
		d = &ui.Dialog{Title: "Keep these display settings?", ConfirmText: "Keep", CancelText: "Go back",
			OnCancel: revert}
		d.OnConfirm = func() bool {
			done = true
			a.Do("", func() error {
				if b.Persistent() {
					return b.Apply(next, true)
				}
				return nil
			}, func(error) {
				sc.busy = false
				p.loadScreens()
			})
			return true
		}
		d.Body = func(gtx C) D {
			left := int(math.Ceil(time.Until(deadline).Seconds()))
			if left <= 0 {
				a.ov.Close(d)
				revert()
				return D{}
			}
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(250 * time.Millisecond)})
			msg := fmt.Sprintf("Going back to the previous settings in %d seconds.", left)
			if !b.Persistent() {
				msg += " This compositor doesn't save the change: add it to its config file to keep it after logging out."
			}
			return a.th.Muted(msg).Layout(gtx)
		}
		a.Dialog(d)
	})
}

func (p *displayPage) resolutionDialog(idx int) {
	a, sc := p.a, &p.scr
	s := sc.screens[idx]
	res := resolutions(s)
	clicks := make([]widget.Clickable, len(res))
	var list widget.List
	list.Axis = layout.Vertical
	cur, _ := s.CurrentMode()
	pref := [2]int{}
	for _, m := range s.Modes {
		if m.Preferred {
			pref = [2]int{m.W, m.H}
		}
	}
	var d *ui.Dialog
	d = &ui.Dialog{Title: "Resolution for " + s.Title, ConfirmText: "Close", CancelText: "-", Width: 420, OnConfirm: func() bool { return true }}
	d.Body = func(gtx C) D {
		th := a.th
		for i := range clicks {
			if clicks[i].Clicked(gtx) {
				a.ov.Close(d)
				if res[i] == [2]int{cur.W, cur.H} {
					return D{}
				}
				next := cloneScreens(sc.screens)
				next[idx].Mode = pickMode(next[idx], res[i][0], res[i][1])
				fixScale(&next[idx])
				p.tryScreens(next, sys.ScreenOrder(sc.screens))
				return D{}
			}
		}
		gtx.Constraints.Max.Y = gtx.Dp(380)
		return th.Card(gtx, func(gtx C) D {
			l := material.List(th.Theme, &list)
			styleScrollbar(&l, th)
			return l.Layout(gtx, len(res), func(gtx C, i int) D {
				r := res[i]
				sub := ""
				if r == pref {
					sub = "Recommended"
				}
				return th.Row(gtx, ui.Row{Title: fmt.Sprintf("%d × %d", r[0], r[1]), Subtitle: sub, Click: &clicks[i],
					Selected: r == [2]int{cur.W, cur.H}})
			})
		})
	}
	a.Dialog(d)
}

func (p *displayPage) handleScreens(gtx C) {
	sc := &p.scr
	if sc.busy {
		return
	}
	enabled := 0
	for _, s := range sc.screens {
		if s.Enabled {
			enabled++
		}
	}
	for i, s := range sc.screens {
		c := sc.ctl[s.Connector]
		if c == nil {
			continue
		}
		if c.res.Clicked(gtx) {
			p.resolutionDialog(i)
			return
		}
		if j, ok := c.hzSeg.Update(gtx); ok {
			rates := ratesFor(s)
			if j < len(rates) && rates[j].ID != s.Mode {
				next := cloneScreens(sc.screens)
				next[i].Mode = rates[j].ID
				fixScale(&next[i])
				p.tryScreens(next, sys.ScreenOrder(sc.screens))
				return
			}
		}
		if j, ok := c.scaleSeg.Update(gtx); ok {
			scales := scalesFor(s)
			if j < len(scales) && math.Abs(scales[j]-s.Scale) > 0.001 {
				next := cloneScreens(sc.screens)
				next[i].Scale = scales[j]
				p.tryScreens(next, sys.ScreenOrder(sc.screens))
				return
			}
		}
		if c.main.Clicked(gtx) {
			next := cloneScreens(sc.screens)
			for k := range next {
				next[k].Primary = k == i
			}
			p.tryScreens(next, sys.ScreenOrder(sc.screens))
			return
		}
		if c.left.Clicked(gtx) {
			order := sys.ScreenOrder(sc.screens)
			for k := 1; k < len(order); k++ {
				if order[k] == s.Connector {
					order[k-1], order[k] = order[k], order[k-1]
				}
			}
			p.tryScreens(cloneScreens(sc.screens), order)
			return
		}
		if c.on.Update(gtx) {
			if !c.on.Value && enabled <= 1 {
				c.on.Value = true
				p.a.Error(errText("At least one screen must stay on"))
				return
			}
			next := cloneScreens(sc.screens)
			next[i].Enabled = c.on.Value
			if next[i].Enabled && next[i].Mode == "" {
				for _, m := range next[i].Modes {
					if m.Preferred || next[i].Mode == "" {
						next[i].Mode = m.ID
					}
				}
				fixScale(&next[i])
			}
			order := sys.ScreenOrder(sc.screens)
			if c.on.Value {
				order = append(order, s.Connector)
			}
			p.tryScreens(next, order)
			return
		}
	}
}

func (p *displayPage) screenBlocks() []W {
	th, sc := p.a.th, &p.scr
	if !sc.loaded || sc.backend == nil || len(sc.screens) == 0 {
		return nil
	}
	enabled := 0
	for _, s := range sc.screens {
		if s.Enabled {
			enabled++
		}
	}
	order := sys.ScreenOrder(sc.screens)
	var blocks []W
	for i := range sc.screens {
		i := i
		blocks = append(blocks, func(gtx C) D {
			s := sc.screens[i]
			c := sc.ctl[s.Connector]
			if c == nil {
				return D{}
			}
			cur, _ := s.CurrentMode()
			ic := ui.IcMonitor
			if s.Builtin {
				ic = ui.IcLaptop
			}
			var rows []W
			rows = append(rows, func(gtx C) D {
				sub := s.Connector
				if s.Enabled {
					sub = fmt.Sprintf("%d × %d · %.0f Hz · %s", cur.W, cur.H, cur.Hz, s.Connector)
				} else {
					sub = "Off · " + s.Connector
				}
				return th.Row(gtx, ui.Row{Leading: func(gtx C) D { return th.IconTile(gtx, ic, th.P.Accent, 36) }, Title: s.Title, Subtitle: sub,
					Trailing: func(gtx C) D {
						return flexRow(gtx,
							func(gtx C) D {
								if s.Primary && enabled > 1 {
									return th.Badge(gtx, "Main screen", th.P.Accent, th.P.AccentSoft)
								}
								return D{}
							},
							func(gtx C) D {
								if len(sc.screens) < 2 {
									return D{}
								}
								if sc.busy {
									return th.Spinner(gtx, 18)
								}
								return th.Switch(gtx, &c.on)
							})
					}})
			})
			if !s.Enabled {
				return th.List(gtx, rows...)
			}
			rows = append(rows, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcAspect, Title: "Resolution", Click: &c.res, Chevron: true,
					Trailing: th.Value(fmt.Sprintf("%d × %d", cur.W, cur.H))})
			})
			if rates := ratesFor(s); len(rates) > 1 {
				rows = append(rows, func(gtx C) D {
					labels := make([]string, len(rates))
					sel := -1
					for j, m := range rates {
						labels[j] = fmt.Sprintf("%.0f Hz", m.Hz)
						if m.ID == s.Mode {
							sel = j
						}
					}
					return th.Row(gtx, ui.Row{Icon: ui.IcSpeed, Title: "Refresh rate", Subtitle: "Higher is smoother but uses more power",
						Below: func(gtx C) D { return th.Segmented(gtx, &c.hzSeg, labels, sel) }})
				})
			}
			if sc.backend.CanScale() {
				if scales := scalesFor(s); len(scales) > 1 {
					rows = append(rows, func(gtx C) D {
						labels := make([]string, len(scales))
						sel := -1
						for j, v := range scales {
							labels[j] = fmt.Sprintf("%.0f%%", math.Round(v*100/25)*25)
							if math.Abs(v-s.Scale) < 0.001 {
								sel = j
							}
						}
						return th.Row(gtx, ui.Row{Icon: ui.IcText, Title: "Size of text and apps", Subtitle: "Make everything bigger on high-resolution screens",
							Below: func(gtx C) D { return th.Segmented(gtx, &c.scaleSeg, labels, sel) }})
					})
				}
			}
			if enabled > 1 {
				rows = append(rows, func(gtx C) D {
					pos := 0
					for k, n := range order {
						if n == s.Connector {
							pos = k
						}
					}
					where := []string{"Leftmost", "Second from left", "Third from left", "Fourth from left"}[min(pos, 3)]
					return th.Row(gtx, ui.Row{Icon: ui.IcDevices, Title: "Position", Subtitle: where,
						Trailing: func(gtx C) D {
							return flexRow(gtx,
								func(gtx C) D {
									if pos == 0 {
										return D{}
									}
									return th.Button(&c.left, "Move left", ui.Ghost).WithSmall().Layout(gtx)
								},
								func(gtx C) D {
									if s.Primary {
										return D{}
									}
									return th.Button(&c.main, "Make main", ui.Secondary).WithSmall().Layout(gtx)
								})
						}})
				})
			}
			return th.List(gtx, rows...)
		}, func(gtx C) D { return layout.Spacer{Height: ui.S3}.Layout(gtx) })
	}
	return append([]W{func(gtx C) D { return th.Section(gtx, "Screens") }}, blocks...)
}
