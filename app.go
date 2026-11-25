package main

import (
	"image"
	"os"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type (
	C = layout.Context
	D = layout.Dimensions
	W = layout.Widget
)

// Page is one entry in the sidebar.
type Page interface {
	Title() string
	Subtitle() string
	Icon() *widget.Icon
	Keywords() string
	// Show is called every time the page becomes visible.
	Show()
	// Tick is called once per second while the page is visible.
	Tick()
	Layout(gtx C) D
}

type navGroup struct {
	title string
	pages []Page
}

type App struct {
	w      *app.Window
	th     *ui.Theme
	ov     ui.Overlay
	cfg    Config
	images *ui.ImageCache
	logo   paint.ImageOp

	groups  []navGroup
	pages   []Page
	current Page
	nav     map[Page]*widget.Clickable

	search  widget.Editor
	navList widget.List

	mu    sync.Mutex
	queue []func()

	maximized                bool
	serverDeco               bool
	minBtn, maxBtn, closeBtn widget.Clickable

	systemDark     bool
	themeWatched   bool
	lastThemeCheck time.Time
}

func NewApp() *App {
	a := &App{cfg: loadConfig(), nav: map[Page]*widget.Clickable{}}
	a.systemDark = sys.DarkMode()
	a.th = ui.NewTheme(a.wantDark())
	a.search.SingleLine = true
	a.search.Submit = true
	a.navList.Axis = layout.Vertical
	if img := ui.DecodePNG(iconPNG); img != nil {
		a.logo = paint.NewImageOp(img)
	}
	return a
}

func (a *App) wantDark() bool {
	switch a.cfg.Theme {
	case "light":
		return false
	case "dark":
		return true
	}
	return a.systemDark
}

func (a *App) buildPages() {
	a.groups = []navGroup{
		{"", []Page{newOverviewPage(a)}},
		{"Connections", []Page{newNetworkPage(a), newBluetoothPage(a), newFirewallPage(a)}},
		{"Device", []Page{newDisplayPage(a), newSoundPage(a), newPrintersPage(a), newPowerPage(a), newGraphicsPage(a), newFansPage(a), newLaptopPage(a), newInputPage(a)}},
		{"Storage & apps", []Page{newStoragePage(a), newAppsPage(a), newDefaultAppsPage(a), newStartupPage(a)}},
		{"Personalise", []Page{newAppearancePage(a), newPrivacyPage(a), newAccessibilityPage(a), newDateTimePage(a)}},
		{"System", []Page{newHealthPage(a), newUsersPage(a), newTasksPage(a), newServicesPage(a), newUpdatesPage(a), newDriversPage(a), newAboutPage(a)}},
	}
	for _, g := range a.groups {
		for _, p := range g.pages {
			a.pages = append(a.pages, p)
			a.nav[p] = new(widget.Clickable)
		}
	}
}

func (a *App) Run() {
	opts := []app.Option{
		app.Title("Linux Centre"),
		app.Size(unit.Dp(1180), unit.Dp(780)),
		app.MinSize(unit.Dp(760), unit.Dp(520)),
	}
	// On Wayland we draw our own title bar (GNOME offers no server-side
	// decorations). On X11 the window manager's frame is used.
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		opts = append(opts, app.Decorated(false))
	}
	a.w = new(app.Window)
	a.w.Option(opts...)
	a.images = ui.NewImageCache(a.invalidate)
	a.buildPages()
	a.Navigate(a.pages[0])
	a.themeWatched = sys.WatchDarkMode(func(dark bool) {
		a.Post(func() {
			a.systemDark = dark
			a.applyTheme()
		})
	})

	go func() {
		t := time.NewTicker(time.Second)
		for range t.C {
			a.Post(func() {
				if a.current != nil {
					a.current.Tick()
				}
				a.checkSystemTheme()
			})
		}
	}()

	bench := newFrameBench(os.Getenv("LC_BENCH") != "")
	var ops op.Ops
	for {
		switch e := a.w.Event().(type) {
		case app.DestroyEvent:
			return
		case app.ConfigEvent:
			a.maximized = e.Config.Mode == app.Maximized || e.Config.Mode == app.Fullscreen
			a.serverDeco = e.Config.Decorated
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			a.drain()
			bench.before(a, e)
			a.layout(gtx)
			e.Frame(gtx.Ops)
			if bench.after(a) {
				return
			}
		}
	}
}

