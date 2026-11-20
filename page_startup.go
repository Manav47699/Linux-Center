package main

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type startupRow struct {
	it       sys.StartupItem
	iconPath string
	on       widget.Bool
	remove   widget.Clickable
}

type startupPage struct {
	a    *App
	list widget.List

	loaded, loading bool
	rows            []*startupRow
	showSystem      widget.Bool
	add             widget.Clickable
}

func newStartupPage(a *App) Page { return &startupPage{a: a} }

func (p *startupPage) Title() string      { return "Startup apps" }
func (p *startupPage) Subtitle() string   { return "Choose what opens automatically when you log in" }
func (p *startupPage) Icon() *widget.Icon { return ui.IcStartup }
func (p *startupPage) Keywords() string {
	return "autostart startup boot login launch automatically background slow"
}

func (p *startupPage) Show() { p.reload() }
func (p *startupPage) Tick() {}

func (p *startupPage) reload() {
	if p.loading {
		return
	}
	p.loading = true
	Async(p.a, func() []*startupRow {
		items := sys.StartupItems()
		rows := make([]*startupRow, len(items))
		for i, it := range items {
			rows[i] = &startupRow{it: it, iconPath: sys.FindIcon(it.Icon)}
			rows[i].on.Value = it.Enabled
		}
		return rows
	}, func(rows []*startupRow) {
		p.loading, p.loaded = false, true
		p.rows = rows
	})
}

func (p *startupPage) pickApp() {
	var search widget.Editor
	search.SingleLine = true
	var apps []*appRow
	var clicks []widget.Clickable
	loaded := false
	Async(p.a, func() []*appRow {
		list := sys.InstalledApps()
		rows := make([]*appRow, len(list))
		for i, a := range list {
			rows[i] = &appRow{app: a, iconPath: sys.FindIcon(a.Icon)}
		}
		return rows
	}, func(r []*appRow) { apps, loaded = r, true; clicks = make([]widget.Clickable, len(r)) })
	var list widget.List
	list.Axis = layout.Vertical
	d := &ui.Dialog{Title: "Add a startup app", Message: "Pick an app to open every time you log in.", CancelText: "Close", Width: 480}
	d.Body = func(gtx C) D {
		th := p.a.th
		q := strings.ToLower(search.Text())
		var vis []int
		for i, r := range apps {
			if q == "" || strings.Contains(strings.ToLower(r.app.Name), q) {
				vis = append(vis, i)
			}
		}
		for _, i := range vis {
			if clicks[i].Clicked(gtx) {
				e := apps[i].app.DesktopEntry
				p.a.ov.Close(d)
				p.a.Do(e.Name+" will open when you log in", func() error { return sys.AddStartupApp(e) }, func(error) { p.reload() })
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return th.Field(gtx, &search, "Search apps", ui.IcSearch) }),
			layout.Rigid(ui.Spacer(0, 10)),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.Y = gtx.Dp(340)
				gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
				if !loaded {
					return th.Loading(gtx, "Loading apps…")
				}
				return th.Card(gtx, func(gtx C) D {
					return list.List.Layout(gtx, len(vis), func(gtx C, k int) D {
						i := vis[k]
						r := apps[i]
						return th.Row(gtx, ui.Row{Leading: func(gtx C) D { return p.a.appIcon(gtx, r.iconPath, r.app.Name, 28) },
							Title: r.app.Name, Click: &clicks[i]})
					})
				})
			}),
		)
	}
	p.a.Dialog(d)
}

func (p *startupPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if p.add.Clicked(gtx) {
		p.pickApp()
	}
	p.showSystem.Update(gtx)
	for _, r := range p.rows {
		r := r
		if r.on.Update(gtx) {
			on := r.on.Value
			a.Do("", func() error { return sys.SetStartupEnabled(r.it, on) }, nil)
		}
		if r.remove.Clicked(gtx) {
			a.Do(r.it.Name+" removed from startup", func() error { return sys.RemoveStartupApp(r.it) }, func(error) { p.reload() })
		}
	}
	addBtn := th.Button(&p.add, "Add app", ui.Primary).WithIcon(ui.IcAdd).Layout
	if !p.loaded {
		return a.Content(gtx, p, &p.list, addBtn, func(gtx C) D { return th.Loading(gtx, "Reading startup entries…") })
	}
	var user, system []*startupRow
	for _, r := range p.rows {
		if r.it.System {
			system = append(system, r)
		} else {
			user = append(user, r)
		}
	}
	rowFor := func(r *startupRow) W {
		return func(gtx C) D {
			sub := r.it.Comment
			if sub == "" {
				sub = r.it.Exec
			}
			return th.Row(gtx, ui.Row{
				Leading: func(gtx C) D { return a.appIcon(gtx, r.iconPath, r.it.Name, 32) },
				Title:   r.it.Name, Subtitle: sub,
				Trailing: func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							if !r.it.UserOnly {
								return D{}
							}
							return layout.Inset{Right: ui.S2}.Layout(gtx, func(gtx C) D {
								return th.IconButton(gtx, &r.remove, ui.IcDelete, 32, th.P.TextMuted)
							})
						}),
						layout.Rigid(func(gtx C) D { return th.Switch(gtx, &r.on) }),
					)
				}})
		}
	}
	blocks := []W{func(gtx C) D { return th.Section(gtx, "Your startup apps") }}
	if len(user) == 0 {
		blocks = append(blocks, func(gtx C) D {
			return th.Card(gtx, func(gtx C) D {
				return th.Empty(gtx, ui.IcStartup, "Nothing extra starts with your session", "Add an app to have it open every time you log in.")
			})
		})
	} else {
		blocks = append(blocks, func(gtx C) D {
			ws := make([]W, len(user))
			for i, r := range user {
				ws[i] = rowFor(r)
			}
			return th.List(gtx, ws...)
		})
	}
	if len(system) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Background services") }, func(gtx C) D {
			ws := []W{func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcSettings, Title: "Show system components",
					Subtitle: itoa(len(system)) + " items provided by your desktop. Turning these off can break features",
					Wrap:     true, Trailing: func(gtx C) D { return th.Switch(gtx, &p.showSystem) }})
			}}
			if p.showSystem.Value {
				for _, r := range system {
					ws = append(ws, rowFor(r))
				}
			}
			return th.List(gtx, ws...)
		})
	}
	return a.Content(gtx, p, &p.list, addBtn, blocks...)
}
