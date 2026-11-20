package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type netRow struct {
	n     sys.WifiNetwork
	click widget.Clickable
}

type networkPage struct {
	a    *App
	list widget.List

	available bool
	loaded    bool
	loading   bool
	scanning  bool

	wifiOn     widget.Bool
	airplane   widget.Bool
	devices    []sys.NetDevice
	networks   []*netRow
	lastScan   time.Time
	ticks      int
	connecting string

	rescan, disconnect, forget widget.Clickable

	hotspotOn                 bool
	hotspotSSID, hotspotPass  widget.Editor
	hotspotStart, hotspotStop widget.Clickable
	hotspotBusy               bool
}

func newNetworkPage(a *App) Page {
	p := &networkPage{a: a}
	p.hotspotSSID.SingleLine = true
	p.hotspotPass.SingleLine = true
	host, _ := os.Hostname()
	if host == "" {
		host = "Linux"
	}
	p.hotspotSSID.SetText(host + " hotspot")
	return p
}

func (p *networkPage) Title() string      { return "Wi-Fi & network" }
func (p *networkPage) Subtitle() string   { return "Connect to networks and share your connection" }
func (p *networkPage) Icon() *widget.Icon { return ui.IcWifi }
func (p *networkPage) Keywords() string {
	return "wifi wireless internet ethernet ip address dns airplane hotspot tethering password connect"
}

func (p *networkPage) Show() {
	p.refresh(time.Since(p.lastScan) > 30*time.Second)
}

func (p *networkPage) Tick() {
	p.ticks++
	if p.ticks%5 == 0 {
		p.refresh(false)
	}
}

type netState struct {
	available      bool
	wifi, airplane bool
	devs           []sys.NetDevice
	nets           []sys.WifiNetwork
	hotspot        bool
	err            error
}

func (p *networkPage) refresh(rescan bool) {
	if p.loading {
		return
	}
	p.loading = true
	if rescan {
		p.scanning = true
	}
	Async(p.a, func() netState {
		var s netState
		s.available = sys.HasNetworkManager()
		if !s.available {
			return s
		}
		s.wifi = sys.WifiEnabled()
		s.airplane = sys.AirplaneMode()
		s.devs = sys.NetDevices()
		if s.wifi {
			s.nets, s.err = sys.WifiNetworks(rescan)
		}
		s.hotspot = sys.HotspotActive()
		return s
	}, func(s netState) {
		p.loading, p.loaded = false, true
		if rescan {
			p.scanning = false
			p.lastScan = time.Now()
		}
		p.available = s.available
		p.wifiOn.Value = s.wifi
		p.airplane.Value = s.airplane
		p.devices = s.devs
		p.hotspotOn = s.hotspot
		old := map[string]*netRow{}
		for _, r := range p.networks {
			old[r.n.SSID] = r
		}
		p.networks = p.networks[:0]
		for _, n := range s.nets {
			r := old[n.SSID]
			if r == nil {
				r = &netRow{}
			}
			r.n = n
			p.networks = append(p.networks, r)
		}
	})
}

func (p *networkPage) wifiDevice() *sys.NetDevice {
	for i := range p.devices {
		if p.devices[i].Type == "wifi" {
			return &p.devices[i]
		}
	}
	return nil
}

func (p *networkPage) connect(n sys.WifiNetwork) {
	if n.InUse {
		return
	}
	if !n.Secured() || n.Saved {
		p.doConnect(n, "")
		return
	}
	var pass widget.Editor
	pass.SingleLine = true
	pass.Submit = true
	pass.Mask = '•'
	var show widget.Bool
	d := &ui.Dialog{
		Title:       "Connect to " + n.SSID,
		Message:     "Enter the network password.",
		ConfirmText: "Connect",
	}
	focused := false
	d.Body = func(gtx C) D {
		th := p.a.th
		if !focused {
			gtx.Execute(keyFocus(&pass))
			focused = true
		}
		if show.Update(gtx) {
			if show.Value {
				pass.Mask = 0
			} else {
				pass.Mask = '•'
			}
		}
		for {
			ev, ok := pass.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok && pass.Len() > 0 {
				p.a.ov.Close(d)
				p.doConnect(n, pass.Text())
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return th.Field(gtx, &pass, "Password", ui.IcLock) }),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: ui.S3}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return th.Switch(gtx, &show) }),
						layout.Rigid(ui.Spacer(10, 0)),
						layout.Rigid(th.Muted("Show password").Layout),
					)
				})
			}),
		)
	}
	d.OnConfirm = func() bool {
		if pass.Len() == 0 {
			return false
		}
		p.doConnect(n, pass.Text())
		return true
	}
	p.a.Dialog(d)
}

