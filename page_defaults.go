package main

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type defaultRow struct {
	kind       sys.DefaultKind
	current    string // desktop ID
	candidates []*appRow
	click      widget.Clickable
}

type defaultAppsPage struct {
	a    *App
	list widget.List

	loaded, loading bool
	rows            []*defaultRow
	byID            map[string]*appRow
}

func newDefaultAppsPage(a *App) Page { return &defaultAppsPage{a: a} }

func (p *defaultAppsPage) Title() string { return "Default apps" }
func (p *defaultAppsPage) Subtitle() string {
	return "Choose which app opens links, music, photos and more"
}
func (p *defaultAppsPage) Icon() *widget.Icon { return ui.IcDefaultApps }
func (p *defaultAppsPage) Keywords() string {
	return "default apps browser email mail music video photos pdf open with file association"
}

func (p *defaultAppsPage) Show() { p.reload() }
func (p *defaultAppsPage) Tick() {}

type defaultsState struct {
	rows []*defaultRow
	byID map[string]*appRow
}

func (p *defaultAppsPage) reload() {
	if p.loading || !sys.Has("xdg-mime") {
		p.loaded = true
		return
	}
	p.loading = true
	Async(p.a, func() defaultsState {
		apps := sys.InstalledApps()
		byID := map[string]*appRow{}
		for _, a := range apps {
			byID[a.ID] = &appRow{app: a, iconPath: sys.FindIcon(a.Icon)}
		}
		var rows []*defaultRow
		for _, k := range sys.DefaultKinds {
			r := &defaultRow{kind: k, current: sys.DefaultApp(k.Mimes[0])}
			for _, c := range sys.AppsFor(apps, k.Mimes[0]) {
				r.candidates = append(r.candidates, byID[c.ID])
			}
			if len(r.candidates) > 0 || r.current != "" {
				rows = append(rows, r)
			}
		}
		return defaultsState{rows, byID}
	}, func(s defaultsState) {
		p.loading, p.loaded = false, true
		p.rows, p.byID = s.rows, s.byID
	})
}

func (p *defaultAppsPage) choose(r *defaultRow) {
	clicks := make([]widget.Clickable, len(r.candidates))
	var list widget.List
	list.Axis = layout.Vertical
	d := &ui.Dialog{Title: r.kind.Title, Message: "Pick the app that should open these by default.", CancelText: "Close", Width: 440}
	d.Body = func(gtx C) D {
		th := p.a.th
		for i, c := range r.candidates {
			if clicks[i].Clicked(gtx) {
				id, name := c.app.ID, c.app.Name
				p.a.ov.Close(d)
				r.current = id
				p.a.Do(name+" is now the default", func() error { return sys.SetDefaultApp(r.kind, id) }, func(error) { p.reload() })
			}
		}
		if len(r.candidates) == 0 {
			return th.Muted("No installed app says it can open these.").Layout(gtx)
		}
		gtx.Constraints.Max.Y = gtx.Dp(320)
		return th.Card(gtx, func(gtx C) D {
			return list.List.Layout(gtx, len(r.candidates), func(gtx C, i int) D {
				c := r.candidates[i]
				sel := c.app.ID == r.current
				return th.Row(gtx, ui.Row{
					Leading: func(gtx C) D { return p.a.appIcon(gtx, c.iconPath, c.app.Name, 28) },
					Title:   c.app.Name, Click: &clicks[i], Selected: sel,
					Trailing: func(gtx C) D {
						if sel {
							return ui.Icon(gtx, ui.IcCheck, 20, th.P.Accent)
						}
						return D{}
					}})
			})
		})
	}
	p.a.Dialog(d)
}

func (p *defaultAppsPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	for _, r := range p.rows {
		if r.click.Clicked(gtx) {
			p.choose(r)
		}
	}
	if !p.loaded || p.loading && len(p.rows) == 0 {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Checking default apps…") })
	}
	if len(p.rows) == 0 {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Empty(gtx, ui.IcDefaultApps, "Default apps can't be changed here", "This system doesn't provide xdg-mime.")
		})
	}
	return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
		return layout.Inset{Top: ui.S4}.Layout(gtx, func(gtx C) D {
			ws := make([]W, len(p.rows))
			for i, r := range p.rows {
				r := r
				ws[i] = func(gtx C) D {
					name, icon := "Not set", ""
					if c := p.byID[r.current]; c != nil {
						name, icon = c.app.Name, c.iconPath
					}
					set := p.byID[r.current] != nil
					return th.Row(gtx, ui.Row{
						Leading: func(gtx C) D {
							if !set {
								return th.IconTile(gtx, ui.IcApps, th.P.TextMuted, 32)
							}
							return a.appIcon(gtx, icon, name, 32)
						},
						Title: r.kind.Title, Subtitle: name, Click: &r.click, Chevron: true})
				}
			}
			return th.List(gtx, ws...)
		})
	})
}
