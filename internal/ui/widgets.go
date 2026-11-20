package ui

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// ---------------------------------------------------------------------------
// Drawing primitives
// ---------------------------------------------------------------------------

func FillRRect(ops *op.Ops, r image.Rectangle, radius int, c color.NRGBA) {
	paint.FillShape(ops, c, clip.UniformRRect(r, radius).Op(ops))
}

// BorderRRect draws a filled rounded rectangle with a 1px border.
func BorderRRect(gtx C, r image.Rectangle, radius int, fill, border color.NRGBA) {
	w := max(1, gtx.Dp(1))
	FillRRect(gtx.Ops, r, radius, border)
	FillRRect(gtx.Ops, r.Inset(w), max(0, radius-w), fill)
}

func FillCircle(ops *op.Ops, center image.Point, r int, c color.NRGBA) {
	rect := image.Rect(center.X-r, center.Y-r, center.X+r, center.Y+r)
	paint.FillShape(ops, c, clip.Ellipse(rect).Op(ops))
}

func Pointer(gtx C, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	pointer.CursorPointer.Add(gtx.Ops)
}

// Icon draws a vector icon at a fixed size.
func Icon(gtx C, ic *widget.Icon, size unit.Dp, c color.NRGBA) D {
	px := gtx.Dp(size)
	gtx.Constraints = layout.Exact(image.Pt(px, px))
	if ic == nil {
		return D{Size: image.Pt(px, px)}
	}
	return ic.Layout(gtx, c)
}

func Spacer(w, h unit.Dp) W {
	return func(gtx C) D { return D{Size: image.Pt(gtx.Dp(w), gtx.Dp(h))} }
}

func HDivider(gtx C, c color.NRGBA) D {
	h := max(1, gtx.Dp(1))
	size := image.Pt(gtx.Constraints.Max.X, h)
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
	return D{Size: size}
}

// ---------------------------------------------------------------------------
// Buttons
// ---------------------------------------------------------------------------

type ButtonKind int

const (
	Primary ButtonKind = iota
	Secondary
	Danger
	Ghost
	Tonal
)

type ButtonStyle struct {
	th       *Theme
	Click    *widget.Clickable
	Label    string
	Icon     *widget.Icon
	Kind     ButtonKind
	Disabled bool
	Busy     bool
	Small    bool
	Wide     bool // fill available width
}

func (t *Theme) Button(c *widget.Clickable, label string, kind ButtonKind) ButtonStyle {
	return ButtonStyle{th: t, Click: c, Label: label, Kind: kind}
}

func (b ButtonStyle) WithIcon(ic *widget.Icon) ButtonStyle { b.Icon = ic; return b }
func (b ButtonStyle) WithSmall() ButtonStyle               { b.Small = true; return b }
func (b ButtonStyle) WithWide() ButtonStyle                { b.Wide = true; return b }
func (b ButtonStyle) WithDisabled(d bool) ButtonStyle      { b.Disabled = d; return b }
func (b ButtonStyle) WithBusy(busy bool) ButtonStyle       { b.Busy = busy; return b }

func (b ButtonStyle) colors() (bg, fg, border color.NRGBA) {
	p := b.th.P
	hover := b.Click.Hovered() && !b.Disabled
	press := b.Click.Pressed() && !b.Disabled
	switch b.Kind {
	case Primary:
		bg, fg = p.Accent, p.OnAccent
		if hover {
			bg = p.AccentHover
		}
	case Danger:
		bg, fg = p.Danger, rgb(0xffffff)
		if hover {
			bg = Mix(p.Danger, rgb(0x000000), 0.12)
		}
	case Secondary:
		bg, fg, border = p.Surface, p.Text, p.Border
		if hover {
			bg = Mix(p.Surface, p.Text, 0.05)
		}
	case Tonal:
		bg, fg = p.AccentSoft, p.Accent
		if hover {
			bg = WithAlpha(p.Accent, p.AccentSoft.A+0x12)
		}
	case Ghost:
		fg = p.TextMuted
		if hover {
			bg, fg = p.Hover, p.Text
		}
	}
	if press {
		bg = Mix(bg, p.Text, 0.08)
	}
	if b.Disabled {
		bg = WithAlpha(bg, bg.A/2)
		fg = WithAlpha(fg, 0x70)
		border = WithAlpha(border, border.A/2)
	}
	return
}

