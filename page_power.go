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
	care       widget.Bool
	behaviour  string
	behaviours []string
	behSeg     ui.Segmented
	hibernate  bool
	busy       bool

	epp      sys.EPP
	eppOK    bool
	eppSeg   ui.Segmented
	kbdMax   int
	kbd      widget.Float
	kbdDirty bool
	lid      sys.LidSettings
	lidOK    bool
	lidBusy  bool
	lidSegs  [4]ui.Segmented
	powerBtn gChoice
	sl       sleepUI

	blank                 gChoice
	suspendBat, suspendAC gChoice
	showPct               gToggle

	lock, logout, sleep, hib, restart, off, firmware widget.Clickable
}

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
		powerBtn: gChoice{schema: sys.SchemaPower, key: "power-button-action",
			values: []string{"suspend", "hibernate", "interactive", "nothing"},
			labels: []string{"Sleep", "Hibernate", "Ask", "Nothing"}},
	}
}

func (p *powerPage) Title() string      { return "Battery & power" }
func (p *powerPage) Subtitle() string   { return "Battery health, power modes and sleep" }
func (p *powerPage) Icon() *widget.Icon { return ui.IcBattery }
func (p *powerPage) Keywords() string {
	return "battery health charge limit conservation care power mode performance saver cpu governor energy preference epp turbo boost s2idle deep sleep drain wake swap zram keyboard backlight lid close power button sleep suspend hibernate shutdown restart bios uefi screen off"
}

type powerState struct {
	bat        sys.Battery
	profile    string
	profiles   []string
	gov        string
	govs       []string
	turbo, tOK bool
	hib        bool
	beh        string
	behs       []string
	epp        sys.EPP
	eppOK      bool
	kbdCur     int
	kbdMax     int
	lid        sys.LidSettings
	lidOK      bool
}

