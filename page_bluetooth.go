package main

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type btRow struct {
	d              sys.BTDevice
	action, remove widget.Clickable
	busy           bool
}

type bluetoothPage struct {
	a    *App
	list widget.List

	loaded, loading, available bool
	scanning                   bool
	adapter                    sys.BTAdapter
	power                      widget.Bool
	rows                       []*btRow
	scan                       widget.Clickable
	ticks                      int
}

func newBluetoothPage(a *App) Page { return &bluetoothPage{a: a} }

func (p *bluetoothPage) Title() string      { return "Bluetooth" }
func (p *bluetoothPage) Subtitle() string   { return "Pair headphones, speakers, mice and more" }
func (p *bluetoothPage) Icon() *widget.Icon { return ui.IcBluetooth }
func (p *bluetoothPage) Keywords() string {
	return "bluetooth pair headphones earbuds speaker mouse keyboard controller wireless"
}

func (p *bluetoothPage) Show() { p.refresh() }
func (p *bluetoothPage) Tick() {
	p.ticks++
	if p.ticks%4 == 0 || p.scanning && p.ticks%2 == 0 {
		p.refresh()
	}
}

type btState struct {
	available bool
	adapter   sys.BTAdapter
	devices   []sys.BTDevice
}

func (p *bluetoothPage) refresh() {
	if p.loading {
		return
	}
	p.loading = true
	Async(p.a, func() btState {
		s := btState{available: sys.HasBluetooth()}
		if s.available {
			s.adapter = sys.BluetoothAdapter()
			if s.adapter.Powered {
				s.devices = sys.BluetoothDevices()
			}
		}
		return s
	}, func(s btState) {
		p.loading, p.loaded = false, true
		p.available = s.available
		p.adapter = s.adapter
		p.power.Value = s.adapter.Powered
		old := map[string]*btRow{}
		for _, r := range p.rows {
			old[r.d.MAC] = r
		}
		p.rows = p.rows[:0]
		for _, d := range s.devices {
			r := old[d.MAC]
			if r == nil {
				r = &btRow{}
			}
			r.d = d
			p.rows = append(p.rows, r)
		}
	})
}

func (p *bluetoothPage) startScan() {
	if p.scanning {
		return
	}
	p.scanning = true
	p.a.Do("", func() error { return sys.BluetoothScan(12 * time.Second) }, func(error) {
		p.scanning = false
		p.refresh()
	})
}

func (p *bluetoothPage) handle(gtx C) {
	a := p.a
	if p.power.Update(gtx) {
		on := p.power.Value
		a.Do("", func() error { return sys.SetBluetoothPower(on) }, func(err error) {
			p.refresh()
			if err == nil && on {
				p.startScan()
			}
		})
	}
	if p.scan.Clicked(gtx) {
		p.startScan()
	}
	for _, r := range p.rows {
		r := r
		d := r.d
		if r.action.Clicked(gtx) && !r.busy {
			r.busy = true
			done := func(error) { r.busy = false; p.refresh() }
			switch {
			case d.Connected:
				a.Do("Disconnected "+d.Name, func() error { return sys.BluetoothDisconnect(d.MAC) }, done)
			case d.Paired:
				a.Do("Connected to "+d.Name, func() error { return sys.BluetoothConnect(d.MAC) }, done)
			default:
				a.Do("Paired with "+d.Name, func() error { return sys.BluetoothPair(d.MAC) }, done)
			}
		}
		if r.remove.Clicked(gtx) {
			a.Confirm("Forget "+d.Name+"?", "You'll need to pair it again to use it.", "Forget", true, func() {
				a.Do("Device removed", func() error { return sys.BluetoothRemove(d.MAC) }, func(error) { p.refresh() })
			})
		}
	}
}

