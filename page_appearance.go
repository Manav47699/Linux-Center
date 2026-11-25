package main

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type wallpaperTile struct {
	path  string
	click widget.Clickable
}

type appearancePage struct {
	a    *App
	list widget.List

	loaded            bool
	dark              bool
	canDark           bool
	lightBtn, darkBtn widget.Clickable
	accents           []sys.Accent
	accent            string
	accentClicks      []widget.Clickable
	walls             []*wallpaperTile
	current           string
	canWall           bool
	pick              widget.Clickable
	appTheme          ui.Segmented

	textScale  gSlider
	animations gToggle
	hotCorners gToggle
	dockPos    gChoice
	dockSize   gSlider
	dockAuto   gToggle
	dockExtend gToggle
}

func newAppearancePage(a *App) Page {
	d := sys.SchemaDock
	return &appearancePage{a: a,
		textScale:  gSlider{schema: sys.SchemaInterface, key: "text-scaling-factor", min: 0.8, max: 1.6},
		animations: gToggle{schema: sys.SchemaInterface, key: "enable-animations"},
		hotCorners: gToggle{schema: sys.SchemaInterface, key: "enable-hot-corners"},
		dockPos:    gChoice{schema: d, key: "dock-position", values: []string{"LEFT", "BOTTOM", "RIGHT"}, labels: []string{"Left", "Bottom", "Right"}},
		dockSize:   gSlider{schema: d, key: "dash-max-icon-size", min: 16, max: 64, integer: true},
		dockAuto:   gToggle{schema: d, key: "dock-fixed", invert: true},
		dockExtend: gToggle{schema: d, key: "extend-height"},
	}
}

func (p *appearancePage) Title() string      { return "Appearance" }
func (p *appearancePage) Subtitle() string   { return "Style, colours, wallpaper and the dock" }
func (p *appearancePage) Icon() *widget.Icon { return ui.IcAppearance }
func (p *appearancePage) Keywords() string {
	return "dark mode light theme accent colour color wallpaper background text size font scale dock taskbar animations hot corner"
}

type appearanceState struct {
	dark, canDark, canWall bool
	accents                []sys.Accent
	accent, current        string
	walls                  []string
}

func (p *appearancePage) Show() {
	p.a.loadSettings([]*gToggle{&p.animations, &p.hotCorners, &p.dockAuto, &p.dockExtend},
		[]*gChoice{&p.dockPos}, []*gSlider{&p.textScale, &p.dockSize})
	Async(p.a, func() appearanceState {
		var s appearanceState
		s.dark, s.canDark = sys.DarkMode(), sys.CanSetDarkMode()
		s.accents, s.accent = sys.Accents()
		s.canWall = sys.CanSetWallpaper()
		if s.canWall {
			s.walls = sys.Wallpapers()
			s.current = sys.CurrentWallpaper()
		}
		return s
	}, func(s appearanceState) {
		p.loaded = true
		p.dark, p.canDark, p.canWall = s.dark, s.canDark, s.canWall
		p.accents, p.accent, p.current = s.accents, s.accent, s.current
		p.accentClicks = make([]widget.Clickable, len(s.accents))
		old := map[string]*wallpaperTile{}
		for _, w := range p.walls {
			old[w.path] = w
		}
		p.walls = nil
		for _, w := range s.walls {
			t := old[w]
			if t == nil {
				t = &wallpaperTile{path: w}
			}
			p.walls = append(p.walls, t)
		}
	})
}

func (p *appearancePage) Tick() {}

func (p *appearancePage) setDark(dark bool) {
	if dark == p.dark {
		return
	}
	p.dark = dark
	p.a.Do("", func() error { return sys.SetDarkMode(dark) }, func(err error) {
		if err == nil {
			p.a.systemDark = dark
			p.a.applyTheme()
		}
	})
}

func (p *appearancePage) handle(gtx C) {
	a := p.a
	if p.lightBtn.Clicked(gtx) {
		p.setDark(false)
	}
	if p.darkBtn.Clicked(gtx) {
		p.setDark(true)
	}
	for i := range p.accentClicks {
		if p.accentClicks[i].Clicked(gtx) {
			id := p.accents[i].ID
			p.accent = id
			a.Do("", func() error { return sys.SetAccent(id) }, nil)
		}
	}
	for _, w := range p.walls {
		if w.click.Clicked(gtx) {
			path := w.path
			p.current = path
			a.Do("Wallpaper changed", func() error { return sys.SetWallpaper(path) }, nil)
		}
	}
	if p.pick.Clicked(gtx) {
		Async(a, func() string {
			path, err := sys.PickFile("Choose a wallpaper", "Images", []string{"*.jpg", "*.jpeg", "*.png", "*.webp", "*.JPG", "*.JPEG", "*.PNG"})
			if err != nil {
				return ""
			}
			return path
		}, func(path string) {
			if path == "" {
				return
			}
			p.current = path
			p.walls = append([]*wallpaperTile{{path: path}}, p.walls...)
			a.Do("Wallpaper changed", func() error { return sys.SetWallpaper(path) }, nil)
		})
	}
	if i, ok := p.appTheme.Update(gtx); ok {
		a.cfg.Theme = []string{"system", "light", "dark"}[i]
		a.cfg.save()
		a.applyTheme()
	}
}