func (b ButtonStyle) Layout(gtx C) D {
	if b.Disabled || b.Busy {
		gtx = gtx.Disabled()
	}
	h := gtx.Dp(34)
	padX := gtx.Dp(14)
	ts := TBodyMed
	if b.Small {
		h = gtx.Dp(28)
		padX = gtx.Dp(10)
		ts = TSmallMed
	}
	if b.Label == "" {
		padX = 0
	}
	bg, fg, border := b.colors()
	return b.Click.Layout(gtx, func(gtx C) D {
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		macro := op.Record(gtx.Ops)
		cd := layout.Flex{Alignment: layout.Middle}.Layout(cgtx,
			layout.Rigid(func(gtx C) D {
				if b.Busy {
					sz := gtx.Dp(14)
					gtx.Constraints = layout.Exact(image.Pt(sz, sz))
					l := material.Loader(b.th.Theme)
					l.Color = fg
					return l.Layout(gtx)
				}
				if b.Icon == nil {
					return D{}
				}
				return Icon(gtx, b.Icon, 18, fg)
			}),
			layout.Rigid(func(gtx C) D {
				if b.Label == "" {
					return D{}
				}
				if b.Icon != nil || b.Busy {
					gtx.Constraints.Min.X = 0
					return layout.Inset{Left: S2}.Layout(gtx, OneLine(b.th.Text(ts, fg, b.Label)).Layout)
				}
				return OneLine(b.th.Text(ts, fg, b.Label)).Layout(gtx)
			}),
		)
		call := macro.Stop()
		w := cd.Size.X + 2*padX
		if b.Label == "" {
			w = h
		}
		if b.Wide {
			w = max(w, gtx.Constraints.Max.X)
		}
		w = max(w, gtx.Constraints.Min.X)
		size := image.Pt(w, h)
		r := gtx.Dp(RadiusButton)
		if border.A > 0 {
			BorderRRect(gtx, image.Rectangle{Max: size}, r, bg, border)
		} else if bg.A > 0 {
			FillRRect(gtx.Ops, image.Rectangle{Max: size}, r, bg)
		}
		off := op.Offset(image.Pt((w-cd.Size.X)/2, (h-cd.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		if !b.Disabled {
			Pointer(gtx, size)
		}
		return D{Size: size}
	})
}

// IconButton is a round, borderless button used in toolbars.
func (t *Theme) IconButton(gtx C, c *widget.Clickable, ic *widget.Icon, size unit.Dp, fg color.NRGBA) D {
	return c.Layout(gtx, func(gtx C) D {
		px := gtx.Dp(size)
		sz := image.Pt(px, px)
		if c.Hovered() {
			FillCircle(gtx.Ops, image.Pt(px/2, px/2), px/2, t.P.Hover)
		}
		if c.Pressed() {
			FillCircle(gtx.Ops, image.Pt(px/2, px/2), px/2, t.P.Pressed)
		}
		isz := gtx.Dp(size * 0.55)
		off := op.Offset(image.Pt((px-isz)/2, (px-isz)/2)).Push(gtx.Ops)
		gtx.Constraints = layout.Exact(image.Pt(isz, isz))
		ic.Layout(gtx, fg)
		off.Pop()
		Pointer(gtx, sz)
		return D{Size: sz}
	})
}

// ---------------------------------------------------------------------------
// Switch
// ---------------------------------------------------------------------------

var switchAnim = map[*widget.Bool]float32{}

func (t *Theme) Switch(gtx C, b *widget.Bool) D {
	return t.SwitchState(gtx, b, false)
}

func (t *Theme) SwitchState(gtx C, b *widget.Bool, disabled bool) D {
	if disabled {
		gtx = gtx.Disabled()
	}
	w, h := gtx.Dp(42), gtx.Dp(24)
	target := float32(0)
	if b.Value {
		target = 1
	}
	pos, ok := switchAnim[b]
	if !ok {
		pos = target
	}
	if pos != target {
		step := float32(1) / 7
		if pos < target {
			pos = min(target, pos+step)
		} else {
			pos = max(target, pos-step)
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	switchAnim[b] = pos
	return b.Layout(gtx, func(gtx C) D {
		size := image.Pt(w, h)
		off := Mix(t.P.Border, t.P.TextFaint, 0.35)
		if t.Dark {
			off = rgb(0x45454f)
		}
		track := Mix(off, t.P.Accent, pos)
		if disabled {
			track = WithAlpha(track, 0x60)
		}
		FillRRect(gtx.Ops, image.Rectangle{Max: size}, h/2, track)
		pad := gtx.Dp(3)
		kr := h/2 - pad
		cx := pad + kr + int(pos*float32(w-2*pad-2*kr))
		FillCircle(gtx.Ops, image.Pt(cx, h/2+max(1, gtx.Dp(0.5))), kr, WithAlpha(t.P.Shadow, 0x30))
		FillCircle(gtx.Ops, image.Pt(cx, h/2), kr, rgb(0xffffff))
		if !disabled {
			Pointer(gtx, size)
		}
		return D{Size: size}
	})
}

// ---------------------------------------------------------------------------
// Slider
// ---------------------------------------------------------------------------

func (t *Theme) Slider(gtx C, f *widget.Float) D {
	return t.SliderColor(gtx, f, t.P.Accent)
}

func (t *Theme) SliderColor(gtx C, f *widget.Float, accent color.NRGBA) D {
	h := gtx.Dp(28)
	width := gtx.Constraints.Max.X
	if width > gtx.Dp(420) && gtx.Constraints.Min.X < width {
		width = max(gtx.Constraints.Min.X, gtx.Dp(420))
	}
	thumb := gtx.Dp(9)
	{
		gtx := gtx
		off := op.Offset(image.Pt(thumb, 0)).Push(gtx.Ops)
		gtx.Constraints.Min = image.Pt(width-2*thumb, h)
		f.Layout(gtx, layout.Horizontal, unit.Dp(9))
		off.Pop()
	}
	v := min(max(f.Value, 0), 1)
	trackH := gtx.Dp(5)
	y := (h - trackH) / 2
	inner := width - 2*thumb
	fillX := thumb + int(v*float32(inner))
	FillRRect(gtx.Ops, image.Rect(thumb, y, width-thumb, y+trackH), trackH/2, t.P.SurfaceAlt)
	if t.Dark {
		FillRRect(gtx.Ops, image.Rect(thumb, y, width-thumb, y+trackH), trackH/2, rgb(0x3a3a43))
	} else {
		FillRRect(gtx.Ops, image.Rect(thumb, y, width-thumb, y+trackH), trackH/2, rgb(0xdcdce3))
	}
	FillRRect(gtx.Ops, image.Rect(thumb, y, fillX, y+trackH), trackH/2, accent)
	r := thumb
	if f.Dragging() {
		FillCircle(gtx.Ops, image.Pt(fillX, h/2), r+gtx.Dp(5), WithAlpha(accent, 0x30))
	}
	FillCircle(gtx.Ops, image.Pt(fillX, h/2+1), r, WithAlpha(t.P.Shadow, 0x40))
	FillCircle(gtx.Ops, image.Pt(fillX, h/2), r, rgb(0xffffff))
	FillCircle(gtx.Ops, image.Pt(fillX, h/2), r-gtx.Dp(3), accent)
	Pointer(gtx, image.Pt(width, h))
	return D{Size: image.Pt(width, h)}
}

// ---------------------------------------------------------------------------
// Cards and rows
// ---------------------------------------------------------------------------

// Card draws its content on a rounded surface. Content is clipped to the
// rounded shape so hovered rows don't spill over the corners.
func (t *Theme) Card(gtx C, w W) D {
	r := gtx.Dp(RadiusCard)
	macro := op.Record(gtx.Ops)
	dims := func() D {
		cl := clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Max}, r).Push(gtx.Ops)
		defer cl.Pop()
		return w(gtx)
	}()
	call := macro.Stop()
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	size := image.Pt(max(dims.Size.X, gtx.Constraints.Min.X), max(dims.Size.Y, gtx.Constraints.Min.Y))
	rect := image.Rectangle{Max: size}
	if !t.Dark {
		FillRRect(gtx.Ops, rect.Add(image.Pt(0, gtx.Dp(1))), r, t.P.Shadow)
	}
	BorderRRect(gtx, rect, r, t.P.Surface, t.P.Border)
	cl := clip.UniformRRect(rect, r).Push(gtx.Ops)
	call.Add(gtx.Ops)
	cl.Pop()
	return D{Size: size}
}

// List renders rows inside one card with hairline dividers between them.
func (t *Theme) List(gtx C, rows ...W) D {
	return t.Card(gtx, func(gtx C) D {
		var children []layout.FlexChild
		first := true
		for _, r := range rows {
			if r == nil {
				continue
			}
			if !first {
				children = append(children, layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: S4, Right: S4}.Layout(gtx, func(gtx C) D { return HDivider(gtx, t.P.Divider) })
				}))
			}
			first = false
			rr := r
			children = append(children, layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return rr(gtx)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

type Row struct {
	Icon      *widget.Icon
	IconColor color.NRGBA // zero = muted text colour
	Leading   W           // replaces Icon when set
	Title     string
	Subtitle  string
	Trailing  W
	Click     *widget.Clickable
	Chevron   bool
	Danger    bool
	Selected  bool
	Wrap      bool // allow subtitle to wrap
	Below     W    // extra content below the text (sliders etc.)
}

func (t *Theme) Row(gtx C, r Row) D {
	body := func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Left: S4, Right: S4, Top: S3, Bottom: S3}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(28)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							switch {
							case r.Leading != nil:
								return layout.Inset{Right: S3}.Layout(gtx, r.Leading)
							case r.Icon != nil:
								c := r.IconColor
								if c.A == 0 {
									c = t.P.TextMuted
								}
								if r.Danger {
									c = t.P.Danger
								}
								return layout.Inset{Right: S3}.Layout(gtx, func(gtx C) D { return Icon(gtx, r.Icon, 20, c) })
							}
							return D{}
						}),
						layout.Flexed(1, func(gtx C) D {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									c := t.P.Text
									if r.Danger {
										c = t.P.Danger
									}
									return OneLine(t.Text(TBodyMed, c, r.Title)).Layout(gtx)
								}),
								layout.Rigid(func(gtx C) D {
									if r.Subtitle == "" {
										return D{}
									}
									l := t.Muted(r.Subtitle)
									if !r.Wrap {
										l.MaxLines = 1
									}
									return layout.Inset{Top: 1}.Layout(gtx, l.Layout)
								}),
							)
						}),
						layout.Rigid(func(gtx C) D {
							if r.Trailing == nil {
								return D{}
							}
							return layout.Inset{Left: S3}.Layout(gtx, r.Trailing)
						}),
						layout.Rigid(func(gtx C) D {
							if !r.Chevron {
								return D{}
							}
							return layout.Inset{Left: S2}.Layout(gtx, func(gtx C) D {
								return Icon(gtx, IcChevronRight, 20, t.P.TextFaint)
							})
						}),
					)
				}),
				layout.Rigid(func(gtx C) D {
					if r.Below == nil {
						return D{}
					}
					return layout.Inset{Top: S2}.Layout(gtx, r.Below)
				}),
			)
		})
		call := macro.Stop()
		if r.Selected {
			paint.FillShape(gtx.Ops, t.P.AccentSoft, clip.Rect{Max: dims.Size}.Op())
		} else if r.Click != nil && r.Click.Hovered() {
			paint.FillShape(gtx.Ops, t.P.Hover, clip.Rect{Max: dims.Size}.Op())
		}
		call.Add(gtx.Ops)
		if r.Click != nil {
			Pointer(gtx, dims.Size)
		}
		return dims
	}
	if r.Click != nil {
		return r.Click.Layout(gtx, body)
	}
	return body(gtx)
}

