// Package ui is Linux Centre's small widget kit on top of Gio. It keeps the
// visual language in one place: colours, type scale, spacing and the
// handful of controls every settings page is built from.
package ui

import (
	_ "embed"
	"image/color"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

type (
	C = layout.Context
	D = layout.Dimensions
	W = layout.Widget
)

//go:embed fonts/Inter-Regular.ttf
var interRegular []byte

//go:embed fonts/Inter-Medium.ttf
var interMedium []byte

//go:embed fonts/Inter-SemiBold.ttf
var interSemiBold []byte

//go:embed fonts/Inter-Bold.ttf
var interBold []byte

type Palette struct {
	Bg          color.NRGBA // window background behind content
	Sidebar     color.NRGBA
	Surface     color.NRGBA // cards
	SurfaceAlt  color.NRGBA // inset areas, inputs, tracks
	Hover       color.NRGBA // translucent overlay for hovered rows
	Pressed     color.NRGBA
	Border      color.NRGBA
	Divider     color.NRGBA
	Text        color.NRGBA
	TextMuted   color.NRGBA
	TextFaint   color.NRGBA
	Accent      color.NRGBA
	AccentHover color.NRGBA
	AccentSoft  color.NRGBA // tinted background for selected items
	OnAccent    color.NRGBA
	Success     color.NRGBA
	Warning     color.NRGBA
	Danger      color.NRGBA
	DangerSoft  color.NRGBA
	Scrim       color.NRGBA
	Shadow      color.NRGBA
	Chart       [8]color.NRGBA // categorical series
}

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xff}
}

func rgba(c uint32, a uint8) color.NRGBA {
	n := rgb(c)
	n.A = a
	return n
}

var lightPalette = Palette{
	Bg:          rgb(0xf6f6f8),
	Sidebar:     rgb(0xededf1),
	Surface:     rgb(0xffffff),
	SurfaceAlt:  rgb(0xf1f1f4),
	Hover:       rgba(0x14141f, 0x0b),
	Pressed:     rgba(0x14141f, 0x16),
	Border:      rgb(0xe2e2e8),
	Divider:     rgb(0xececf0),
	Text:        rgb(0x18181d),
	TextMuted:   rgb(0x5f5f6b),
	TextFaint:   rgb(0x9a9aa5),
	Accent:      rgb(0x3b6ef5),
	AccentHover: rgb(0x2f5ee0),
	AccentSoft:  rgba(0x3b6ef5, 0x1c),
	OnAccent:    rgb(0xffffff),
	Success:     rgb(0x1f9d5a),
	Warning:     rgb(0xc77d0a),
	Danger:      rgb(0xd93a3a),
	DangerSoft:  rgba(0xd93a3a, 0x16),
	Scrim:       rgba(0x0b0b10, 0x60),
	Shadow:      rgba(0x000000, 0x14),
	Chart: [8]color.NRGBA{rgb(0x3b6ef5), rgb(0x12a594), rgb(0xe5883c), rgb(0x8d5cf0),
		rgb(0xd9497a), rgb(0x5aa936), rgb(0x2f9fd8), rgb(0xa1a1ad)},
}

var darkPalette = Palette{
	Bg:          rgb(0x16161a),
	Sidebar:     rgb(0x1d1d22),
	Surface:     rgb(0x222228),
	SurfaceAlt:  rgb(0x2b2b32),
	Hover:       rgba(0xffffff, 0x0b),
	Pressed:     rgba(0xffffff, 0x14),
	Border:      rgb(0x2f2f37),
	Divider:     rgb(0x2b2b32),
	Text:        rgb(0xededf0),
	TextMuted:   rgb(0xa3a3ae),
	TextFaint:   rgb(0x6c6c78),
	Accent:      rgb(0x6b93ff),
	AccentHover: rgb(0x82a4ff),
	AccentSoft:  rgba(0x6b93ff, 0x22),
	OnAccent:    rgb(0x0e1220),
	Success:     rgb(0x3ccf7f),
	Warning:     rgb(0xf0a93b),
	Danger:      rgb(0xf06464),
	DangerSoft:  rgba(0xf06464, 0x1c),
	Scrim:       rgba(0x000000, 0x8c),
	Shadow:      rgba(0x000000, 0x40),
	Chart: [8]color.NRGBA{rgb(0x6b93ff), rgb(0x2cc4ae), rgb(0xf09d55), rgb(0xa47ff7),
		rgb(0xeb6a95), rgb(0x7cc451), rgb(0x52b6ea), rgb(0x8a8a96)},
}

