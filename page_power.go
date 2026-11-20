package main

import (
	"fmt"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type powerPage struct {
	a    *App
	list widget.List

	bat        sys.Battery
	loaded     bool
	profiles   []string
	profile    string
	profileSeg ui.Segmented
	governor   string
	governors  []string
	govSeg     ui.Segmented
	turbo      widget.Bool
	turboOK    bool
	limitSeg   ui.Segmented
	limitBusy  bool
	hibernate  bool
	busy       bool

	blank                 gChoice
	suspendBat, suspendAC gChoice
	showPct               gToggle

	lock, logout, sleep, hib, restart, off, firmware widget.Clickable
}

var limitValues = []int{60, 80, 90, 100}

func newPowerPage(a *App) Page {
	return &powerPage{a: a,
		blank: gChoice{schema: sys.SchemaSession, key: "idle-delay",
			values: []string{"60", "120", "300", "600", "900", "0"},
			labels: []string{"1 min", "2 min", "5 min", "10 min", "15 min", "Never"}},
		suspendBat: gChoice{schema: sys.SchemaPower, key: "sleep-inactive-battery-timeout",
			values: []string{"300", "900", "1800", "3600", "0"},
			labels: []string{"5 min", "15 min", "30 min", "1 hour", "Never"}},
		suspendAC: gChoice{schema: sys.SchemaPower, key: "sleep-inactive-ac-timeout",
			values: []string{"900", "1800", "3600", "7200", "0"},
			labels: []string{"15 min", "30 min", "1 hour", "2 hours", "Never"}},
		showPct: gToggle{schema: sys.SchemaInterface, key: "show-battery-percentage"},
	}
}

func (p *powerPage) Title() string      { return "Battery & power" }
func (p *powerPage) Subtitle() string   { return "Battery health, power modes and sleep" }
func (p *powerPage) Icon() *widget.Icon { return ui.IcBattery }
func (p *powerPage) Keywords() string {
	return "battery health charge limit power mode performance saver cpu governor turbo boost sleep suspend hibernate shutdown restart bios uefi screen off"
}

type powerState struct {
	bat        sys.Battery
	profile    string
	profiles   []string
	gov        string
	govs       []string
	turbo, tOK bool
	hib        bool
}

func (p *powerPage) Show() {
	p.a.loadSettings([]*gToggle{&p.showPct}, []*gChoice{&p.blank, &p.suspendBat, &p.suspendAC}, nil)
	p.refresh()
}

func (p *powerPage) Tick() { p.refresh() }

func (p *powerPage) refresh() {
	if p.busy {
		return
	}
	p.busy = true
	first := !p.loaded
	Async(p.a, func() powerState {
		s := powerState{bat: sys.ReadBattery()}
		if sys.HasPowerProfiles() {
			s.profile, s.profiles = sys.PowerProfiles()
		}
		s.gov, s.govs = sys.CPUGovernor()
		s.turbo, s.tOK = sys.Turbo()
		if first {
			s.hib = sys.CanHibernate()
		}
		return s
	}, func(s powerState) {
		p.busy = false
		p.loaded = true
		p.bat = s.bat
		p.profile, p.profiles = s.profile, s.profiles
		p.governor, p.governors = s.gov, s.govs
		p.turbo.Value, p.turboOK = s.turbo, s.tOK
		if first {
			p.hibernate = s.hib
		}
	})
}

func (p *powerPage) handle(gtx C) {
	a := p.a
	if i, ok := p.profileSeg.Update(gtx); ok && i < len(p.profiles) {
		pr := p.profiles[i]
		p.profile = pr
		a.Do("", func() error { return sys.SetPowerProfile(pr) }, nil)
	}
	if i, ok := p.govSeg.Update(gtx); ok && i < len(p.governors) {
		g := p.governors[i]
		a.Do("CPU governor set to "+g, func() error { return sys.SetCPUGovernor(g) }, func(error) { p.refresh() })
	}
	if p.turbo.Update(gtx) {
		on := p.turbo.Value
		a.Do("", func() error { return sys.SetTurbo(on) }, func(error) { p.refresh() })
	}
	if i, ok := p.limitSeg.Update(gtx); ok && !p.limitBusy {
		v := limitValues[i]
		b := p.bat
		p.limitBusy = true
		msg := fmt.Sprintf("Battery will stop charging at %d%%", v)
		if v == 100 {
			msg = "Charge limit removed"
		}
		a.Do(msg, func() error { return sys.SetChargeLimit(b, v) }, func(error) {
			p.limitBusy = false
			p.refresh()
		})
	}
	if p.lock.Clicked(gtx) {
		a.Do("", sys.LockScreen, nil)
	}
	if p.sleep.Clicked(gtx) {
		a.Do("", sys.Suspend, nil)
	}
	if p.hib.Clicked(gtx) {
		a.Confirm("Hibernate now?", "Your session is saved to disk and the computer turns off.", "Hibernate", false, func() { a.Do("", sys.Hibernate, nil) })
	}
	if p.logout.Clicked(gtx) {
		a.Confirm("Log out?", "All apps will be closed.", "Log out", true, func() { a.Do("", sys.LogOut, nil) })
	}
	if p.restart.Clicked(gtx) {
		a.Confirm("Restart now?", "Open apps will be closed. Unsaved work may be lost.", "Restart", false, func() { a.Do("", sys.Reboot, nil) })
	}
	if p.off.Clicked(gtx) {
		a.Confirm("Shut down now?", "Open apps will be closed. Unsaved work may be lost.", "Shut down", true, func() { a.Do("", sys.PowerOff, nil) })
	}
	if p.firmware.Clicked(gtx) {
		a.Confirm("Restart into firmware settings?", "The computer restarts straight into its BIOS/UEFI setup, where you can change boot order and hardware options.", "Restart", false, func() {
			a.Do("", sys.RebootToFirmware, nil)
		})
	}
}

func (p *powerPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	p.handle(gtx)
	var blocks []W
	if p.bat.Present {
		blocks = append(blocks, func(gtx C) D { return layout.Inset{Top: ui.S4}.Layout(gtx, p.batteryCard) })
		b := p.bat
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Battery health") }, func(gtx C) D {
			rows := []W{}
			if b.HealthPercent > 0 {
				rows = append(rows, func(gtx C) D {
					c := th.P.Success
					if b.HealthPercent < 80 {
						c = th.P.Warning
					}
					if b.HealthPercent < 60 {
						c = th.P.Danger
					}
					return th.Row(gtx, ui.Row{Icon: ui.IcShield, Title: "Maximum capacity",
						Subtitle: fmt.Sprintf("%.1f Wh of %.1f Wh when new", b.EnergyFullWh, b.EnergyDesignWh),
						Trailing: func(gtx C) D { return th.Badge(gtx, fmt.Sprintf("%d%%", b.HealthPercent), c, ui.WithAlpha(c, 0x22)) }})
				})
			}
			if b.Cycles > 0 {
				rows = append(rows, infoRow(th, "Charge cycles", itoa(b.Cycles)))
			}
			if b.PowerW > 0.1 {
				verb := "Power draw"
				if b.Status == "Charging" {
					verb = "Charging rate"
				}
				rows = append(rows, infoRow(th, verb, fmt.Sprintf("%.1f W", b.PowerW)))
			}
			rows = append(rows, infoRow(th, "Battery", joinNonEmpty(" ", b.Vendor, b.Model, b.Technology)))
			return th.List(gtx, rows...)
		})
		if b.ChargeLimit >= 0 {
			blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Charge limit") }, func(gtx C) D {
				sel := len(limitValues) - 1
				for i, v := range limitValues {
					if v == b.ChargeLimit {
						sel = i
					}
				}
				labels := []string{"60%", "80%", "90%", "Full"}
				return th.List(gtx, func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcBatteryChg, Title: "Stop charging at",
						Subtitle: "Keeping the battery below full when you're mostly plugged in slows down wear. Needs administrator permission.", Wrap: true,
						Below: func(gtx C) D {
							if p.limitBusy {
								return th.Spinner(gtx, 20)
							}
							return th.Segmented(gtx, &p.limitSeg, labels, sel)
						}})
				})
			})
		}
	}

	if len(p.profiles) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Power mode") }, func(gtx C) D {
			labels := make([]string, len(p.profiles))
			sel := -1
			for i, pr := range p.profiles {
				labels[i] = profileLabel(pr)
				if pr == p.profile {
					sel = i
				}
			}
			desc := map[string]string{
				"power-saver": "Reduces performance to make the battery last longer",
				"balanced":    "Good performance with sensible power use",
				"performance": "Maximum speed. Uses more power and runs warmer",
			}[p.profile]
			return th.List(gtx, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcSpeed, Title: "Mode", Subtitle: desc,
					Below: func(gtx C) D { return th.Segmented(gtx, &p.profileSeg, labels, sel) }})
			})
		})
	}

	var adv []W
	if len(p.governors) > 1 {
		adv = append(adv, func(gtx C) D {
			sel := -1
			for i, g := range p.governors {
				if g == p.governor {
					sel = i
				}
			}
			return th.Row(gtx, ui.Row{Icon: ui.IcCPU, Title: "CPU governor",
				Subtitle: "How the processor picks its speed. Resets on restart", Wrap: true,
				Below: func(gtx C) D { return th.Segmented(gtx, &p.govSeg, p.governors, sel) }})
		})
	}
	if p.turboOK {
		adv = append(adv, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcSpeed, Title: "Turbo boost",
				Subtitle: "Let the CPU run above its base clock. Turning it off lowers heat and fan noise",
				Wrap:     true, Trailing: func(gtx C) D { return th.Switch(gtx, &p.turbo) }})
		})
	}
	if len(adv) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Processor") }, func(gtx C) D { return th.List(gtx, adv...) })
	}

	sleepRows := []W{
		a.choiceRow(&p.blank, ui.IcDisplay, "Turn screen off after", "When you're not using the computer"),
	}
	if p.bat.Present {
		sleepRows = append(sleepRows, a.choiceRow(&p.suspendBat, ui.IcBattery50, "Sleep on battery after", ""))
	}
	sleepRows = append(sleepRows, a.choiceRow(&p.suspendAC, ui.IcPlug, "Sleep when plugged in after", ""))
	if p.bat.Present {
		sleepRows = append(sleepRows, a.toggleRow(&p.showPct, ui.IcBattery, "Show battery percentage", "In the top bar"))
	}
	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Screen & sleep") }, func(gtx C) D { return th.List(gtx, sleepRows...) })

	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Session") }, func(gtx C) D {
		btn := func(c *widget.Clickable, ic *widget.Icon, label string) W {
			return func(gtx C) D { return th.Button(c, label, ui.Secondary).WithIcon(ic).WithWide().Layout(gtx) }
		}
		cells := []W{btn(&p.lock, ui.IcLock, "Lock"), btn(&p.logout, ui.IcLogout, "Log out"), btn(&p.sleep, ui.IcSleep, "Sleep")}
		if p.hibernate {
			cells = append(cells, btn(&p.hib, ui.IcHistory, "Hibernate"))
		}
		cells = append(cells, btn(&p.restart, ui.IcRestart, "Restart"), btn(&p.off, ui.IcPower, "Shut down"), btn(&p.firmware, ui.IcFirmware, "BIOS / UEFI"))
		return grid(gtx, columnsFor(gtx, 160, 4), 10, cells)
	})
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