// Section renders a small heading above a card.
func (t *Theme) Section(gtx C, title string) D {
	return layout.Inset{Top: S6, Bottom: S2, Left: S1}.Layout(gtx, func(gtx C) D {
		return t.Text(TCaption, t.P.TextMuted, strings.ToUpper(title)).Layout(gtx)
	})
}

// SectionWith renders a heading with a trailing widget (e.g. a refresh link).
func (t *Theme) SectionWith(gtx C, title string, trailing W) D {
	return layout.Inset{Top: S5, Bottom: S2, Left: S1}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, t.Text(TCaption, t.P.TextMuted, strings.ToUpper(title)).Layout),
			layout.Rigid(trailing),
		)
	})
}

// Value is a right-aligned muted value for read-only rows.
func (t *Theme) Value(txt string) W {
	return func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
		l := t.Text(TBody, t.P.TextMuted, txt)
		l.MaxLines = 1
		l.Alignment = text.End
		return l.Layout(gtx)
	}
}

// ---------------------------------------------------------------------------
// Progress and charts
// ---------------------------------------------------------------------------

func (t *Theme) Bar(gtx C, frac float64, c color.NRGBA, height unit.Dp) D {
	h := gtx.Dp(height)
	w := gtx.Constraints.Max.X
	frac = math.Min(math.Max(frac, 0), 1)
	track := t.P.SurfaceAlt
	if t.Dark {
		track = rgb(0x33333b)
	}
	FillRRect(gtx.Ops, image.Rect(0, 0, w, h), h/2, track)
	if fw := int(frac * float64(w)); fw > 0 {
		FillRRect(gtx.Ops, image.Rect(0, 0, max(fw, h), h), h/2, c)
	}
	return D{Size: image.Pt(w, h)}
}