// Post schedules fn on the UI goroutine. All page state is mutated there,
// so background work hands results back through Post instead of locking.
func (a *App) Post(fn func()) {
	a.mu.Lock()
	a.queue = append(a.queue, fn)
	a.mu.Unlock()
	a.invalidate()
}

func (a *App) invalidate() {
	if a.w != nil {
		a.w.Invalidate()
	}
}

func (a *App) drain() {
	a.mu.Lock()
	q := a.queue
	a.queue = nil
	a.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

// Async runs work in the background and delivers its result on the UI
// goroutine.
func Async[T any](a *App, work func() T, done func(T)) {
	go func() {
		v := work()
		a.Post(func() { done(v) })
	}()
}

// Do runs an action in the background and reports failure as a toast.
// success is shown on completion when non-empty; after runs either way.
func (a *App) Do(success string, work func() error, after func(error)) {
	Async(a, work, func(err error) {
		if err != nil {
			a.Error(err)
		} else if success != "" {
			a.Toast(success)
		}
		if after != nil {
			after(err)
		}
	})
}

func (a *App) Toast(msg string) { a.ov.Toast(msg, false); a.invalidate() }

func (a *App) Error(err error) {
	if err == nil {
		return
	}
	msg := err.Error()
	if len(msg) > 0 {
		msg = strings.ToUpper(msg[:1]) + msg[1:]
	}
	a.ov.Toast(msg, true)
	a.invalidate()
}

func (a *App) Dialog(d *ui.Dialog) { a.ov.Show(d); a.invalidate() }

// Confirm asks before doing something destructive.
func (a *App) Confirm(title, message, action string, danger bool, onYes func()) {
	a.Dialog(&ui.Dialog{Title: title, Message: message, ConfirmText: action, Danger: danger,
		OnConfirm: func() bool { onYes(); return true }})
}

func (a *App) Navigate(p Page) {
	if a.current == p {
		return
	}
	a.current = p
	p.Show()
	a.invalidate()
}

// checkSystemTheme polls the desktop's dark style when change signals are
// unavailable. With the portal watch in place it only re-checks rarely, as
// a safety net.
func (a *App) checkSystemTheme() {
	every := 4 * time.Second
	if a.themeWatched {
		every = time.Minute
	}
	if time.Since(a.lastThemeCheck) < every {
		return
	}
	a.lastThemeCheck = time.Now()
	go func() {
		dark := sys.DarkMode()
		a.Post(func() {
			a.systemDark = dark
			a.applyTheme()
		})
	}()
}

func (a *App) applyTheme() {
	if d := a.wantDark(); d != a.th.Dark {
		a.th.SetDark(d)
		a.invalidate()
	}
}

// ---------------------------------------------------------------------------
// Layout
// ---------------------------------------------------------------------------

func (a *App) layout(gtx C) {
	th := a.th
	paint.Fill(gtx.Ops, th.P.Bg)
	a.handleKeys(gtx)
	layout.Flex{}.Layout(gtx,
		layout.Rigid(a.layoutSidebar),
		layout.Rigid(func(gtx C) D {
			w := max(1, gtx.Dp(1))
			sz := image.Pt(w, gtx.Constraints.Max.Y)
			paint.FillShape(gtx.Ops, th.P.Border, clip.Rect{Max: sz}.Op())
			return D{Size: sz}
		}),
		layout.Flexed(1, func(gtx C) D {
			return layout.Stack{}.Layout(gtx,
				layout.Expanded(func(gtx C) D {
					return layout.Inset{Top: unit.Dp(headerHeight)}.Layout(gtx, func(gtx C) D {
						gtx.Constraints.Min = gtx.Constraints.Max
						return a.current.Layout(gtx)
					})
				}),
				layout.Stacked(a.layoutTopBar),
			)
		}),
	)
	a.ov.Layout(gtx, th)
}

const headerHeight = 44

func (a *App) handleKeys(gtx C) {
	for {
		ev, ok := gtx.Event(key.Filter{Name: "F", Required: key.ModShortcut}, key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case "F":
			gtx.Execute(key.FocusCmd{Tag: &a.search})
		case key.NameEscape:
			if a.search.Len() > 0 {
				a.search.SetText("")
			}
		}
	}
}

func (a *App) layoutTopBar(gtx C) D {
	h := gtx.Dp(headerHeight)
	size := image.Pt(gtx.Constraints.Max.X, h)
	// Drag the window from the empty header area.
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
	area.Pop()
	if a.serverDeco {
		return D{Size: size}
	}
	if a.minBtn.Clicked(gtx) {
		a.w.Perform(system.ActionMinimize)
	}
	if a.maxBtn.Clicked(gtx) {
		if a.maximized {
			a.w.Perform(system.ActionUnmaximize)
		} else {
			a.w.Perform(system.ActionMaximize)
		}
	}
	if a.closeBtn.Clicked(gtx) {
		a.w.Perform(system.ActionClose)
	}
	gtx.Constraints.Min = size
	layout.Inset{Right: ui.S3}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceStart}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return a.windowButton(gtx, &a.minBtn, ui.IcMinimize, false) }),
			layout.Rigid(ui.Spacer(10, 0)),
			layout.Rigid(func(gtx C) D {
				ic := ui.IcMaximize
				if a.maximized {
					ic = ui.IcRestore
				}
				return a.windowButton(gtx, &a.maxBtn, ic, false)
			}),
			layout.Rigid(ui.Spacer(10, 0)),
			layout.Rigid(func(gtx C) D { return a.windowButton(gtx, &a.closeBtn, ui.IcClose, true) }),
		)
	})
	return D{Size: size}
}

