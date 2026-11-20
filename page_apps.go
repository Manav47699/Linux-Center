package main

import (
	"image"
	"os"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type appRow struct {
	app      sys.App
	iconPath string
	click    widget.Clickable
}

type appsPage struct {
	a    *App
	list widget.List

	loaded, loading bool
	apps            []*appRow
	search          widget.Editor
	filter          ui.Segmented
	sel             int
	filters         []string

	detail                *appRow
	resolved              bool
	preview               string
	back, open, uninstall widget.Clickable
	autostart             widget.Bool
	busy                  bool
	detailList            widget.List
}

func newAppsPage(a *App) Page {
	p := &appsPage{a: a}
	p.search.SingleLine = true
	return p
}

func (p *appsPage) Title() string      { return "Apps" }
func (p *appsPage) Subtitle() string   { return "Open, inspect and uninstall installed apps" }
func (p *appsPage) Icon() *widget.Icon { return ui.IcApps }
func (p *appsPage) Keywords() string {
	return "applications programs software uninstall remove flatpak snap appimage installed size"
}

func (p *appsPage) Show() {
	if !p.loading {
		p.reload()
	}
}

func (p *appsPage) Tick() {}

func (p *appsPage) reload() {
	p.loading = true
	Async(p.a, func() []*appRow {
		apps := sys.InstalledApps()
		rows := make([]*appRow, len(apps))
		for i, a := range apps {
			rows[i] = &appRow{app: a, iconPath: sys.FindIcon(a.Icon)}
		}
		return rows
	}, func(rows []*appRow) {
		p.loading, p.loaded = false, true
		p.apps = rows
		seen := map[sys.AppSource]bool{}
		for _, r := range rows {
			seen[r.app.Source] = true
		}
		p.filters = []string{"All"}
		for _, s := range []sys.AppSource{sys.SourceSystem, sys.SourceFlatpak, sys.SourceSnap, sys.SourceAppImage, sys.SourceLocal} {
			if seen[s] {
				p.filters = append(p.filters, sourceLabel(s))
			}
		}
		if p.sel >= len(p.filters) {
			p.sel = 0
		}
		if p.detail != nil {
			for _, r := range rows {
				if r.app.Path == p.detail.app.Path {
					p.detail = r
				}
			}
		}
	})
}

func sourceLabel(s sys.AppSource) string {
	switch s {
	case sys.SourceSystem:
		return "System"
	case sys.SourceLocal:
		return "Local"
	}
	return string(s)
}

func (p *appsPage) visible() []*appRow {
	q := strings.ToLower(strings.TrimSpace(p.search.Text()))
	f := ""
	if p.sel > 0 && p.sel < len(p.filters) {
		f = p.filters[p.sel]
	}
	var out []*appRow
	for _, r := range p.apps {
		if f != "" && sourceLabel(r.app.Source) != f {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(r.app.Name+" "+r.app.Comment+" "+r.app.ID), q) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// appIcon draws an app's real icon when we can decode it, or a letter tile.
func (a *App) appIcon(gtx C, path, name string, size unit.Dp) D {
	px := gtx.Dp(size)
	if a.images != nil && path != "" {
		if img, ok := a.images.Get(path, px); ok {
			gtx.Constraints = layout.Exact(image.Pt(px, px))
			return widget.Image{Src: img, Fit: widget.Contain, Scale: 1 / gtx.Metric.PxPerDp}.Layout(gtx)
		}
	}
	return a.th.LetterTile(gtx, name, size)
}

func (p *appsPage) openDetail(r *appRow) {
	p.detail = r
	p.resolved = false
	p.preview = ""
	p.detailList.Position = layout.Position{}
	app := r.app
	type res struct {
		app     sys.App
		preview string
		auto    bool
	}
	Async(p.a, func() res {
		resolved := sys.ResolveApp(app)
		prev, _ := sys.UninstallPreview(resolved)
		auto := false
		for _, it := range sys.StartupItems() {
			if it.ID == app.ID && it.Enabled {
				auto = true
			}
		}
		return res{resolved, prev, auto}
	}, func(x res) {
		if p.detail != r {
			return
		}
		r.app = x.app
		p.preview = x.preview
		p.autostart.Value = x.auto
		p.resolved = true
	})
}

func (p *appsPage) handle(gtx C) {
	a := p.a
	for _, r := range p.apps {
		if r.click.Clicked(gtx) {
			p.openDetail(r)
		}
	}
	if p.detail == nil {
		if i, ok := p.filter.Update(gtx); ok {
			p.sel = i
		}
		return
	}
	d := p.detail
	if p.back.Clicked(gtx) {
		p.detail = nil
		return
	}
	if p.open.Clicked(gtx) {
		e := d.app.DesktopEntry
		a.Do("Opening "+d.app.Name+"…", func() error { return sys.LaunchApp(e) }, nil)
	}
	if p.autostart.Update(gtx) {
		on := p.autostart.Value
		e := d.app.DesktopEntry
		a.Do("", func() error {
			if on {
				return sys.AddStartupApp(e)
			}
			for _, it := range sys.StartupItems() {
				if it.ID == e.ID {
					return sys.SetStartupEnabled(it, false)
				}
			}
			return nil
		}, nil)
	}
	if p.uninstall.Clicked(gtx) && !p.busy {
		app := d.app
		msg := "It will be removed from this computer."
		if app.Source == sys.SourceSystem {
			msg = "The package “" + app.Package + "” will be removed. You'll be asked for your password."
		}
		if p.preview != "" {
			msg += "\n\n" + p.preview + "."
		}
		a.Confirm("Uninstall "+app.Name+"?", msg, "Uninstall", true, func() {
			p.busy = true
			a.Do(app.Name+" was uninstalled", func() error { return sys.UninstallApp(app) }, func(err error) {
				p.busy = false
				if err == nil {
					p.detail = nil
					p.reload()
				}
			})
		})
	}
}

func (p *appsPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	p.handle(gtx)
	if p.detail != nil {
		return p.layoutDetail(gtx)
	}
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Finding installed apps…") })
	}
	rows := p.visible()
	toolbar := func(gtx C) D {
		return layout.Inset{Top: ui.S3, Bottom: ui.S3}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D { return th.Field(gtx, &p.search, "Search apps", ui.IcSearch) }),
				layout.Rigid(ui.Spacer(12, 0)),
				layout.Rigid(func(gtx C) D {
					if len(p.filters) <= 2 {
						return D{}
					}
					return th.Segmented(gtx, &p.filter, p.filters, p.sel)
				}),
			)
		})
	}
	n := len(rows)
	return a.ContentN(gtx, p, &p.list, nil, n+2, func(gtx C, i int) D {
		switch {
		case i == 0:
			return toolbar(gtx)
		case i == 1:
			return layout.Inset{Bottom: ui.S2, Left: ui.S1}.Layout(gtx, th.Faint(itoa(n)+" apps").Layout)
		}
		if n == 0 {
			return D{}
		}
		r := rows[i-2]
		return listSlice(gtx, th, i-2, n, func(gtx C) D {
			return th.Row(gtx, ui.Row{
				Leading: func(gtx C) D { return a.appIcon(gtx, r.iconPath, r.app.Name, 36) },
				Title:   r.app.Name, Subtitle: r.app.Comment, Click: &r.click, Chevron: true,
				Trailing: func(gtx C) D {
					return th.Badge(gtx, sourceLabel(r.app.Source), th.P.TextMuted, th.P.SurfaceAlt)
				},
			})
		})
	})
}

