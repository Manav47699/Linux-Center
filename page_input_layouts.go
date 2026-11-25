package main

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// Keyboard layouts section of the Mouse & keyboard page.

type layoutRow struct {
	s          sys.InputSource
	up, remove widget.Clickable
}

type layoutsUI struct {
	supported bool
	loaded    bool
	rows      []*layoutRow
	shortcut  string
	system    string
	imf       string
	add       widget.Clickable
	toLogin   widget.Clickable
	busy      bool
}

type layoutsState struct {
	ok       bool
	src      []sys.InputSource
	shortcut string
	system   string
	imf      string
}

func (p *inputPage) loadLayouts() {
	Async(p.a, func() layoutsState {
		s := layoutsState{ok: sys.KeyboardLayoutsSupported()}
		if s.ok {
			s.src = sys.InputSources()
			s.shortcut = sys.SwitchShortcut()
		}
		l, v := sys.SystemLayout()
		if l != "" {
			var titles []string
			for _, src := range joinSys(l, v) {
				titles = append(titles, sys.SourceTitle(src))
			}
			s.system = strings.Join(titles, ", ")
		}
		s.imf = sys.InputMethodFramework()
		sys.XKBLayouts() // warm the cache for the Add dialog
		return s
	}, func(s layoutsState) {
		k := &p.kb
		k.supported, k.loaded = s.ok, true
		k.shortcut, k.system, k.imf = s.shortcut, s.system, s.imf
		k.rows = k.rows[:0]
		for _, x := range s.src {
			k.rows = append(k.rows, &layoutRow{s: x})
		}
	})
}

func joinSys(l, v string) []sys.InputSource {
	ls, vs := strings.Split(l, ","), strings.Split(v, ",")
	var out []sys.InputSource
	for i, x := range ls {
		id := strings.TrimSpace(x)
		if id == "" {
			continue
		}
		if i < len(vs) && strings.TrimSpace(vs[i]) != "" {
			id += "+" + strings.TrimSpace(vs[i])
		}
		out = append(out, sys.InputSource{Type: "xkb", ID: id})
	}
	return out
}

func (p *inputPage) sources() []sys.InputSource {
	out := make([]sys.InputSource, len(p.kb.rows))
	for i, r := range p.kb.rows {
		out[i] = r.s
	}
	return out
}

func (p *inputPage) saveLayouts(src []sys.InputSource, msg string) {
	k := &p.kb
	k.busy = true
	p.a.Do(msg, func() error { return sys.SetInputSources(src) }, func(error) {
		k.busy = false
		p.loadLayouts()
	})
}

func (p *inputPage) handleLayouts(gtx C) {
	a, k := p.a, &p.kb
	if k.busy {
		return
	}
	for i, r := range k.rows {
		if r.up.Clicked(gtx) && i > 0 {
			src := p.sources()
			src[i-1], src[i] = src[i], src[i-1]
			p.saveLayouts(src, sys.SourceTitle(src[0])+" is now the main layout")
			return
		}
		if r.remove.Clicked(gtx) && len(k.rows) > 1 {
			src := append(p.sources()[:i:i], p.sources()[i+1:]...)
			p.saveLayouts(src, sys.SourceTitle(r.s)+" removed")
			return
		}
	}
	if k.add.Clicked(gtx) {
		p.addLayoutDialog()
	}
	if k.toLogin.Clicked(gtx) {
		src := p.sources()
		a.Confirm("Use these layouts on the login screen?",
			"The login screen and text consoles will use "+sys.SourceTitle(src[0])+" first. You'll be asked for your password.",
			"Use", false, func() {
				a.Do("Login screen layout updated", func() error { return sys.SetSystemLayout(src) }, func(error) { p.loadLayouts() })
			})
	}
}