type Segment struct {
	Frac  float64
	Color color.NRGBA
}

// StackedBar draws segments side by side with tiny gaps, clipped to a pill.
func (t *Theme) StackedBar(gtx C, segs []Segment, height unit.Dp) D {
	h := gtx.Dp(height)
	w := gtx.Constraints.Max.X
	rect := image.Rect(0, 0, w, h)
	track := t.P.SurfaceAlt
	if t.Dark {
		track = rgb(0x33333b)
	}
	FillRRect(gtx.Ops, rect, h/3, track)
	cl := clip.UniformRRect(rect, h/3).Push(gtx.Ops)
	x := 0
	gap := max(1, gtx.Dp(2))
	for _, s := range segs {
		sw := int(s.Frac * float64(w))
		if sw <= 0 {
			continue
		}
		paint.FillShape(gtx.Ops, s.Color, clip.Rect{Min: image.Pt(x, 0), Max: image.Pt(min(x+sw, w), h)}.Op())
		x += sw
		paint.FillShape(gtx.Ops, t.P.Surface, clip.Rect{Min: image.Pt(x, 0), Max: image.Pt(min(x+gap, w), h)}.Op())
		x += gap
	}
	cl.Pop()
	return D{Size: image.Pt(w, h)}
}

// Ring draws a circular gauge with a label in the middle.
func (t *Theme) Ring(gtx C, frac float64, c color.NRGBA, size unit.Dp, center W) D {
	px := gtx.Dp(size)
	stroke := float32(gtx.Dp(size / 11))
	r := float32(px)/2 - stroke/2
	ctr := f32.Pt(float32(px)/2, float32(px)/2)
	track := t.P.SurfaceAlt
	if t.Dark {
		track = rgb(0x33333b)
	}
	arc := func(from, sweep float32, col color.NRGBA) {
		if sweep <= 0 {
			return
		}
		var p clip.Path
		p.Begin(gtx.Ops)
		start := f32.Pt(ctr.X+r*float32(math.Cos(float64(from))), ctr.Y+r*float32(math.Sin(float64(from))))
		p.MoveTo(start)
		p.ArcTo(ctr, ctr, sweep)
		paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: stroke}.Op())
		// Round caps.
		end := f32.Pt(ctr.X+r*float32(math.Cos(float64(from+sweep))), ctr.Y+r*float32(math.Sin(float64(from+sweep))))
		for _, pt := range []f32.Point{start, end} {
			FillCircle(gtx.Ops, image.Pt(int(pt.X+0.5), int(pt.Y+0.5)), int(stroke/2+0.5), col)
		}
	}
	const startAngle = math.Pi * 0.75
	const total = math.Pi * 1.5
	arc(startAngle, total, track)
	frac = math.Min(math.Max(frac, 0), 1)
	arc(startAngle, float32(frac)*total, c)
	if center != nil {
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		layout.Center.Layout(gtx, center)
	}
	return D{Size: image.Pt(px, px)}
}