type Theme struct {
	*material.Theme
	P    Palette
	Dark bool
}

var collection []font.FontFace

func loadFonts() []font.FontFace {
	if collection != nil {
		return collection
	}
	for _, b := range [][]byte{interRegular, interMedium, interSemiBold, interBold} {
		faces, err := opentype.ParseCollection(b)
		if err != nil {
			continue
		}
		for i := range faces {
			faces[i].Font.Typeface = "Inter"
		}
		collection = append(collection, faces...)
	}
	return collection
}

func NewTheme(dark bool) *Theme {
	mt := material.NewTheme()
	mt.Shaper = text.NewShaper(text.WithCollection(loadFonts()))
	mt.Face = "Inter"
	mt.TextSize = 14
	t := &Theme{Theme: mt}
	t.SetDark(dark)
	return t
}

func (t *Theme) SetDark(dark bool) {
	t.Dark = dark
	if dark {
		t.P = darkPalette
	} else {
		t.P = lightPalette
	}
	t.Palette = material.Palette{Fg: t.P.Text, Bg: t.P.Bg, ContrastBg: t.P.Accent, ContrastFg: t.P.OnAccent}
}

// ---------------------------------------------------------------------------
// Typography
// ---------------------------------------------------------------------------

type TextStyle struct {
	Size   unit.Sp
	Weight font.Weight
}

var (
	TDisplay  = TextStyle{26, font.SemiBold}
	THeadline = TextStyle{20, font.SemiBold}
	TTitle    = TextStyle{15, font.SemiBold}
	TBody     = TextStyle{14, font.Normal}
	TBodyMed  = TextStyle{14, font.Medium}
	TSmall    = TextStyle{12.5, font.Normal}
	TSmallMed = TextStyle{12.5, font.Medium}
	TCaption  = TextStyle{11.5, font.SemiBold}
	TStat     = TextStyle{28, font.SemiBold}
)

// Text builds a label in the given style and colour.
func (t *Theme) Text(s TextStyle, c color.NRGBA, txt string) material.LabelStyle {
	l := material.Label(t.Theme, s.Size, txt)
	l.Font = font.Font{Typeface: "Inter", Weight: s.Weight}
	l.Color = c
	l.LineHeightScale = 1.25
	return l
}

func (t *Theme) Title(txt string) material.LabelStyle { return t.Text(TTitle, t.P.Text, txt) }
func (t *Theme) Body(txt string) material.LabelStyle  { return t.Text(TBody, t.P.Text, txt) }
func (t *Theme) Muted(txt string) material.LabelStyle { return t.Text(TSmall, t.P.TextMuted, txt) }
func (t *Theme) Faint(txt string) material.LabelStyle { return t.Text(TSmall, t.P.TextFaint, txt) }

// OneLine limits a label to a single line with an ellipsis.
func OneLine(l material.LabelStyle) material.LabelStyle {
	l.MaxLines = 1
	return l
}

// ---------------------------------------------------------------------------
// Spacing scale (dp)
// ---------------------------------------------------------------------------

const (
	S1 unit.Dp = 4
	S2 unit.Dp = 8
	S3 unit.Dp = 12
	S4 unit.Dp = 16
	S5 unit.Dp = 20
	S6 unit.Dp = 24
	S8 unit.Dp = 32

	RadiusCard   unit.Dp = 12
	RadiusButton unit.Dp = 8
)

func Mix(a, b color.NRGBA, t float32) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t) }
	return color.NRGBA{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: l(a.A, b.A)}
}

func WithAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}