func (a *App) windowButton(gtx C, c *widget.Clickable, ic *widget.Icon, isClose bool) D {
	th := a.th
	return c.Layout(gtx, func(gtx C) D {
		px := gtx.Dp(24)
		bg := ui.Mix(th.P.Bg, th.P.Text, 0.08)
		fg := th.P.Text
		if c.Hovered() {
			bg = ui.Mix(th.P.Bg, th.P.Text, 0.16)
			if isClose {
				bg, fg = th.P.Danger, ui.WithAlpha(th.P.Surface, 0xff)
				if th.Dark {
					fg = th.P.Text
				}
			}
		}
		ui.FillCircle(gtx.Ops, image.Pt(px/2, px/2), px/2, bg)
		isz := gtx.Dp(14)
		off := op.Offset(image.Pt((px-isz)/2, (px-isz)/2)).Push(gtx.Ops)
		gtx.Constraints = layout.Exact(image.Pt(isz, isz))
		ic.Layout(gtx, fg)
		off.Pop()
		return D{Size: image.Pt(px, px)}
	})
}

func (a *App) layoutSidebar(gtx C) D {
	th := a.th
	width := gtx.Dp(252)
	gtx.Constraints = layout.Exact(image.Pt(width, gtx.Constraints.Max.Y))
	paint.FillShape(gtx.Ops, th.P.Sidebar, clip.Rect{Max: gtx.Constraints.Max}.Op())

	// Search submits to the first match.
	for {
		ev, ok := a.search.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			if m := a.matches(); len(m) > 0 {
				a.Navigate(m[0])
				a.search.SetText("")
			}
		}
	}
	for p, c := range a.nav {
		if c.Clicked(gtx) {
			a.Navigate(p)
		}
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// Brand (also a drag handle for the window).
		layout.Rigid(func(gtx C) D {
			h := gtx.Dp(64)
			sz := image.Pt(gtx.Constraints.Max.X, h)
			area := clip.Rect{Max: sz}.Push(gtx.Ops)
			system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
			area.Pop()
			gtx.Constraints = layout.Exact(sz)
			layout.Inset{Left: ui.S5, Top: ui.S2}.Layout(gtx, func(gtx C) D {
				return ui.VCenter(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							px := gtx.Dp(28)
							gtx.Constraints = layout.Exact(image.Pt(px, px))
							return widget.Image{Src: a.logo, Fit: widget.Contain, Scale: 1}.Layout(gtx)
						}),
						layout.Rigid(ui.Spacer(10, 0)),
						layout.Rigid(th.Text(ui.TextStyle{Size: 16, Weight: font.SemiBold}, th.P.Text, "Linux Centre").Layout),
					)
				})
			})
			return D{Size: sz}
		}),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: ui.S3, Right: ui.S3, Bottom: ui.S2}.Layout(gtx, func(gtx C) D {
				return th.Field(gtx, &a.search, "Search settings", ui.IcSearch)
			})
		}),
		layout.Flexed(1, func(gtx C) D {
			items := a.navItems()
			l := material.List(th.Theme, &a.navList)
			styleScrollbar(&l, th)
			return l.Layout(gtx, len(items), func(gtx C, i int) D {
				return items[i](gtx)
			})
		}),
	)
}