func (p *appearancePage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	p.handle(gtx)
	var blocks []W
	if p.canDark {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Style") }, func(gtx C) D {
			return grid(gtx, 2, 14, []W{
				func(gtx C) D { return p.styleTile(gtx, &p.lightBtn, "Light", false) },
				func(gtx C) D { return p.styleTile(gtx, &p.darkBtn, "Dark", true) },
			})
		})
	}
	if len(p.accents) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Accent colour") }, func(gtx C) D {
			return th.Card(gtx, func(gtx C) D {
				return layout.UniformInset(ui.S4).Layout(gtx, func(gtx C) D {
					var kids []layout.FlexChild
					for i, ac := range p.accents {
						i, ac := i, ac
						kids = append(kids, layout.Rigid(func(gtx C) D {
							return layout.Inset{Right: ui.S3}.Layout(gtx, func(gtx C) D { return p.swatch(gtx, &p.accentClicks[i], ac) })
						}))
					}
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
				})
			})
		})
	}
	if p.canWall {
		blocks = append(blocks, func(gtx C) D {
			return th.SectionWith(gtx, "Wallpaper", func(gtx C) D {
				if !sys.CanPickFile() {
					return D{}
				}
				return th.Button(&p.pick, "Choose image…", ui.Ghost).WithIcon(ui.IcImage).WithSmall().Layout(gtx)
			})
		}, func(gtx C) D {
			if len(p.walls) == 0 {
				return th.Card(gtx, func(gtx C) D {
					return th.Empty(gtx, ui.IcWallpaper, "No wallpapers found", "Use “Choose image…” to pick any picture.")
				})
			}
			cells := make([]W, len(p.walls))
			for i, w := range p.walls {
				w := w
				cells[i] = func(gtx C) D { return p.wallTile(gtx, w) }
			}
			return grid(gtx, columnsFor(gtx, 170, 5), 12, cells)
		})
	}
	rows := []W{
		a.sliderRow(&p.textScale, ui.IcText, "Text size", func(v float64) string { return fmt.Sprintf("%.0f%%", v*100) }),
		a.toggleRow(&p.animations, ui.IcAnimation, "Animations", "Smooth transitions for windows and menus"),
		a.toggleRow(&p.hotCorners, ui.IcTune, "Hot corner", "Open the overview by pushing the pointer to the top-left corner"),
	}
	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Desktop") }, func(gtx C) D { return th.List(gtx, rows...) })
	if p.dockPos.ok {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Dock") }, func(gtx C) D {
			return th.List(gtx,
				a.choiceRow(&p.dockPos, ui.IcDock, "Position on screen", ""),
				a.sliderRow(&p.dockSize, ui.IcApps, "Icon size", func(v float64) string { return fmt.Sprintf("%.0f px", v) }),
				a.toggleRow(&p.dockAuto, ui.IcVisibilityOff, "Auto-hide", "Hide the dock when a window overlaps it"),
				a.toggleRow(&p.dockExtend, ui.IcMaximize, "Panel mode", "Stretch the dock along the whole edge"),
			)
		})
	}
	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Linux Centre") }, func(gtx C) D {
		sel := map[string]int{"system": 0, "light": 1, "dark": 2}[a.cfg.Theme]
		return th.List(gtx, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcAppearance, Title: "App theme", Subtitle: "Only affects this app",
				Below: func(gtx C) D { return th.Segmented(gtx, &p.appTheme, []string{"Follow system", "Light", "Dark"}, sel) }})
		})
	})
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

