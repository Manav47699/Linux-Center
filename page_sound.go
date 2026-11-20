package main

import (
	"fmt"
	"time"

	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type audioDevRow struct {
	d     sys.AudioDevice
	click widget.Clickable
}

type soundPage struct {
	a    *App
	list widget.List

	loaded, loading bool
	state           sys.AudioState
	out, in         widget.Float
	outT, inT       ui.Throttle
	outBusy, inBusy bool
	muteOut, muteIn widget.Clickable
	outputs, inputs []*audioDevRow

	events gToggle
	boost  gToggle
}

func newSoundPage(a *App) Page {
	return &soundPage{a: a,
		events: gToggle{schema: sys.SchemaSound, key: "event-sounds"},
		boost:  gToggle{schema: sys.SchemaSound, key: "allow-volume-above-100-percent"},
	}
}

func (p *soundPage) Title() string      { return "Sound" }
func (p *soundPage) Subtitle() string   { return "Volume, speakers and microphones" }
func (p *soundPage) Icon() *widget.Icon { return ui.IcSound }
func (p *soundPage) Keywords() string {
	return "audio volume speaker headphones microphone mic mute output input alert"
}

func (p *soundPage) Show() {
	p.a.loadSettings([]*gToggle{&p.events, &p.boost}, nil, nil)
	p.refresh()
}

func (p *soundPage) Tick() { p.refresh() }

func (p *soundPage) refresh() {
	if p.loading || p.out.Dragging() || p.in.Dragging() || p.outBusy || p.inBusy {
		return
	}
	p.loading = true
	Async(p.a, sys.ReadAudio, func(s sys.AudioState) {
		p.loading, p.loaded = false, true
		p.state = s
		if !p.out.Dragging() && !p.outT.Pending() {
			p.out.Value = float32(s.Volume / p.maxVol())
		}
		if !p.in.Dragging() && !p.inT.Pending() {
			p.in.Value = float32(s.MicVolume)
		}
		p.outputs = syncDevRows(p.outputs, s.Outputs)
		p.inputs = syncDevRows(p.inputs, s.Inputs)
	})
}

func syncDevRows(rows []*audioDevRow, devs []sys.AudioDevice) []*audioDevRow {
	old := map[string]*audioDevRow{}
	for _, r := range rows {
		old[r.d.ID] = r
	}
	out := make([]*audioDevRow, 0, len(devs))
	for _, d := range devs {
		r := old[d.ID]
		if r == nil {
			r = &audioDevRow{}
		}
		r.d = d
		out = append(out, r)
	}
	return out
}

func (p *soundPage) maxVol() float64 {
	if p.boost.ok && p.boost.b.Value {
		return 1.5
	}
	return 1
}

func (p *soundPage) apply(input bool) {
	busy, f := &p.outBusy, &p.out
	scale := p.maxVol()
	if input {
		busy, f, scale = &p.inBusy, &p.in, 1
	}
	if *busy {
		return
	}
	*busy = true
	v := float64(f.Value) * scale
	Async(p.a, func() error { return sys.SetVolume(input, v) }, func(err error) {
		*busy = false
		p.a.Error(err)
	})
}

func (p *soundPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Checking audio devices…") })
	}
	if !p.state.Available {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Empty(gtx, ui.IcVolumeOff, "No sound system found", "Linux Centre works with PipeWire (wpctl) and PulseAudio (pactl).")
		})
	}
	for _, x := range []struct {
		f     *widget.Float
		t     *ui.Throttle
		input bool
		busy  bool
	}{{&p.out, &p.outT, false, p.outBusy}, {&p.in, &p.inT, true, p.inBusy}} {
		if x.f.Update(gtx) && x.t.Ready(gtx.Now, 50*time.Millisecond) {
			p.apply(x.input)
		}
		if x.t.Pending() {
			if !x.f.Dragging() && !x.busy {
				x.t.Ready(gtx.Now, 0)
				p.apply(x.input)
			} else {
				gtx.Execute(invalidateSoon(gtx))
			}
		}
	}
	if p.muteOut.Clicked(gtx) {
		p.state.Muted = !p.state.Muted
		m := p.state.Muted
		a.Do("", func() error { return sys.SetMuted(false, m) }, nil)
	}
	if p.muteIn.Clicked(gtx) {
		p.state.MicMuted = !p.state.MicMuted
		m := p.state.MicMuted
		a.Do("", func() error { return sys.SetMuted(true, m) }, nil)
	}
	for _, r := range p.outputs {
		if r.click.Clicked(gtx) && !r.d.Default {
			id, name := r.d.ID, r.d.Name
			a.Do("Sound now plays through "+name, func() error { return sys.SetDefaultAudio(false, id) }, func(error) { p.refresh() })
		}
	}
	for _, r := range p.inputs {
		if r.click.Clicked(gtx) && !r.d.Default {
			id, name := r.d.ID, r.d.Name
			a.Do("Now using "+name, func() error { return sys.SetDefaultAudio(true, id) }, func(error) { p.refresh() })
		}
	}

	volRow := func(title string, f *widget.Float, scale float64, muted bool, mute *widget.Clickable, ic, icOff *widget.Icon) W {
		return func(gtx C) D {
			icon := ic
			if muted {
				icon = icOff
			}
			col := th.P.Accent
			if muted {
				col = th.P.TextFaint
			}
			return th.Row(gtx, ui.Row{
				Leading: func(gtx C) D { return th.IconButton(gtx, mute, icon, 34, th.P.Text) },
				Title:   title,
				Trailing: th.Value(func() string {
					if muted {
						return "Muted"
					}
					return fmt.Sprintf("%.0f%%", float64(f.Value)*scale*100)
				}()),
				Below: func(gtx C) D { return th.SliderColor(gtx, f, col) },
			})
		}
	}
	blocks := []W{
		func(gtx C) D { return th.Section(gtx, "Output") },
		func(gtx C) D {
			rows := []W{volRow("Volume", &p.out, p.maxVol(), p.state.Muted, &p.muteOut, ui.IcSound, ui.IcVolumeOff)}
			rows = append(rows, p.devRows(p.outputs, ui.IcSpeaker)...)
			return th.List(gtx, rows...)
		},
	}
	if len(p.inputs) > 0 {
		blocks = append(blocks,
			func(gtx C) D { return th.Section(gtx, "Input") },
			func(gtx C) D {
				rows := []W{volRow("Microphone", &p.in, 1, p.state.MicMuted, &p.muteIn, ui.IcMic, ui.IcMicOff)}
				rows = append(rows, p.devRows(p.inputs, ui.IcMic)...)
				return th.List(gtx, rows...)
			})
	}
	if p.events.ok || p.boost.ok {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Options") }, func(gtx C) D {
			return th.List(gtx,
				a.toggleRow(&p.events, ui.IcNotif, "Alert sounds", "Play a sound for notifications and errors"),
				a.toggleRow(&p.boost, ui.IcSpeed, "Over-amplification", "Allow volume above 100%. May distort sound"),
			)
		})
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

func (p *soundPage) devRows(rows []*audioDevRow, ic *widget.Icon) []W {
	th := p.a.th
	if len(rows) < 2 {
		return nil
	}
	out := make([]W, len(rows))
	for i, r := range rows {
		r := r
		out[i] = func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ic, Title: r.d.Name, Click: &r.click, Selected: r.d.Default,
				IconColor: map[bool]colorT{true: th.P.Accent, false: th.P.TextMuted}[r.d.Default],
				Trailing: func(gtx C) D {
					if r.d.Default {
						return ui.Icon(gtx, ui.IcCheck, 20, th.P.Accent)
					}
					return D{}
				}})
		}
	}
	return out
}