func (a *App) matches() []Page {
	q := strings.ToLower(strings.TrimSpace(a.search.Text()))
	if q == "" {
		return a.pages
	}
	var out []Page
	for _, p := range a.pages {
		hay := strings.ToLower(p.Title() + " " + p.Keywords())
		ok := true
		for _, w := range strings.Fields(q) {
			if !strings.Contains(hay, w) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, p)
		}
	}
	return out
}

func (a *App) navItems() []W {
	th := a.th
	var items []W
	q := strings.TrimSpace(a.search.Text())
	if q != "" {
		m := a.matches()
		if len(m) == 0 {
			items = append(items, func(gtx C) D {
				return layout.Inset{Left: ui.S5, Top: ui.S4}.Layout(gtx, th.Faint("No matching settings").Layout)
			})
		}
		for _, p := range m {
			items = append(items, a.navItem(p))
		}
		return items
	}
	for _, g := range a.groups {
		var shown []Page
		for _, p := range g.pages {
			if h, ok := p.(interface{ Hidden() bool }); ok && h.Hidden() {
				continue
			}
			shown = append(shown, p)
		}
		g.pages = shown
		if g.title != "" {
			title := g.title
			items = append(items, func(gtx C) D {
				return layout.Inset{Left: ui.S5, Top: ui.S4, Bottom: ui.S1}.Layout(gtx, th.Text(ui.TCaption, th.P.TextFaint, strings.ToUpper(title)).Layout)
			})
		}
		for _, p := range g.pages {
			items = append(items, a.navItem(p))
		}
	}
	items = append(items, ui.Spacer(0, 16))
	return items
}

func (a *App) navItem(p Page) W {
	th := a.th
	return func(gtx C) D {
		c := a.nav[p]
		return layout.Inset{Left: ui.S3, Right: ui.S3, Top: 1, Bottom: 1}.Layout(gtx, func(gtx C) D {
			return c.Layout(gtx, func(gtx C) D {
				h := gtx.Dp(36)
				sz := image.Pt(gtx.Constraints.Max.X, h)
				selected := a.current == p
				r := gtx.Dp(8)
				switch {
				case selected:
					ui.FillRRect(gtx.Ops, image.Rectangle{Max: sz}, r, th.P.AccentSoft)
				case c.Hovered():
					ui.FillRRect(gtx.Ops, image.Rectangle{Max: sz}, r, th.P.Hover)
				}
				gtx.Constraints = layout.Exact(sz)
				layout.Inset{Left: ui.S3, Right: ui.S3}.Layout(gtx, func(gtx C) D {
					return ui.VCenter(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								col := th.P.TextMuted
								if selected {
									col = th.P.Accent
								}
								return ui.Icon(gtx, p.Icon(), 19, col)
							}),
							layout.Rigid(ui.Spacer(12, 0)),
							layout.Flexed(1, func(gtx C) D {
								ts := ui.TBody
								col := th.P.Text
								if selected {
									ts = ui.TBodyMed
								}
								return ui.OneLine(th.Text(ts, col, p.Title())).Layout(gtx)
							}),
							layout.Rigid(func(gtx C) D {
								b, ok := p.(interface{ Badge() int })
								if !ok || b.Badge() == 0 {
									return D{}
								}
								return th.Badge(gtx, itoa(b.Badge()), th.P.Danger, ui.WithAlpha(th.P.Danger, 0x22))
							}),
						)
					})
				})
				ui.Pointer(gtx, sz)
				return D{Size: sz}
			})
		})
	}
}