// Sparkline renders a history series (values 0..1) as a filled line chart.
func (t *Theme) Sparkline(gtx C, values []float64, c color.NRGBA, height unit.Dp) D {
	w := gtx.Constraints.Max.X
	h := gtx.Dp(height)
	size := image.Pt(w, h)
	if len(values) < 2 {
		return D{Size: size}
	}
	n := len(values)
	step := float32(w) / float32(max(n-1, 1))
	pt := func(i int) f32.Point {
		v := float32(math.Min(math.Max(values[i], 0), 1))
		return f32.Pt(float32(i)*step, float32(h)-v*float32(h-2)-1)
	}
	var fill clip.Path
	fill.Begin(gtx.Ops)
	fill.MoveTo(f32.Pt(0, float32(h)))
	for i := 0; i < n; i++ {
		fill.LineTo(pt(i))
	}
	fill.LineTo(f32.Pt(float32(w), float32(h)))
	fill.Close()
	paint.FillShape(gtx.Ops, WithAlpha(c, 0x28), clip.Outline{Path: fill.End()}.Op())
	var line clip.Path
	line.Begin(gtx.Ops)
	line.MoveTo(pt(0))
	for i := 1; i < n; i++ {
		line.LineTo(pt(i))
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: line.End(), Width: float32(gtx.Dp(1.75))}.Op())
	return D{Size: size}
}

