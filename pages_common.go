package main

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// gToggle binds a switch to a boolean gsettings key. Unsupported keys hide
// the row entirely.
type gToggle struct {
	schema, key string
	invert      bool
	ok          bool
	b           widget.Bool
}

// gChoice binds a segmented control to a string/enum/number key.
type gChoice struct {
	schema, key string
	values      []string // gsettings values, in display order
	labels      []string
	ok          bool
	sel         int
	seg         ui.Segmented
}

// gSlider binds a slider to a numeric key; it applies on release.
type gSlider struct {
	schema, key string
	min, max    float64
	integer     bool
	uint        bool
	ok          bool
	f           widget.Float
	dirty       bool
}

func (s *gSlider) value() float64 { return s.min + float64(s.f.Value)*(s.max-s.min) }

// loadSettings reads all bindings in the background, then applies them on
// the UI goroutine.
func (a *App) loadSettings(toggles []*gToggle, choices []*gChoice, sliders []*gSlider) {
	go func() {
		type tv struct{ ok, v bool }
		type cv struct {
			ok  bool
			sel int
		}
		type sv struct {
			ok bool
			v  float64
		}
		ts := make([]tv, len(toggles))
		for i, t := range toggles {
			ts[i].ok = sys.KeyExists(t.schema, t.key)
			if ts[i].ok {
				ts[i].v = sys.GBool(t.schema, t.key) != t.invert
			}
		}
		cs := make([]cv, len(choices))
		for i, c := range choices {
			cs[i].ok = sys.KeyExists(c.schema, c.key)
			cs[i].sel = -1
			if cs[i].ok {
				cur := sys.GGet(c.schema, c.key)
				for j, v := range c.values {
					if v == cur {
						cs[i].sel = j
					}
				}
			}
		}
		ss := make([]sv, len(sliders))
		for i, s := range sliders {
			ss[i].ok = sys.KeyExists(s.schema, s.key)
			if ss[i].ok {
				ss[i].v = sys.GFloat(s.schema, s.key)
			}
		}
		a.Post(func() {
			for i, t := range toggles {
				t.ok, t.b.Value = ts[i].ok, ts[i].v
			}
			for i, c := range choices {
				c.ok, c.sel = cs[i].ok, cs[i].sel
			}
			for i, s := range sliders {
				if s.f.Dragging() {
					continue
				}
				s.ok = ss[i].ok
				s.f.Value = float32((ss[i].v - s.min) / (s.max - s.min))
			}
		})
	}()
}

func (a *App) toggleRow(t *gToggle, ic *widget.Icon, title, subtitle string) W {
	if !t.ok {
		return nil
	}
	return func(gtx C) D {
		if t.b.Update(gtx) {
			v := t.b.Value != t.invert
			a.Do("", func() error { return sys.GSetBool(t.schema, t.key, v) }, nil)
		}
		return a.th.Row(gtx, ui.Row{Icon: ic, Title: title, Subtitle: subtitle, Wrap: true,
			Trailing: func(gtx C) D { return a.th.Switch(gtx, &t.b) }})
	}
}

func (a *App) choiceRow(c *gChoice, ic *widget.Icon, title, subtitle string) W {
	if !c.ok {
		return nil
	}
	return func(gtx C) D {
		if i, ok := c.seg.Update(gtx); ok && i != c.sel {
			c.sel = i
			v := c.values[i]
			a.Do("", func() error { return sys.GSet(c.schema, c.key, v) }, nil)
		}
		return a.th.Row(gtx, ui.Row{Icon: ic, Title: title, Subtitle: subtitle,
			Below: func(gtx C) D { return a.th.Segmented(gtx, &c.seg, c.labels, c.sel) }})
	}
}

func (a *App) sliderRow(s *gSlider, ic *widget.Icon, title string, format func(float64) string) W {
	if !s.ok {
		return nil
	}
	return func(gtx C) D {
		if s.f.Update(gtx) {
			s.dirty = true
		}
		if s.dirty && !s.f.Dragging() {
			s.dirty = false
			v := s.value()
			var val string
			switch {
			case s.uint:
				val = "uint32 " + itoa(int(math.Round(v)))
			case s.integer:
				val = itoa(int(math.Round(v)))
			default:
				val = ftoa(v)
			}
			a.Do("", func() error { return sys.GSet(s.schema, s.key, val) }, nil)
		}
		return a.th.Row(gtx, ui.Row{Icon: ic, Title: title,
			Trailing: a.th.Value(format(s.value())),
			Below:    func(gtx C) D { return a.th.Slider(gtx, &s.f) }})
	}
}