func styleScrollbar(l *material.ListStyle, th *ui.Theme) {
	l.Indicator.Color = ui.WithAlpha(th.P.Text, 0x28)
	l.Indicator.HoverColor = ui.WithAlpha(th.P.Text, 0x48)
	l.Indicator.MinorWidth = 6
	l.Indicator.CornerRadius = 3
	l.Track.MinorPadding = 2
}

// ---------------------------------------------------------------------------
// Page scaffolding
// ---------------------------------------------------------------------------

const contentMaxWidth = 880

// Content lays out a scrollable page: a header followed by blocks.
func (a *App) Content(gtx C, p Page, list *widget.List, action W, blocks ...W) D {
	return a.ContentN(gtx, p, list, action, len(blocks), func(gtx C, i int) D { return blocks[i](gtx) })
}

// ContentN is Content for long, virtualised lists.
func (a *App) ContentN(gtx C, p Page, list *widget.List, action W, n int, item func(gtx C, i int) D) D {
	th := a.th
	list.Axis = layout.Vertical
	l := material.List(th.Theme, list)
	styleScrollbar(&l, th)
	return l.Layout(gtx, n+2, func(gtx C, i int) D {
		return a.column(gtx, func(gtx C) D {
			switch {
			case i == 0:
				if p.Title() == "" {
					return D{Size: image.Pt(0, gtx.Dp(4))}
				}
				return a.pageHeader(gtx, p.Title(), p.Subtitle(), action)
			case i == n+1:
				return D{Size: image.Pt(0, gtx.Dp(48))}
			}
			return item(gtx, i-1)
		})
	})
}

// column centres content and caps its width so long rows stay readable.
func (a *App) column(gtx C, w W) D {
	maxW := gtx.Dp(contentMaxWidth)
	pad := gtx.Dp(36)
	if gtx.Constraints.Max.X < gtx.Dp(900) {
		pad = gtx.Dp(24)
	}
	avail := gtx.Constraints.Max.X - 2*pad
	width := min(avail, maxW)
	left := (gtx.Constraints.Max.X - width) / 2
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
	off := op.Offset(image.Pt(left, 0)).Push(gtx.Ops)
	d := w(cgtx)
	off.Pop()
	return D{Size: image.Pt(gtx.Constraints.Max.X, d.Size.Y)}
}

func (a *App) pageHeader(gtx C, title, subtitle string, action W) D {
	th := a.th
	return layout.Inset{Top: ui.S2, Bottom: ui.S2}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.End}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(th.Text(ui.TDisplay, th.P.Text, title).Layout),
					layout.Rigid(func(gtx C) D {
						if subtitle == "" {
							return D{}
						}
						return layout.Inset{Top: 2}.Layout(gtx, th.Text(ui.TBody, th.P.TextMuted, subtitle).Layout)
					}),
				)
			}),
			layout.Rigid(func(gtx C) D {
				if action == nil {
					return D{}
				}
				return layout.Inset{Left: ui.S4}.Layout(gtx, action)
			}),
		)
	})
}

// SubHeader renders a back button and title for drill-down views.
func (a *App) SubHeader(gtx C, back *widget.Clickable, title, subtitle string, action W) D {
	th := a.th
	return layout.Inset{Top: ui.S2, Bottom: ui.S2}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Right: ui.S3}.Layout(gtx, func(gtx C) D {
					return th.IconButton(gtx, back, ui.IcBack, 36, th.P.Text)
				})
			}),
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(ui.OneLine(th.Text(ui.THeadline, th.P.Text, title)).Layout),
					layout.Rigid(func(gtx C) D {
						if subtitle == "" {
							return D{}
						}
						return ui.OneLine(th.Muted(subtitle)).Layout(gtx)
					}),
				)
			}),
			layout.Rigid(func(gtx C) D {
				if action == nil {
					return D{}
				}
				return layout.Inset{Left: ui.S3}.Layout(gtx, action)
			}),
		)
	})
}
