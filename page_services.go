package main

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type svcRow struct {
	s                    sys.Service
	click                widget.Clickable
	start, stop, restart widget.Clickable
	enabled              widget.Bool
	busy                 bool
}

type servicesPage struct {
	a    *App
	list widget.List

	loaded, loading bool
	rows            []*svcRow
	search          widget.Editor
	filter          ui.Segmented
	filterBy        int
	scope           ui.Segmented
	user            bool
	selected        string
}

func newServicesPage(a *App) Page {
	p := &servicesPage{a: a}
	p.search.SingleLine = true
	return p
}

func (p *servicesPage) Title() string      { return "Services" }
func (p *servicesPage) Subtitle() string   { return "Background programs managed by systemd" }
func (p *servicesPage) Icon() *widget.Icon { return ui.IcServices }
func (p *servicesPage) Keywords() string {
	return "services systemd daemon start stop restart enable disable boot background server ssh docker"
}

func (p *servicesPage) Show() { p.reload() }
func (p *servicesPage) Tick() {}

func (p *servicesPage) reload() {
	if p.loading {
		return
	}
	p.loading = true
	user := p.user
	Async(p.a, func() []sys.Service { return sys.Services(user) }, func(list []sys.Service) {
		p.loading, p.loaded = false, true
		if user != p.user {
			p.reload()
			return
		}
		old := map[string]*svcRow{}
		for _, r := range p.rows {
			old[r.s.Unit] = r
		}
		p.rows = p.rows[:0]
		for _, s := range list {
			r := old[s.Unit]
			if r == nil {
				r = &svcRow{}
			}
			r.s = s
			r.enabled.Value = s.Enabled == "enabled"
			p.rows = append(p.rows, r)
		}
	})
}

func (p *servicesPage) visible() []*svcRow {
	q := strings.ToLower(strings.TrimSpace(p.search.Text()))
	var out []*svcRow
	for _, r := range p.rows {
		switch p.filterBy {
		case 0:
			if !r.s.Running() {
				continue
			}
		case 1:
			if r.s.Active != "failed" {
				continue
			}
		}
		if q != "" && !strings.Contains(strings.ToLower(r.s.Unit+" "+r.s.Description), q) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (p *servicesPage) handle(gtx C) {
	a := p.a
	if i, ok := p.filter.Update(gtx); ok {
		p.filterBy = i
	}
	if i, ok := p.scope.Update(gtx); ok && (i == 1) != p.user {
		p.user = i == 1
		p.rows = nil
		p.loaded = false
		p.reload()
	}
	for _, r := range p.rows {
		r := r
		s := r.s
		if r.click.Clicked(gtx) {
			if p.selected == s.Unit {
				p.selected = ""
			} else {
				p.selected = s.Unit
			}
		}
		act := func(action, done string) {
			r.busy = true
			a.Do(done, func() error { return sys.ServiceAction(s, action) }, func(error) { r.busy = false; p.reload() })
		}
		if r.start.Clicked(gtx) {
			act("start", s.Description+" started")
		}
		if r.stop.Clicked(gtx) {
			a.Confirm("Stop "+s.Description+"?", "Features that depend on this service may stop working until it's started again.", "Stop", true, func() {
				act("stop", s.Description+" stopped")
			})
		}
		if r.restart.Clicked(gtx) {
			act("restart", s.Description+" restarted")
		}
		if r.enabled.Update(gtx) {
			if r.enabled.Value {
				act("enable", s.Description+" will start automatically")
			} else {
				act("disable", s.Description+" won't start automatically")
			}
		}
	}
}

func (p *servicesPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	p.handle(gtx)
	rows := p.visible()
	counts := [3]int{}
	for _, r := range p.rows {
		if r.s.Running() {
			counts[0]++
		}
		if r.s.Active == "failed" {
			counts[1]++
		}
		counts[2]++
	}
	toolbar := func(gtx C) D {
		return layout.Inset{Top: ui.S4, Bottom: ui.S3}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D { return th.Field(gtx, &p.search, "Search services", ui.IcSearch) }),
				layout.Rigid(ui.Spacer(12, 0)),
				layout.Rigid(func(gtx C) D {
					return th.Segmented(gtx, &p.filter, []string{"Running " + itoa(counts[0]), "Failed " + itoa(counts[1]), "All " + itoa(counts[2])}, p.filterBy)
				}),
				layout.Rigid(ui.Spacer(12, 0)),
				layout.Rigid(func(gtx C) D {
					sel := 0
					if p.user {
						sel = 1
					}
					return th.Segmented(gtx, &p.scope, []string{"System", "User"}, sel)
				}),
			)
		})
	}
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, toolbar, func(gtx C) D { return th.Loading(gtx, "Loading services…") })
	}
	n := len(rows)
	return a.ContentN(gtx, p, &p.list, nil, n+1, func(gtx C, i int) D {
		if i == 0 {
			if n == 0 {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(toolbar), layout.Rigid(func(gtx C) D {
					return th.Card(gtx, func(gtx C) D {
						return th.Empty(gtx, ui.IcCheckCircle, "Nothing here", "No services match this filter.")
					})
				}))
			}
			return toolbar(gtx)
		}
		r := rows[i-1]
		return listSlice(gtx, th, i-1, n, func(gtx C) D { return p.serviceRow(gtx, r) })
	})
}

func (p *servicesPage) serviceRow(gtx C, r *svcRow) D {
	th := p.a.th
	s := r.s
	selected := p.selected == s.Unit
	var badgeText string
	fg, bg := th.P.TextMuted, th.P.SurfaceAlt
	switch {
	case s.Active == "failed":
		badgeText, fg, bg = "Failed", th.P.Danger, th.P.DangerSoft
	case s.Running():
		badgeText, fg, bg = "Running", th.P.Success, ui.WithAlpha(th.P.Success, 0x22)
	case s.Active == "active":
		badgeText = "Active"
	default:
		badgeText = "Stopped"
	}
	return th.Row(gtx, ui.Row{
		Title: s.Description, Subtitle: s.Unit + " · " + s.Enabled, Click: &r.click, Selected: selected,
		Trailing: func(gtx C) D { return th.Badge(gtx, badgeText, fg, bg) },
		Below: func(gtx C) D {
			if !selected {
				return D{}
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if s.Running() || s.Active == "active" {
						return layout.Flex{}.Layout(gtx,
							layout.Rigid(th.Button(&r.restart, "Restart", ui.Secondary).WithIcon(ui.IcRestart).WithSmall().WithBusy(r.busy).Layout),
							layout.Rigid(ui.Spacer(8, 0)),
							layout.Rigid(th.Button(&r.stop, "Stop", ui.Secondary).WithIcon(ui.IcStop).WithSmall().Layout),
						)
					}
					return th.Button(&r.start, "Start", ui.Primary).WithIcon(ui.IcPlay).WithSmall().WithBusy(r.busy).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx C) D { return D{Size: gtx.Constraints.Min} }),
				layout.Rigid(func(gtx C) D {
					if s.Enabled != "enabled" && s.Enabled != "disabled" {
						return th.Faint("Started by other services").Layout(gtx)
					}
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(th.Muted("Start at boot").Layout),
						layout.Rigid(ui.Spacer(10, 0)),
						layout.Rigid(func(gtx C) D { return th.Switch(gtx, &r.enabled) }),
					)
				}),
			)
		},
	})
}