// grid lays out cells in equal-width columns. Cells in a row are measured
// first and then laid out again with the row's height so cards line up.
func grid(gtx C, cols int, gap unit.Dp, cells []W) D {
	if len(cells) == 0 {
		return D{}
	}
	g := gtx.Dp(gap)
	width := gtx.Constraints.Max.X
	cw := (width - g*(cols-1)) / cols
	y := 0
	for i := 0; i < len(cells); i += cols {
		end := min(i+cols, len(cells))
		rowH := 0
		for j := i; j < end; j++ {
			cg := gtx
			cg.Constraints = layout.Constraints{Min: image.Pt(cw, 0), Max: image.Pt(cw, gtx.Constraints.Max.Y)}
			m := op.Record(gtx.Ops)
			rowH = max(rowH, cells[j](cg).Size.Y)
			m.Stop()
		}
		for j := i; j < end; j++ {
			cg := gtx
			cg.Constraints = layout.Constraints{Min: image.Pt(cw, rowH), Max: image.Pt(cw, rowH)}
			off := op.Offset(image.Pt((j-i)*(cw+g), y)).Push(gtx.Ops)
			cells[j](cg)
			off.Pop()
		}
		y += rowH
		if end < len(cells) {
			y += g
		}
	}
	return D{Size: image.Pt(width, y)}
}

// columnsFor picks a column count for a grid of cards.
func columnsFor(gtx C, minCell unit.Dp, maxCols int) int {
	n := gtx.Constraints.Max.X / gtx.Dp(minCell)
	return max(1, min(n, maxCols))
}

func tempColor(th *ui.Theme, c float64) color.NRGBA {
	switch {
	case c >= 85:
		return th.P.Danger
	case c >= 70:
		return th.P.Warning
	}
	return th.P.Success
}

func usageColor(th *ui.Theme, frac float64) color.NRGBA {
	switch {
	case frac >= 0.92:
		return th.P.Danger
	case frac >= 0.8:
		return th.P.Warning
	}
	return th.P.Accent
}

// history is a fixed-size ring of samples for sparklines.
type history struct {
	vals []float64
	n    int
}

func (h *history) push(v float64) {
	if h.n == 0 {
		h.n = 60
	}
	h.vals = append(h.vals, v)
	if len(h.vals) > h.n {
		h.vals = h.vals[len(h.vals)-h.n:]
	}
}

// statCard is a compact metric card used on the overview and task manager.
// Cards in a grid row share a height, so the chart is pinned to the bottom
// edge to keep bars and sparklines aligned across the row.
func (a *App) statCard(gtx C, title, value, detail string, frac float64, c color.NRGBA, spark []float64) D {
	th := a.th
	return th.Card(gtx, func(gtx C) D {
		return layout.UniformInset(ui.S4).Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			text := func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(ui.OneLine(th.Text(ui.TSmallMed, th.P.TextMuted, title)).Layout),
					layout.Rigid(ui.Spacer(0, 4)),
					layout.Rigid(ui.OneLine(th.Text(ui.TextStyle{Size: 24, Weight: font.SemiBold}, th.P.Text, value)).Layout),
					layout.Rigid(ui.OneLine(th.Faint(detail)).Layout),
				)
			}
			chart := func(gtx C) D {
				if len(spark) >= 2 {
					return th.Sparkline(gtx, spark, c, 32)
				}
				return th.Bar(gtx, frac, c, 6)
			}
			m := op.Record(gtx.Ops)
			cg := gtx
			cg.Constraints.Min.Y = 0
			td := text(cg)
			tc := m.Stop()
			m = op.Record(gtx.Ops)
			cd := chart(cg)
			cc := m.Stop()
			gap := gtx.Dp(14)
			h := max(gtx.Constraints.Min.Y, td.Size.Y+gap+cd.Size.Y)
			tc.Add(gtx.Ops)
			off := op.Offset(image.Pt(0, h-cd.Size.Y)).Push(gtx.Ops)
			cc.Add(gtx.Ops)
			off.Pop()
			return D{Size: image.Pt(gtx.Constraints.Max.X, h)}
		})
	})
}

func itoa(i int) string { return strconv.Itoa(i) }

func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func timeAgo(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return itoa(int(d.Minutes())) + " min ago"
	case d < 24*time.Hour:
		return itoa(int(d.Hours())) + " h ago"
	}
	return t.Format("2 Jan 15:04")
}

func keyFocus(tag event.Tag) key.FocusCmd { return key.FocusCmd{Tag: tag} }

// invalidateSoon asks for another frame shortly, used while a throttled
// control still owes a final update.
func invalidateSoon(gtx C) op.InvalidateCmd {
	return op.InvalidateCmd{At: gtx.Now.Add(70 * time.Millisecond)}
}

type colorT = color.NRGBA

func listSlice(gtx C, th *ui.Theme, i, n int, w W) D { return th.ListSlice(gtx, i, n, w) }

func rgbC(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xff}
}

func layoutOffset(gtx C, x, y int) op.TransformStack {
	return op.Offset(image.Pt(x, y)).Push(gtx.Ops)
}

func clipRRect(gtx C, sz image.Point, r int) clip.Stack {
	return clip.UniformRRect(image.Rectangle{Max: sz}, r).Push(gtx.Ops)
}

// flexRow lays widgets out left to right with a small gap.
func flexRow(gtx C, ws ...W) D {
	children := make([]layout.FlexChild, 0, len(ws)*2)
	for i, w := range ws {
		if i > 0 {
			children = append(children, layout.Rigid(ui.Spacer(8, 0)))
		}
		children = append(children, layout.Rigid(w))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}