func (p *powerPage) batteryCard(gtx C) D {
	th := p.a.th
	b := p.bat
	c := th.P.Success
	switch {
	case b.Percent <= 15 && b.Status != "Charging":
		c = th.P.Danger
	case b.Percent <= 30 && b.Status != "Charging":
		c = th.P.Warning
	}
	return th.Card(gtx, func(gtx C) D {
		return layout.UniformInset(ui.S5).Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return th.Ring(gtx, float64(b.Percent)/100, c, 96, func(gtx C) D {
						l := th.Text(ui.TextStyle{Size: 22, Weight: font.SemiBold}, th.P.Text, fmt.Sprintf("%d%%", b.Percent))
						l.Alignment = text.Middle
						return l.Layout(gtx)
					})
				}),
				layout.Rigid(ui.Spacer(20, 0)),
				layout.Flexed(1, func(gtx C) D {
					src := "On battery"
					if b.OnAC {
						src = "Plugged in"
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(th.Text(ui.THeadline, th.P.Text, batteryStatus(b)).Layout),
						layout.Rigid(ui.Spacer(0, 2)),
						layout.Rigid(th.Muted(src).Layout),
						layout.Rigid(func(gtx C) D {
							if b.ChargeLimit > 0 && b.ChargeLimit < 100 {
								return layout.Inset{Top: ui.S2}.Layout(gtx, func(gtx C) D {
									return th.Badge(gtx, fmt.Sprintf("Charge limit %d%%", b.ChargeLimit), th.P.Accent, th.P.AccentSoft)
								})
							}
							return D{}
						}),
					)
				}),
			)
		})
	})
}