func (p *appsPage) layoutDetail(gtx C) D {
	a, th := p.a, p.a.th
	d := p.detail
	app := d.app
	size := "Calculating…"
	if p.resolved {
		size = "Unknown"
		if app.Size > 0 {
			size = sys.HumanBytes(app.Size)
		}
	}
	canUninstall := app.Source != sys.SourceSystem || app.Package != ""
	home, _ := os.UserHomeDir()
	loc := app.Path
	if strings.HasPrefix(loc, home) {
		loc = "~" + strings.TrimPrefix(loc, home)
	}
	blocks := []W{
		func(gtx C) D { return a.SubHeader(gtx, &p.back, "Apps", "", nil) },
		func(gtx C) D {
			return layout.Inset{Top: ui.S2}.Layout(gtx, func(gtx C) D {
				return th.Card(gtx, func(gtx C) D {
					return layout.UniformInset(ui.S5).Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return a.appIcon(gtx, d.iconPath, app.Name, 64) }),
							layout.Rigid(ui.Spacer(18, 0)),
							layout.Flexed(1, func(gtx C) D {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(th.Text(ui.THeadline, th.P.Text, app.Name).Layout),
									layout.Rigid(func(gtx C) D {
										if app.Comment == "" {
											return D{}
										}
										return th.Muted(app.Comment).Layout(gtx)
									}),
									layout.Rigid(ui.Spacer(0, 10)),
									layout.Rigid(func(gtx C) D {
										return layout.Flex{}.Layout(gtx,
											layout.Rigid(th.Button(&p.open, "Open", ui.Primary).WithIcon(ui.IcPlay).Layout),
											layout.Rigid(ui.Spacer(8, 0)),
											layout.Rigid(func(gtx C) D {
												if !canUninstall {
													return D{}
												}
												return th.Button(&p.uninstall, "Uninstall", ui.Secondary).WithIcon(ui.IcDelete).WithBusy(p.busy).WithDisabled(!p.resolved).Layout(gtx)
											}),
										)
									}),
								)
							}),
						)
					})
				})
			})
		},
		func(gtx C) D { return th.Section(gtx, "Details") },
		func(gtx C) D {
			return th.List(gtx,
				infoRow(th, "Installed from", string(app.Source)),
				infoRow(th, "Package", app.Package),
				infoRow(th, "Size", size),
				infoRow(th, "Launcher file", loc),
			)
		},
		func(gtx C) D { return th.Section(gtx, "Behaviour") },
		func(gtx C) D {
			return th.List(gtx, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcStartup, Title: "Open when you log in",
					Subtitle: "Start " + app.Name + " automatically", Trailing: func(gtx C) D { return th.SwitchState(gtx, &p.autostart, !p.resolved) }})
			})
		},
	}
	return a.Content(gtx, browseTitle{}, &p.detailList, nil, blocks...)
}