// ---------------------------------------------------------------------------
// Inputs
// ---------------------------------------------------------------------------

func (t *Theme) Field(gtx C, ed *widget.Editor, hint string, ic *widget.Icon) D {
	h := gtx.Dp(36)
	r := gtx.Dp(RadiusButton)
	focused := gtx.Focused(ed)
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Left: S3, Right: S3}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = h
		gtx.Constraints.Max.Y = h
		return VCenter(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if ic == nil {
						return D{}
					}
					return layout.Inset{Right: S2}.Layout(gtx, func(gtx C) D { return Icon(gtx, ic, 18, t.P.TextFaint) })
				}),
				layout.Flexed(1, func(gtx C) D {
					e := material.Editor(t.Theme, ed, hint)
					e.Font = font.Font{Typeface: "Inter"}
					e.TextSize = 14
					e.Color = t.P.Text
					e.HintColor = t.P.TextFaint
					e.SelectionColor = WithAlpha(t.P.Accent, 0x50)
					return e.Layout(gtx)
				}),
			)
		})
	})
	call := macro.Stop()
	size := image.Pt(gtx.Constraints.Max.X, h)
	bg := t.P.SurfaceAlt
	border := t.P.Border
	if focused {
		border = t.P.Accent
		bg = t.P.Surface
	}
	if focused {
		FillRRect(gtx.Ops, image.Rectangle{Max: size}.Inset(-gtx.Dp(2)), r+gtx.Dp(2), WithAlpha(t.P.Accent, 0x30))
	}
	BorderRRect(gtx, image.Rectangle{Max: size}, r, bg, border)
	call.Add(gtx.Ops)
	_ = dims
	return D{Size: size}
}

// Segmented is a pill of mutually exclusive options.
type Segmented struct {
	clicks []widget.Clickable
}

// Update returns the index of a newly clicked option.
func (s *Segmented) Update(gtx C) (int, bool) {
	for i := range s.clicks {
		if s.clicks[i].Clicked(gtx) {
			return i, true
		}
	}
	return 0, false
}