func btIcon(d sys.BTDevice) *widget.Icon {
	switch {
	case strings.Contains(d.Icon, "headset"), strings.Contains(d.Icon, "headphone"):
		return ui.IcHeadset
	case strings.Contains(d.Icon, "audio"):
		return ui.IcSpeaker
	case strings.Contains(d.Icon, "mouse"):
		return ui.IcMouse
	case strings.Contains(d.Icon, "keyboard"):
		return ui.IcKeyboard
	case strings.Contains(d.Icon, "computer"):
		return ui.IcLaptop
	}
	return ui.IcBluetooth
}

func (p *bluetoothPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Checking Bluetooth…") })
	}
	if !p.available {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Empty(gtx, ui.IcBluetooth, "No Bluetooth adapter found",
				"This computer doesn't seem to have Bluetooth, or the Bluetooth service (bluez) isn't running.")
		})
	}
	p.handle(gtx)
	sub := "Off"
	if p.power.Value {
		sub = "Visible to nearby devices as “" + p.adapter.Name + "”"
	} else if p.adapter.Blocked {
		sub = "Blocked by airplane mode or a hardware switch"
	}
	blocks := []W{func(gtx C) D {
		return layout.Inset{Top: ui.S4}.Layout(gtx, func(gtx C) D {
			return th.List(gtx, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcBluetooth, Title: "Bluetooth", Subtitle: sub,
					Trailing: func(gtx C) D { return th.Switch(gtx, &p.power) }})
			})
		})
	}}
	if p.power.Value {
		var paired, nearby []*btRow
		for _, r := range p.rows {
			if r.d.Paired {
				paired = append(paired, r)
			} else {
				nearby = append(nearby, r)
			}
		}
		if len(paired) > 0 {
			blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "My devices") }, func(gtx C) D {
				return th.List(gtx, p.rowsFor(paired)...)
			})
		}
		blocks = append(blocks, func(gtx C) D {
			return th.SectionWith(gtx, "Nearby devices", func(gtx C) D {
				label := "Search"
				if p.scanning {
					label = "Searching"
				}
				return th.Button(&p.scan, label, ui.Ghost).WithIcon(ui.IcBTSearch).WithSmall().WithBusy(p.scanning).Layout(gtx)
			})
		})
		if len(nearby) == 0 {
			blocks = append(blocks, func(gtx C) D {
				return th.Card(gtx, func(gtx C) D {
					if p.scanning {
						return th.Loading(gtx, "Looking for devices… Make sure yours is in pairing mode.")
					}
					return th.Empty(gtx, ui.IcBTSearch, "No new devices", "Put your device in pairing mode, then press Search.")
				})
			})
		} else {
			blocks = append(blocks, func(gtx C) D { return th.List(gtx, p.rowsFor(nearby)...) })
		}
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

func (p *bluetoothPage) rowsFor(rows []*btRow) []W {
	th := p.a.th
	out := make([]W, len(rows))
	for i, r := range rows {
		r := r
		out[i] = func(gtx C) D {
			d := r.d
			sub := "Not connected"
			switch {
			case d.Connected:
				sub = "Connected"
			case !d.Paired:
				sub = "Ready to pair"
			}
			if d.Battery >= 0 {
				sub += fmt.Sprintf(" · Battery %d%%", d.Battery)
			}
			label, kind := "Connect", ui.Secondary
			switch {
			case d.Connected:
				label = "Disconnect"
			case !d.Paired:
				label, kind = "Pair", ui.Primary
			}
			col := th.P.TextMuted
			if d.Connected {
				col = th.P.Accent
			}
			return th.Row(gtx, ui.Row{
				Leading: func(gtx C) D { return th.IconTile(gtx, btIcon(d), col, 36) },
				Title:   d.Name, Subtitle: sub,
				Trailing: func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(th.Button(&r.action, label, kind).WithSmall().WithBusy(r.busy).Layout),
						layout.Rigid(func(gtx C) D {
							if !d.Paired {
								return D{}
							}
							return layout.Inset{Left: ui.S1}.Layout(gtx, func(gtx C) D {
								return th.IconButton(gtx, &r.remove, ui.IcDelete, 30, th.P.TextMuted)
							})
						}),
					)
				},
			})
		}
	}
	return out
}