// styleTile draws a miniature window preview for the light/dark choice.
func (p *appearancePage) styleTile(gtx C, c *widget.Clickable, label string, dark bool) D {
	th := p.a.th
	selected := p.dark == dark
	return c.Layout(gtx, func(gtx C) D {
		w := gtx.Constraints.Max.X
		h := gtx.Dp(150)
		r := gtx.Dp(14)
		sz := image.Pt(w, h)
		border := th.P.Border
		bw := gtx.Dp(1)
		if selected {
			border = th.P.Accent
			bw = gtx.Dp(2)
		}
		ui.FillRRect(gtx.Ops, image.Rectangle{Max: sz}, r, border)
		bg, win, bar, line := rgbC(0xf3f3f6), rgbC(0xffffff), rgbC(0xe7e7ec), rgbC(0xd6d6de)
		if dark {
			bg, win, bar, line = rgbC(0x1b1b20), rgbC(0x2a2a31), rgbC(0x34343c), rgbC(0x45454f)
		}
		inner := image.Rectangle{Max: sz}.Inset(bw)
		ui.FillRRect(gtx.Ops, inner, r-bw, bg)
		// Mini window.
		m := gtx.Dp(18)
		wr := image.Rect(inner.Min.X+m, inner.Min.Y+m, inner.Max.X-m, inner.Max.Y-gtx.Dp(36))
		ui.FillRRect(gtx.Ops, wr, gtx.Dp(8), win)
		ui.FillRRect(gtx.Ops, image.Rect(wr.Min.X, wr.Min.Y, wr.Max.X, wr.Min.Y+gtx.Dp(14)), gtx.Dp(8), bar)
		y := wr.Min.Y + gtx.Dp(24)
		for i, frac := range []float64{0.7, 0.5, 0.6} {
			x2 := wr.Min.X + gtx.Dp(12) + int(float64(wr.Dx()-gtx.Dp(24))*frac)
			col := line
			if i == 0 {
				col = th.P.Accent
			}
			ui.FillRRect(gtx.Ops, image.Rect(wr.Min.X+gtx.Dp(12), y, x2, y+gtx.Dp(6)), gtx.Dp(3), col)
			y += gtx.Dp(13)
		}
		// Label.
		lg := gtx
		lg.Constraints = layout.Exact(image.Pt(w, gtx.Dp(30)))
		off := layoutOffset(gtx, 0, h-gtx.Dp(32))
		l := th.Text(ui.TBodyMed, map[bool]color.NRGBA{true: rgbC(0xededf0), false: rgbC(0x18181d)}[dark], label)
		l.Alignment = text.Middle
		layout.Center.Layout(lg, l.Layout)
		off.Pop()
		if selected {
			cx, cy := inner.Max.X-gtx.Dp(22), inner.Min.Y+gtx.Dp(22)
			ui.FillCircle(gtx.Ops, image.Pt(cx, cy), gtx.Dp(11), th.P.Accent)
			o := layoutOffset(gtx, cx-gtx.Dp(8), cy-gtx.Dp(8))
			ui.Icon(gtx, ui.IcCheck, 16, th.P.OnAccent)
			o.Pop()
		}
		ui.Pointer(gtx, sz)
		return D{Size: sz}
	})
}

func (p *appearancePage) swatch(gtx C, c *widget.Clickable, ac sys.Accent) D {
	th := p.a.th
	return c.Layout(gtx, func(gtx C) D {
		px := gtx.Dp(34)
		ctr := image.Pt(px/2, px/2)
		col := rgbC(ac.Color)
		if p.accent == ac.ID {
			ui.FillCircle(gtx.Ops, ctr, px/2, col)
			ui.FillCircle(gtx.Ops, ctr, px/2-gtx.Dp(3), th.P.Surface)
			ui.FillCircle(gtx.Ops, ctr, px/2-gtx.Dp(6), col)
		} else {
			ui.FillCircle(gtx.Ops, ctr, px/2-gtx.Dp(3), col)
			if c.Hovered() {
				ui.FillCircle(gtx.Ops, ctr, px/2-gtx.Dp(3), ui.WithAlpha(rgbC(0xffffff), 0x30))
			}
		}
		ui.Pointer(gtx, image.Pt(px, px))
		return D{Size: image.Pt(px, px)}
	})
}

func (p *appearancePage) wallTile(gtx C, w *wallpaperTile) D {
	th := p.a.th
	return w.click.Layout(gtx, func(gtx C) D {
		width := gtx.Constraints.Max.X
		h := width * 10 / 16
		sz := image.Pt(width, h)
		r := gtx.Dp(10)
		selected := w.path == p.current
		if selected {
			ui.FillRRect(gtx.Ops, image.Rectangle{Max: sz}.Inset(-gtx.Dp(3)), r+gtx.Dp(3), th.P.Accent)
		}
		ui.FillRRect(gtx.Ops, image.Rectangle{Max: sz}, r, th.P.SurfaceAlt)
		if p.a.images != nil {
			if img, ok := p.a.images.Get(w.path, 360); ok {
				cl := clipRRect(gtx, sz, r)
				ig := gtx
				ig.Constraints = layout.Exact(sz)
				widget.Image{Src: img, Fit: widget.Cover, Scale: 1 / gtx.Metric.PxPerDp, Position: layout.Center}.Layout(ig)
				cl.Pop()
			}
		}
		if w.click.Hovered() && !selected {
			ui.FillRRect(gtx.Ops, image.Rectangle{Max: sz}, r, ui.WithAlpha(rgbC(0xffffff), 0x22))
		}
		ui.Pointer(gtx, sz)
		return D{Size: sz}
	})
}