func (t *Theme) Segmented(gtx C, s *Segmented, options []string, selected int) D {
	for len(s.clicks) < len(options) {
		s.clicks = append(s.clicks, widget.Clickable{})
	}
	h := gtx.Dp(34)
	pad := gtx.Dp(3)
	maxW := gtx.Constraints.Max.X
	segW := 0
	for _, o := range options {
		segW = max(segW, gtx.Sp(8)*len(o)+gtx.Dp(28))
	}
	total := min(maxW, segW*len(options)+2*pad)
	size := image.Pt(total, h)
	track := t.P.SurfaceAlt
	if t.Dark {
		track = rgb(0x2e2e36)
	}
	FillRRect(gtx.Ops, image.Rectangle{Max: size}, gtx.Dp(RadiusButton+2), track)
	each := (total - 2*pad) / max(1, len(options))
	for i, o := range options {
		x := pad + i*each
		rect := image.Rect(x, pad, x+each, h-pad)
		func() {
			off := op.Offset(rect.Min).Push(gtx.Ops)
			defer off.Pop()
			gtx := gtx
			gtx.Constraints = layout.Exact(rect.Size())
			s.clicks[i].Layout(gtx, func(gtx C) D {
				sz := rect.Size()
				fg := t.P.TextMuted
				if i == selected {
					bg := t.P.Surface
					if t.Dark {
						bg = rgb(0x45454f)
					}
					if !t.Dark {
						FillRRect(gtx.Ops, image.Rectangle{Max: sz}.Add(image.Pt(0, 1)), gtx.Dp(RadiusButton), t.P.Shadow)
					}
					FillRRect(gtx.Ops, image.Rectangle{Max: sz}, gtx.Dp(RadiusButton), bg)
					fg = t.P.Text
				} else if s.clicks[i].Hovered() {
					fg = t.P.Text
				}
				l := OneLine(t.Text(TSmallMed, fg, o))
				l.Alignment = text.Middle
				layout.Center.Layout(gtx, l.Layout)
				Pointer(gtx, sz)
				return D{Size: sz}
			})
		}()
	}
	return D{Size: size}
}

// ---------------------------------------------------------------------------
// Small pieces
// ---------------------------------------------------------------------------

// Badge is a small rounded label, e.g. "Connected".
func (t *Theme) Badge(gtx C, txt string, fg, bg color.NRGBA) D {
	gtx.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 8, Right: 8, Top: 2, Bottom: 3}.Layout(gtx, OneLine(t.Text(TSmallMed, fg, txt)).Layout)
	call := macro.Stop()
	FillRRect(gtx.Ops, image.Rectangle{Max: dims.Size}, dims.Size.Y/2, bg)
	call.Add(gtx.Ops)
	return dims
}

func (t *Theme) Spinner(gtx C, size unit.Dp) D {
	px := gtx.Dp(size)
	gtx.Constraints = layout.Exact(image.Pt(px, px))
	l := material.Loader(t.Theme)
	l.Color = t.P.Accent
	return l.Layout(gtx)
}

// IconTile draws an icon inside a tinted rounded square.
func (t *Theme) IconTile(gtx C, ic *widget.Icon, c color.NRGBA, size unit.Dp) D {
	px := gtx.Dp(size)
	FillRRect(gtx.Ops, image.Rect(0, 0, px, px), px/4, WithAlpha(c, 0x24))
	isz := gtx.Dp(size * 0.55)
	off := op.Offset(image.Pt((px-isz)/2, (px-isz)/2)).Push(gtx.Ops)
	Icon(gtx, ic, size*0.55, c)
	off.Pop()
	return D{Size: image.Pt(px, px)}
}

// LetterTile is used when an app has no icon we can render.
func (t *Theme) LetterTile(gtx C, name string, size unit.Dp) D {
	px := gtx.Dp(size)
	h := 0
	for _, r := range name {
		h = h*31 + int(r)
	}
	c := t.P.Chart[(h&0x7fffffff)%7]
	FillRRect(gtx.Ops, image.Rect(0, 0, px, px), px/4, c)
	letter := "?"
	for _, r := range name {
		letter = strings.ToUpper(string(r))
		break
	}
	gtx.Constraints = layout.Exact(image.Pt(px, px))
	l := t.Text(TextStyle{unit.Sp(size * 0.45), font.SemiBold}, rgb(0xffffff), letter)
	l.Alignment = text.Middle
	layout.Center.Layout(gtx, l.Layout)
	return D{Size: image.Pt(px, px)}
}

