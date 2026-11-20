package ui

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

// Dialog is a modal confirmation or input sheet.
type Dialog struct {
	Title       string
	Message     string
	Body        W // optional custom content below the message
	ConfirmText string
	CancelText  string // empty = "Cancel"; "-" hides the button
	Danger      bool
	Width       unit.Dp
	// OnConfirm runs on the UI goroutine. Returning false keeps the
	// dialog open (e.g. to show a validation error).
	OnConfirm func() bool
	OnCancel  func()

	confirm, cancel widget.Clickable
	scrimTag        int
}

type toast struct {
	msg   string
	err   bool
	until time.Time
}

// Overlay owns the dialog stack and transient notifications.
type Overlay struct {
	dialogs []*Dialog
	toast   *toast
}

func (o *Overlay) Show(d *Dialog) { o.dialogs = append(o.dialogs, d) }

func (o *Overlay) Close(d *Dialog) {
	for i, x := range o.dialogs {
		if x == d {
			o.dialogs = append(o.dialogs[:i], o.dialogs[i+1:]...)
			return
		}
	}
}

func (o *Overlay) Active() bool { return len(o.dialogs) > 0 }

func (o *Overlay) Toast(msg string, isErr bool) {
	d := 3500 * time.Millisecond
	if isErr {
		d = 6 * time.Second
	}
	o.toast = &toast{msg: msg, err: isErr, until: time.Now().Add(d)}
}

func (o *Overlay) Layout(gtx C, t *Theme) D {
	size := gtx.Constraints.Max
	if len(o.dialogs) > 0 {
		d := o.dialogs[len(o.dialogs)-1]
		o.layoutDialog(gtx, t, d, size)
	}
	if o.toast != nil {
		if gtx.Now.After(o.toast.until) {
			o.toast = nil
		} else {
			gtx.Execute(op.InvalidateCmd{At: o.toast.until})
			o.layoutToast(gtx, t, size)
		}
	}
	return D{Size: size}
}

func (o *Overlay) layoutDialog(gtx C, t *Theme, d *Dialog, size image.Point) {
	// Scrim swallows all pointer input behind the dialog.
	paint.FillShape(gtx.Ops, t.P.Scrim, clip.Rect{Max: size}.Op())
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &d.scrimTag)
	pointer.CursorDefault.Add(gtx.Ops)
	area.Pop()
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.scrimTag, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1e6, Max: 1e6}})
		if !ok {
			break
		}
		_ = ev
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameReturn}, key.Filter{Name: key.NameEnter})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			switch ke.Name {
			case key.NameEscape:
				if d.CancelText != "-" || d.ConfirmText == "" {
					o.cancel(d)
					return
				}
			case key.NameReturn, key.NameEnter:
				if d.ConfirmText != "" {
					o.confirm(d)
					return
				}
			}
		}
	}
	if d.confirm.Clicked(gtx) {
		o.confirm(d)
		return
	}
	if d.cancel.Clicked(gtx) {
		o.cancel(d)
		return
	}
	width := d.Width
	if width == 0 {
		width = 420
	}
	w := min(gtx.Dp(width), size.X-gtx.Dp(32))
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, size.Y-gtx.Dp(64))}
	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(S6).Layout(cgtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(t.Text(THeadline, t.P.Text, d.Title).Layout),
			layout.Rigid(func(gtx C) D {
				if d.Message == "" {
					return D{}
				}
				return layout.Inset{Top: S2}.Layout(gtx, t.Text(TBody, t.P.TextMuted, d.Message).Layout)
			}),
			layout.Rigid(func(gtx C) D {
				if d.Body == nil {
					return D{}
				}
				return layout.Inset{Top: S4}.Layout(gtx, d.Body)
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: S6}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Spacing: layout.SpaceStart}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							if d.CancelText == "-" {
								return D{}
							}
							txt := d.CancelText
							if txt == "" {
								txt = "Cancel"
							}
							if d.ConfirmText == "" {
								return t.Button(&d.cancel, txt, Primary).Layout(gtx)
							}
							return t.Button(&d.cancel, txt, Secondary).Layout(gtx)
						}),
						layout.Rigid(func(gtx C) D {
							if d.ConfirmText == "" {
								return D{}
							}
							kind := Primary
							if d.Danger {
								kind = Danger
							}
							return layout.Inset{Left: S2}.Layout(gtx, t.Button(&d.confirm, d.ConfirmText, kind).Layout)
						}),
					)
				})
			}),
		)
	})
	call := macro.Stop()
	pos := image.Pt((size.X-dims.Size.X)/2, max((size.Y-dims.Size.Y)/2-gtx.Dp(20), gtx.Dp(32)))
	off := op.Offset(pos).Push(gtx.Ops)
	r := gtx.Dp(16)
	rect := image.Rectangle{Max: dims.Size}
	FillRRect(gtx.Ops, rect.Add(image.Pt(0, gtx.Dp(6))).Inset(-gtx.Dp(2)), r+gtx.Dp(2), WithAlpha(t.P.Shadow, 0x30))
	BorderRRect(gtx, rect, r, t.P.Surface, t.P.Border)
	// Clicks inside the sheet must not reach the scrim handler.
	inner := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, d)
	inner.Pop()
	call.Add(gtx.Ops)
	off.Pop()
}

func (o *Overlay) confirm(d *Dialog) {
	if d.OnConfirm == nil || d.OnConfirm() {
		o.Close(d)
	}
}

func (o *Overlay) cancel(d *Dialog) {
	o.Close(d)
	if d.OnCancel != nil {
		d.OnCancel()
	}
}

func (o *Overlay) layoutToast(gtx C, t *Theme, size image.Point) {
	tt := o.toast
	maxW := min(size.X-gtx.Dp(48), gtx.Dp(560))
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(maxW, size.Y)}
	bg := rgb(0x23232a)
	fg := rgb(0xf2f2f5)
	if t.Dark {
		bg = rgb(0x3a3a44)
	}
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Left: S4, Right: S5, Top: S3, Bottom: S3}.Layout(cgtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				ic, c := IcCheckCircle, rgb(0x4ad48a)
				if tt.err {
					ic, c = IcError, rgb(0xff7a7a)
				}
				return layout.Inset{Right: S3}.Layout(gtx, func(gtx C) D { return Icon(gtx, ic, 18, c) })
			}),
			layout.Flexed(1, t.Text(TBodyMed, fg, tt.msg).Layout),
		)
	})
	call := macro.Stop()
	pos := image.Pt((size.X-dims.Size.X)/2, size.Y-dims.Size.Y-gtx.Dp(28))
	off := op.Offset(pos).Push(gtx.Ops)
	FillRRect(gtx.Ops, image.Rectangle{Max: dims.Size}.Add(image.Pt(0, gtx.Dp(3))), gtx.Dp(12), WithAlpha(rgb(0), 0x30))
	FillRRect(gtx.Ops, image.Rectangle{Max: dims.Size}, gtx.Dp(12), bg)
	call.Add(gtx.Ops)
	off.Pop()
}