func (p *powerPage) Show() {
	p.a.loadSettings([]*gToggle{&p.showPct}, []*gChoice{&p.blank, &p.suspendBat, &p.suspendAC, &p.powerBtn}, nil)
	p.refresh()
	p.loadSleep()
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
		if s.bat.Dir != "" {
			s.beh, s.behs = sys.ChargeBehaviour(s.bat.Dir)
		}
		if sys.HasPowerProfiles() {
			s.profile, s.profiles = sys.PowerProfiles()
		}
		s.gov, s.govs = sys.CPUGovernor()
		s.turbo, s.tOK = sys.Turbo()
		s.epp, s.eppOK = sys.ReadEPP()
		s.kbdCur, s.kbdMax = sys.KbdBacklight()
		s.lid, s.lidOK = sys.ReadLidSettings()
		if first {
			s.hib = sys.CanHibernate()
		}
		return s
	}, func(s powerState) {
		p.busy = false
		p.loaded = true
		p.bat = s.bat
		if !p.limitBusy {
			p.care.Value = s.bat.Charge.CareOn()
		}
		p.behaviour, p.behaviours = s.beh, s.behs
		p.epp, p.eppOK = s.epp, s.eppOK
		p.kbdMax = s.kbdMax
		if s.kbdMax > 0 && !p.kbd.Dragging() && !p.kbdDirty {
			p.kbd.Value = float32(s.kbdCur) / float32(s.kbdMax)
		}
		if !p.lidBusy {
			p.lid, p.lidOK = s.lid, s.lidOK
		}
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
	p.handleSleep(gtx)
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
	if i, ok := p.limitSeg.Update(gtx); ok && !p.limitBusy && i < len(p.bat.Charge.Choices) {
		p.setLimit(p.bat.Charge.Choices[i])
	}
	if p.care.Update(gtx) && !p.limitBusy {
		v := 100
		if p.care.Value {
			v = 80 // any value below 100 switches care mode on
		}
		p.setLimit(v)
	}
	if i, ok := p.eppSeg.Update(gtx); ok && i < len(p.epp.Available) && !p.epp.Managed {
		v := p.epp.Available[i]
		p.epp.Current = v
		a.Do("", func() error { return sys.SetEPP(v) }, func(error) { p.refresh() })
	}
	if p.kbd.Update(gtx) {
		p.kbdDirty = true
	}
	if p.kbdDirty && !p.kbd.Dragging() {
		p.kbdDirty = false
		v := int(p.kbd.Value*float32(p.kbdMax) + 0.5)
		a.Do("", func() error { return sys.SetKbdBacklight(v) }, nil)
	}
	for i := range p.lidSegs {
		if j, ok := p.lidSegs[i].Update(gtx); ok && !p.lidBusy {
			opts := lidOptions(i, p.hibernate)
			if j >= len(opts) {
				continue
			}
			l := p.lid
			*lidField(&l, i) = opts[j]
			p.lid = l
			p.lidBusy = true
			a.Do("", func() error { return sys.SetLidSettings(l) }, func(error) {
				p.lidBusy = false
				p.refresh()
			})
		}
	}
	if i, ok := p.behSeg.Update(gtx); ok && i < len(p.behaviours) {
		v, dir := p.behaviours[i], p.bat.Dir
		p.behaviour = v
		a.Do("", func() error { return sys.SetChargeBehaviour(dir, v) }, func(error) { p.refresh() })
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

func (p *powerPage) setLimit(v int) {
	b := p.bat
	p.limitBusy = true
	msg := fmt.Sprintf("Battery will stop charging at %d%%", v)
	switch {
	case v >= 100:
		msg = "Charge limit removed"
	case b.Charge.Kind == sys.ChargeCareMode:
		msg = "Battery care mode is on"
	}
	p.a.Do(msg, func() error { return sys.SetChargeLimit(b.Dir, b.Charge, v) }, func(error) {
		p.limitBusy = false
		p.refresh()
	})
}

var eppLabels = map[string]string{
	"default":             "Firmware default",
	"performance":         "Performance",
	"balance_performance": "Balanced, faster",
	"balance_power":       "Balanced, cooler",
	"power":               "Power saving",
}

var lidActionLabels = map[string]string{
	"suspend": "Sleep", "hibernate": "Hibernate", "lock": "Lock", "poweroff": "Shut down", "ignore": "Nothing",
}

// lidOptions lists the choices for each lid/power-button row. "Do nothing"
// is never offered on battery: a laptop left running in a bag overheats.
func lidOptions(row int, hib bool) []string {
	var o []string
	switch row {
	case 0: // on battery
		o = []string{"suspend", "hibernate", "lock"}
	case 1: // plugged in
		o = []string{"suspend", "hibernate", "lock", "ignore"}
	case 2: // docked / external screen
		o = []string{"suspend", "lock", "ignore"}
	case 3: // power button
		o = []string{"poweroff", "suspend", "hibernate", "ignore"}
	}
	if !hib {
		out := o[:0:0]
		for _, v := range o {
			if v != "hibernate" {
				out = append(out, v)
			}
		}
		o = out
	}
	return o
}

func lidField(l *sys.LidSettings, row int) *string {
	return [...]*string{&l.Lid, &l.LidAC, &l.LidDocked, &l.PowerKey}[row]
}

func (p *powerPage) lidRows() []W {
	th := p.a.th
	if !p.lidOK {
		return nil
	}
	row := func(i int, ic *widget.Icon, title, sub string) W {
		return func(gtx C) D {
			opts := lidOptions(i, p.hibernate)
			cur := *lidField(&p.lid, i)
			labels := make([]string, len(opts))
			sel := -1
			for j, o := range opts {
				labels[j] = lidActionLabels[o]
				if o == cur {
					sel = j
				}
			}
			if sel < 0 && cur != "" {
				// A value set elsewhere that we don't offer: show it so the
				// row doesn't look unset.
				opts = append(opts, cur)
				labels = append(labels, lidActionLabels[cur])
				if labels[len(labels)-1] == "" {
					labels[len(labels)-1] = cur
				}
				sel = len(opts) - 1
			}
			return th.Row(gtx, ui.Row{Icon: ic, Title: title, Subtitle: sub, Wrap: sub != "",
				Below: func(gtx C) D {
					if p.lidBusy {
						return th.Spinner(gtx, 20)
					}
					return th.Segmented(gtx, &p.lidSegs[i], labels, sel)
				}})
		}
	}
	var rows []W
	if p.bat.Present {
		lidNote := ""
		if p.lid.LidOwner != "" {
			lidNote = "Your desktop is handling the lid right now (usually because a screen is connected), so it may decide instead."
		}
		rows = append(rows,
			row(0, ui.IcLaptop, "Closing the lid on battery", lidNote),
			row(1, ui.IcPlug, "Closing the lid when plugged in", ""),
			row(2, ui.IcDisplay, "Closing the lid with a screen connected", ""))
	}
	switch {
	case p.lid.PowerKeyOwner == "":
		rows = append(rows, row(3, ui.IcPower, "Pressing the power button", ""))
	case p.powerBtn.ok:
		rows = append(rows, p.a.choiceRow(&p.powerBtn, ui.IcPower, "Pressing the power button", ""))
	}
	return rows
}

var behaviourLabels = map[string]string{
	"auto":                 "Normal",
	"inhibit-charge":       "Pause charging",
	"inhibit-charge-awake": "Pause while awake",
	"force-discharge":      "Run on battery",
}

func (p *powerPage) chargeLimitRows() []W {
	th, b := p.a.th, p.bat
	cc := b.Charge
	var rows []W
	switch cc.Kind {
	case sys.ChargeThreshold:
		sel := len(cc.Choices) - 1
		labels := make([]string, len(cc.Choices))
		for i, v := range cc.Choices {
			labels[i] = fmt.Sprintf("%d%%", v)
			if v == 100 {
				labels[i] = "Full"
			}
			if v == cc.Limit {
				sel = i
			}
		}
		rows = append(rows, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcBatteryChg, Title: "Stop charging at",
				Subtitle: "Keeping the battery below full when you're mostly plugged in slows down wear. Needs administrator permission.", Wrap: true,
				Below: func(gtx C) D {
					if p.limitBusy {
						return th.Spinner(gtx, 20)
					}
					return th.Segmented(gtx, &p.limitSeg, labels, sel)
				}})
		})
	case sys.ChargeCareMode:
		sub := "Stops charging before full to slow down battery wear."
		if cc.CareLevel > 0 {
			sub = fmt.Sprintf("Stops charging at %d%% to slow down battery wear.", cc.CareLevel)
		}
		rows = append(rows, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcBatteryChg, Title: "Battery care mode", Subtitle: sub, Wrap: true,
				Trailing: func(gtx C) D {
					if p.limitBusy {
						return th.Spinner(gtx, 20)
					}
					return th.Switch(gtx, &p.care)
				}})
		})
	}
	if cc.Note != "" {
		rows = append(rows, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcInfo, Title: "Good to know", Subtitle: cc.Note, Wrap: true})
		})
	}
	if len(p.behaviours) > 1 {
		labels := make([]string, len(p.behaviours))
		sel := -1
		for i, v := range p.behaviours {
			labels[i] = behaviourLabels[v]
			if labels[i] == "" {
				labels[i] = v
			}
			if v == p.behaviour {
				sel = i
			}
		}
		rows = append(rows, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcPlug, Title: "While plugged in",
				Subtitle: "Pause charging or run from the battery without unplugging. Goes back to normal when you restart.", Wrap: true,
				Below: func(gtx C) D { return th.Segmented(gtx, &p.behSeg, labels, sel) }})
		})
	}
	return rows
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
		if rows := p.chargeLimitRows(); len(rows) > 0 {
			blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Charge limit") }, func(gtx C) D { return th.List(gtx, rows...) })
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
				Subtitle: "How the processor picks its speed", Wrap: true,
				Below: func(gtx C) D { return th.Segmented(gtx, &p.govSeg, p.governors, sel) }})
		})
	}
	if p.eppOK {
		adv = append(adv, func(gtx C) D {
			e := p.epp
			if e.Managed {
				label := eppLabels[e.Current]
				if label == "" {
					label = e.Current
				}
				return th.Row(gtx, ui.Row{Icon: ui.IcBalance, Title: "Energy preference",
					Subtitle: "Set automatically by " + e.ManagedBy, Wrap: true, Trailing: th.Value(label)})
			}
			labels := make([]string, len(e.Available))
			sel := -1
			for i, v := range e.Available {
				labels[i] = eppLabels[v]
				if labels[i] == "" {
					labels[i] = v
				}
				if v == e.Current {
					sel = i
				}
			}
			return th.Row(gtx, ui.Row{Icon: ui.IcBalance, Title: "Energy preference",
				Subtitle: "A hint to the processor about speed versus battery life", Wrap: true,
				Below: func(gtx C) D { return th.Segmented(gtx, &p.eppSeg, labels, sel) }})
		})
	}
	if p.turboOK {
		adv = append(adv, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcSpeed, Title: "Turbo boost",
				Subtitle: "Let the CPU run above its base clock. Turning it off lowers heat and fan noise",
				Wrap:     true, Trailing: func(gtx C) D { return th.Switch(gtx, &p.turbo) }})
		})
	}
	if len(adv) > 0 && (len(p.governors) > 1 || p.turboOK || (p.eppOK && !p.epp.Managed)) {
		adv = append(adv, p.cpuKeepRow())
	}
	if len(adv) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Processor") }, func(gtx C) D { return th.List(gtx, adv...) })
	}

	if p.kbdMax > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Keyboard backlight") }, func(gtx C) D {
			return th.List(gtx, func(gtx C) D {
				pct := int(p.kbd.Value*100 + 0.5)
				val := fmt.Sprintf("%d%%", pct)
				if pct == 0 {
					val = "Off"
				}
				return th.Row(gtx, ui.Row{Icon: ui.IcKeyboard, Title: "Brightness", Trailing: th.Value(val),
					Below: func(gtx C) D { return th.Slider(gtx, &p.kbd) }})
			})
		})
	}
	if rows := p.lidRows(); len(rows) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Lid & power button") }, func(gtx C) D { return th.List(gtx, rows...) })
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
	blocks = append(blocks, p.sleepBlocks()...)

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
							if b.Charge.Limit < 100 {
								label := fmt.Sprintf("Charge limit %d%%", b.Charge.Limit)
								if b.Charge.Limit == 0 {
									label = "Battery care on"
								}
								return layout.Inset{Top: ui.S2}.Layout(gtx, func(gtx C) D {
									return th.Badge(gtx, label, th.P.Accent, th.P.AccentSoft)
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