// Empty renders a centred placeholder for pages with nothing to show.
func (t *Theme) Empty(gtx C, ic *widget.Icon, title, message string) D {
	return layout.Inset{Top: S8, Bottom: S8, Left: S6, Right: S6}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return t.IconTile(gtx, ic, t.P.TextMuted, 56) }),
			layout.Rigid(Spacer(0, 14)),
			layout.Rigid(func(gtx C) D {
				l := t.Text(TTitle, t.P.Text, title)
				l.Alignment = text.Middle
				return l.Layout(gtx)
			}),
			layout.Rigid(Spacer(0, 4)),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = 0
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(420))
				l := t.Muted(message)
				l.Alignment = text.Middle
				return l.Layout(gtx)
			}),
		)
	})
}

// Loading shows a spinner with a caption.
func (t *Theme) Loading(gtx C, caption string) D {
	return layout.Inset{Top: S8, Bottom: S8}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return t.Spinner(gtx, 26) }),
			layout.Rigid(Spacer(0, 12)),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = 0
				l := t.Muted(caption)
				l.Alignment = text.Middle
				return l.Layout(gtx)
			}),
		)
	})
}

// Throttle limits how often a continuous control (slider) applies changes.
type Throttle struct {
	last    time.Time
	pending bool
}

// Ready reports whether enough time passed since the last apply. When it
// returns false the caller should retry on the next frame; Pending tells
// whether a final apply is still owed.
func (th *Throttle) Ready(now time.Time, every time.Duration) bool {
	if now.Sub(th.last) >= every {
		th.last = now
		th.pending = false
		return true
	}
	th.pending = true
	return false
}

func (th *Throttle) Pending() bool { return th.pending }

// VCenter centres w vertically within the minimum height it is given while
// letting it size itself. (layout.W keeps Min.Y, which stretches labels.)
func VCenter(gtx C, w W) D {
	h := gtx.Constraints.Min.Y
	cg := gtx
	cg.Constraints.Min.Y = 0
	m := op.Record(gtx.Ops)
	d := w(cg)
	c := m.Stop()
	hh := max(h, d.Size.Y)
	off := op.Offset(image.Pt(0, (hh-d.Size.Y)/2)).Push(gtx.Ops)
	c.Add(gtx.Ops)
	off.Pop()
	return D{Size: image.Pt(max(d.Size.X, gtx.Constraints.Min.X), hh), Baseline: d.Baseline}
}

// ListSlice draws one row of a long, virtualised list so consecutive rows
// look like a single card: the first and last rows get rounded corners and
// rows are separated by hairlines.
func (t *Theme) ListSlice(gtx C, i, n int, w W) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	macro := op.Record(gtx.Ops)
	d := w(gtx)
	call := macro.Stop()
	size := image.Pt(gtx.Constraints.Max.X, d.Size.Y)
	r := gtx.Dp(RadiusCard)
	px := max(1, gtx.Dp(1))
	outer := clip.RRect{Rect: image.Rectangle{Max: size}}
	innerRect := image.Rect(px, 0, size.X-px, size.Y)
	if i == 0 {
		outer.NW, outer.NE = r, r
		innerRect.Min.Y = px
	}
	if i == n-1 {
		outer.SW, outer.SE = r, r
		innerRect.Max.Y = size.Y - px
	}
	inner := clip.RRect{Rect: innerRect, NW: max(0, outer.NW-px), NE: max(0, outer.NE-px), SW: max(0, outer.SW-px), SE: max(0, outer.SE-px)}
	paint.FillShape(gtx.Ops, t.P.Border, outer.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, t.P.Surface, inner.Op(gtx.Ops))
	cl := inner.Push(gtx.Ops)
	call.Add(gtx.Ops)
	cl.Pop()
	if i < n-1 {
		pad := gtx.Dp(S4)
		paint.FillShape(gtx.Ops, t.P.Divider, clip.Rect{Min: image.Pt(pad, size.Y-px), Max: image.Pt(size.X-pad, size.Y)}.Op())
	}
	return D{Size: size}
}