func (p *inputPage) addLayoutDialog() {
	a := p.a
	all := sys.XKBLayouts()
	var search widget.Editor
	search.SingleLine = true
	var list widget.List
	list.Axis = layout.Vertical
	clicks := map[string]*widget.Clickable{}
	focused := false
	var d *ui.Dialog
	d = &ui.Dialog{Title: "Add a keyboard layout", ConfirmText: "Close", CancelText: "-", Width: 520, OnConfirm: func() bool { return true }}
	d.Body = func(gtx C) D {
		th := a.th
		if !focused {
			gtx.Execute(keyFocus(&search))
			focused = true
		}
		q := strings.ToLower(strings.TrimSpace(search.Text()))
		var shown []sys.XKBLayout
		for _, l := range all {
			if q == "" || strings.Contains(strings.ToLower(l.Title), q) || strings.HasPrefix(l.ID, q) {
				shown = append(shown, l)
			}
		}
		for _, l := range shown {
			c := clicks[l.ID]
			if c != nil && c.Clicked(gtx) {
				for _, r := range p.kb.rows {
					if r.s.Type == "xkb" && r.s.ID == l.ID {
						a.Toast(l.Title + " is already added")
						return D{}
					}
				}
				src := append(p.sources(), sys.InputSource{Type: "xkb", ID: l.ID})
				p.saveLayouts(src, l.Title+" added")
				a.ov.Close(d)
				return D{}
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return th.Field(gtx, &search, "Search languages and layouts", ui.IcSearch) }),
			layout.Rigid(ui.Spacer(0, 8)),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.Y = gtx.Dp(340)
				gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
				return th.Card(gtx, func(gtx C) D {
					l := material.List(th.Theme, &list)
					styleScrollbar(&l, th)
					return l.Layout(gtx, len(shown), func(gtx C, i int) D {
						x := shown[i]
						c := clicks[x.ID]
						if c == nil {
							c = new(widget.Clickable)
							clicks[x.ID] = c
						}
						return th.Row(gtx, ui.Row{Title: x.Title, Subtitle: x.ID, Click: c})
					})
				})
			}),
		)
	}
	a.Dialog(d)
}

func (p *inputPage) layoutBlocks() []W {
	th, k := p.a.th, &p.kb
	if !k.loaded || !k.supported {
		return nil
	}
	return []W{
		func(gtx C) D {
			return th.SectionWith(gtx, "Keyboard layouts", th.Button(&k.add, "Add layout", ui.Ghost).WithIcon(ui.IcAdd).WithSmall().Layout)
		},
		func(gtx C) D {
			var rows []W
			for i, r := range k.rows {
				i, r := i, r
				rows = append(rows, func(gtx C) D {
					sub := ""
					if i == 0 {
						sub = "Main layout"
					}
					return th.Row(gtx, ui.Row{Icon: ui.IcKeyboard, Title: sys.SourceTitle(r.s), Subtitle: sub,
						Trailing: func(gtx C) D {
							if k.busy {
								return th.Spinner(gtx, 18)
							}
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									if i == 0 {
										return D{}
									}
									return th.Button(&r.up, "Make main", ui.Ghost).WithSmall().Layout(gtx)
								}),
								layout.Rigid(func(gtx C) D {
									if len(k.rows) < 2 {
										return D{}
									}
									return th.IconButton(gtx, &r.remove, ui.IcClose, 18, th.P.TextMuted)
								}),
							)
						}})
				})
			}
			if len(k.rows) > 1 && k.shortcut != "" {
				rows = append(rows, func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcInfo, Title: "Switch layouts with " + k.shortcut})
				})
			}
			rows = append(rows, func(gtx C) D {
				sub := "Currently " + k.system
				if k.system == "" {
					sub = "Not set"
				}
				return th.Row(gtx, ui.Row{Icon: ui.IcLock, Title: "Login screen layout", Subtitle: sub,
					Trailing: th.Button(&k.toLogin, "Use mine", ui.Secondary).WithSmall().Layout})
			})
			if k.imf == "" {
				rows = append(rows, func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcText, Title: "Typing Chinese, Japanese or Korean?",
						Subtitle: "Install an input method (ibus or fcitx5) from Apps or your software store, then add it here.", Wrap: true})
				})
			}
			return th.List(gtx, rows...)
		},
	}
}