func (p *networkPage) doConnect(n sys.WifiNetwork, pass string) {
	ssid := n.SSID
	p.connecting = ssid
	p.a.Do("Connected to "+ssid, func() error { return sys.ConnectWifi(ssid, n.Security, pass) }, func(error) {
		p.connecting = ""
		p.refresh(false)
	})
}

func (p *networkPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Looking for networks…") })
	}
	if !p.available {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Empty(gtx, ui.IcWifiOff, "NetworkManager isn't available",
				"Linux Centre manages connections through NetworkManager (nmcli), which this system doesn't use.")
		})
	}
	p.handle(gtx)

	var blocks []W
	blocks = append(blocks, func(gtx C) D {
		return layout.Inset{Top: ui.S4}.Layout(gtx, func(gtx C) D {
			return th.List(gtx,
				func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcWifi, Title: "Wi-Fi", Subtitle: p.wifiSubtitle(),
						Trailing: func(gtx C) D { return th.Switch(gtx, &p.wifiOn) }})
				},
				func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcAirplane, Title: "Airplane mode", Subtitle: "Turn off all wireless radios",
						Trailing: func(gtx C) D { return th.Switch(gtx, &p.airplane) }})
				},
			)
		})
	})

	if dev := p.wifiDevice(); dev != nil && dev.Connected() {
		d := *dev
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Connected network") }, func(gtx C) D {
			return th.List(gtx,
				func(gtx C) D {
					return th.Row(gtx, ui.Row{Leading: func(gtx C) D { return th.IconTile(gtx, ui.IcWifi4, th.P.Accent, 36) },
						Title: d.Connection, Subtitle: "Connected · " + d.Name,
						Trailing: func(gtx C) D {
							return layout.Flex{}.Layout(gtx,
								layout.Rigid(th.Button(&p.forget, "Forget", ui.Ghost).WithSmall().Layout),
								layout.Rigid(ui.Spacer(6, 0)),
								layout.Rigid(th.Button(&p.disconnect, "Disconnect", ui.Secondary).WithSmall().Layout),
							)
						}})
				},
				infoRow(th, "IP address", d.IPv4),
				infoRow(th, "Router", d.Gateway),
				infoRow(th, "DNS server", d.DNS),
				infoRow(th, "Hardware address", d.MAC),
			)
		})
	}

	if p.wifiOn.Value {
		blocks = append(blocks, func(gtx C) D {
			return th.SectionWith(gtx, "Available networks", func(gtx C) D {
				return th.Button(&p.rescan, "Scan", ui.Ghost).WithIcon(ui.IcRefresh).WithSmall().WithBusy(p.scanning).Layout(gtx)
			})
		})
		var visible []*netRow
		for _, r := range p.networks {
			if !r.n.InUse {
				visible = append(visible, r)
			}
		}
		if len(visible) == 0 {
			blocks = append(blocks, func(gtx C) D {
				return th.Card(gtx, func(gtx C) D {
					if p.scanning {
						return th.Loading(gtx, "Scanning…")
					}
					return th.Empty(gtx, ui.IcWifi, "No other networks found", "Move closer to a router or press Scan.")
				})
			})
		} else {
			blocks = append(blocks, func(gtx C) D {
				rows := make([]W, len(visible))
				for i, r := range visible {
					r := r
					rows[i] = func(gtx C) D { return p.networkRow(gtx, r) }
				}
				return th.List(gtx, rows...)
			})
		}
	}

	var wired []sys.NetDevice
	for _, d := range p.devices {
		if d.Type == "ethernet" {
			wired = append(wired, d)
		}
	}
	if len(wired) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Wired") }, func(gtx C) D {
			rows := make([]W, len(wired))
			for i, d := range wired {
				d := d
				rows[i] = func(gtx C) D {
					sub := "Cable unplugged"
					if d.Connected() {
						sub = joinNonEmpty(" · ", "Connected", d.IPv4)
					} else if d.State != "unavailable" {
						sub = strings.Title(d.State)
					}
					return th.Row(gtx, ui.Row{Icon: ui.IcEthernet, Title: "Ethernet (" + d.Name + ")", Subtitle: sub})
				}
			}
			return th.List(gtx, rows...)
		})
	}

	if p.wifiDevice() != nil {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Hotspot") }, p.hotspotCard)
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

func (p *networkPage) wifiSubtitle() string {
	if p.airplane.Value {
		return "Off while airplane mode is on"
	}
	if !p.wifiOn.Value {
		return "Off"
	}
	if d := p.wifiDevice(); d != nil && d.Connected() {
		return "Connected to " + d.Connection
	}
	return "Not connected"
}

func (p *networkPage) handle(gtx C) {
	a := p.a
	if p.wifiOn.Update(gtx) {
		on := p.wifiOn.Value
		a.Do("", func() error { return sys.SetWifiEnabled(on) }, func(error) {
			time.AfterFunc(1500*time.Millisecond, func() { a.Post(func() { p.refresh(on) }) })
		})
	}
	if p.airplane.Update(gtx) {
		on := p.airplane.Value
		a.Do("", func() error { return sys.SetAirplaneMode(on) }, func(error) { p.refresh(false) })
	}
	if p.rescan.Clicked(gtx) {
		p.refresh(true)
	}
	if dev := p.wifiDevice(); dev != nil {
		name, conn := dev.Name, dev.Connection
		if p.disconnect.Clicked(gtx) {
			a.Do("Disconnected", func() error { return sys.DisconnectDevice(name) }, func(error) { p.refresh(false) })
		}
		if p.forget.Clicked(gtx) {
			a.Confirm("Forget "+conn+"?", "You'll need the password to connect again.", "Forget", true, func() {
				a.Do("Network forgotten", func() error { return sys.ForgetWifi(conn) }, func(error) { p.refresh(false) })
			})
		}
	}
	for _, r := range p.networks {
		if r.click.Clicked(gtx) {
			p.connect(r.n)
		}
	}
	if p.hotspotStart.Clicked(gtx) && !p.hotspotBusy {
		ssid, pass := strings.TrimSpace(p.hotspotSSID.Text()), p.hotspotPass.Text()
		p.hotspotBusy = true
		a.Do("Hotspot started", func() error { return sys.StartHotspot(ssid, pass) }, func(error) {
			p.hotspotBusy = false
			p.refresh(false)
		})
	}
	if p.hotspotStop.Clicked(gtx) && !p.hotspotBusy {
		p.hotspotBusy = true
		a.Do("Hotspot stopped", sys.StopHotspot, func(error) {
			p.hotspotBusy = false
			p.refresh(false)
		})
	}
}

func signalIcon(s int) *widget.Icon {
	switch {
	case s >= 75:
		return ui.IcWifi4
	case s >= 50:
		return ui.IcWifi3
	case s >= 25:
		return ui.IcWifi2
	}
	return ui.IcWifi1
}

func (p *networkPage) networkRow(gtx C, r *netRow) D {
	th := p.a.th
	n := r.n
	var tags []string
	if n.Saved {
		tags = append(tags, "Saved")
	}
	if n.Secured() {
		tags = append(tags, "Secured")
	} else {
		tags = append(tags, "Open")
	}
	tags = append(tags, fmt.Sprintf("Signal %d%%", n.Signal))
	return th.Row(gtx, ui.Row{
		Icon: signalIcon(n.Signal), IconColor: th.P.Text,
		Title: n.SSID, Subtitle: strings.Join(tags, " · "), Click: &r.click,
		Trailing: func(gtx C) D {
			if p.connecting == n.SSID {
				return th.Spinner(gtx, 18)
			}
			if n.Secured() {
				return ui.Icon(gtx, ui.IcLock, 16, th.P.TextFaint)
			}
			return D{}
		},
	})
}

func (p *networkPage) hotspotCard(gtx C) D {
	th := p.a.th
	return th.Card(gtx, func(gtx C) D {
		return layout.UniformInset(ui.S4).Layout(gtx, func(gtx C) D {
			if p.hotspotOn {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return th.IconTile(gtx, ui.IcHotspot, th.P.Success, 36) }),
					layout.Rigid(ui.Spacer(12, 0)),
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(th.Title("Hotspot is on").Layout),
							layout.Rigid(th.Muted("Other devices can join "+strings.TrimSpace(p.hotspotSSID.Text())).Layout),
						)
					}),
					layout.Rigid(th.Button(&p.hotspotStop, "Stop", ui.Secondary).WithBusy(p.hotspotBusy).Layout),
				)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(th.Muted("Share this computer's internet connection over Wi-Fi. You'll be disconnected from your current Wi-Fi network while it's on.").Layout),
				layout.Rigid(ui.Spacer(0, 12)),
				layout.Rigid(func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx C) D { return th.Field(gtx, &p.hotspotSSID, "Network name", ui.IcHotspot) }),
						layout.Rigid(ui.Spacer(10, 0)),
						layout.Flexed(1, func(gtx C) D { return th.Field(gtx, &p.hotspotPass, "Password (8+ characters)", ui.IcLock) }),
						layout.Rigid(ui.Spacer(10, 0)),
						layout.Rigid(th.Button(&p.hotspotStart, "Start", ui.Primary).WithBusy(p.hotspotBusy).Layout),
					)
				}),
			)
		})
	})
}

func infoRow(th *ui.Theme, label, value string) W {
	if value == "" {
		return nil
	}
	return func(gtx C) D {
		return th.Row(gtx, ui.Row{Title: label, Trailing: th.Value(value)})
	}
}
