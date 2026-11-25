package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"syscall"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type quickTile struct {
	title  string
	icon   *widget.Icon
	on     bool
	ok     bool
	busy   bool
	state  string // overrides On/Off text
	click  widget.Clickable
	toggle func(on bool) error
	cycle  func() // for multi-state tiles (power profile)
}

type overviewPage struct {
	a    *App
	list widget.List

	info                sys.SystemInfo
	infoOK              bool
	cpu                 sys.CPUSampler
	toggleGen           int
	net                 sys.NetSampler
	cpuHist             history
	cpuNow              float64
	mem                 sys.MemInfo
	diskUsed, diskTotal uint64
	cpuTemp             float64
	battery             sys.Battery
	rx, tx              float64
	ticks               int
	sampling            bool

	wifi, bt, dark, dnd, airplane, night, awake, profile quickTile
	profiles                                             []string
	curProfile                                           string

	addMenu, dismissMenu                  widget.Clickable
	healthOpen                            widget.Clickable
	lockBtn, sleepBtn, restartBtn, offBtn widget.Clickable
}

func newOverviewPage(a *App) *overviewPage {
	p := &overviewPage{a: a}
	p.wifi = quickTile{title: "Wi-Fi", icon: ui.IcWifi, toggle: sys.SetWifiEnabled}
	p.bt = quickTile{title: "Bluetooth", icon: ui.IcBluetooth, toggle: sys.SetBluetoothPower}
	p.dark = quickTile{title: "Dark style", icon: ui.IcDark, toggle: sys.SetDarkMode}
	p.dnd = quickTile{title: "Do not disturb", icon: ui.IcNotifOff, toggle: func(on bool) error {
		return sys.GSetBool(sys.SchemaNotifications, "show-banners", !on)
	}}
	p.airplane = quickTile{title: "Airplane mode", icon: ui.IcAirplane, toggle: sys.SetAirplaneMode}
	p.night = quickTile{title: "Night light", icon: ui.IcNight, toggle: func(on bool) error {
		return sys.GSetBool(sys.SchemaNightLight, "night-light-enabled", on)
	}}
	p.awake = quickTile{title: "Keep awake", icon: ui.IcCoffee, toggle: sys.SetKeepAwake, ok: true}
	p.profile = quickTile{title: "Power mode", icon: ui.IcSpeed}
	p.profile.cycle = p.cycleProfile
	return p
}

func (p *overviewPage) Title() string { return "Overview" }
func (p *overviewPage) Subtitle() string {
	return "A quick look at your computer"
}
func (p *overviewPage) Icon() *widget.Icon { return ui.IcOverview }
func (p *overviewPage) Keywords() string {
	return "home dashboard summary quick settings cpu memory ram usage shutdown restart lock keep awake caffeine stay on"
}

func (p *overviewPage) Show() {
	if !p.infoOK {
		Async(p.a, sys.LoadSystemInfo, func(i sys.SystemInfo) { p.info, p.infoOK = i, true })
	}
	p.ticks = 0
	p.Tick()
}

type overviewSample struct {
	cpu       float64
	mem       sys.MemInfo
	used, tot uint64
	temp      float64
	bat       sys.Battery
	rx, tx    float64
	gen       int
	toggles   map[string][2]bool // ok, on
	profile   string
	profiles  []string
}

func (p *overviewPage) Tick() {
	if p.sampling {
		return
	}
	p.sampling = true
	withToggles := p.ticks%3 == 0
	p.ticks++
	gen := p.toggleGen
	Async(p.a, func() overviewSample {
		var s overviewSample
		s.cpu, _ = p.cpu.Sample()
		s.mem = sys.ReadMemInfo()
		var st syscall.Statfs_t
		if syscall.Statfs("/", &st) == nil {
			s.tot = st.Blocks * uint64(st.Bsize)
			s.used = (st.Blocks - st.Bfree) * uint64(st.Bsize)
		}
		for _, c := range sys.ReadSensors() {
			if c.Title == "Processor" && len(c.Temps) > 0 {
				s.temp = c.Temps[0].Celsius
				break
			}
		}
		s.bat = sys.ReadBattery()
		s.rx, s.tx = p.net.Sample()
		if withToggles {
			s.toggles = map[string][2]bool{}
			if sys.HasNetworkManager() {
				s.toggles["wifi"] = [2]bool{true, sys.WifiEnabled()}
				s.toggles["airplane"] = [2]bool{true, sys.AirplaneMode()}
			}
			if sys.HasBluetooth() {
				s.toggles["bt"] = [2]bool{true, sys.BluetoothAdapter().Powered}
			}
			s.toggles["dark"] = [2]bool{sys.CanSetDarkMode(), sys.DarkMode()}
			if sys.KeyExists(sys.SchemaNotifications, "show-banners") {
				s.toggles["dnd"] = [2]bool{true, !sys.GBool(sys.SchemaNotifications, "show-banners")}
			}
			if sys.KeyExists(sys.SchemaNightLight, "night-light-enabled") {
				s.toggles["night"] = [2]bool{true, sys.GBool(sys.SchemaNightLight, "night-light-enabled")}
			}
			if sys.HasPowerProfiles() {
				s.profile, s.profiles = sys.PowerProfiles()
			}
		}
		s.gen = gen
		return s
	}, func(s overviewSample) {
		p.sampling = false
		if s.gen != p.toggleGen {
			// A tile was clicked while this sample was being taken; its
			// toggle readings predate the change and would flip it back.
			s.toggles = nil
		}
		p.cpuNow = s.cpu
		p.cpuHist.push(s.cpu)
		p.mem = s.mem
		p.diskUsed, p.diskTotal = s.used, s.tot
		p.cpuTemp = s.temp
		p.battery = s.bat
		p.rx, p.tx = s.rx, s.tx
		if s.toggles != nil {
			set := func(t *quickTile, k string) {
				if t.busy {
					return
				}
				v := s.toggles[k]
				t.ok, t.on = v[0], v[1]
			}
			set(&p.wifi, "wifi")
			set(&p.bt, "bt")
			set(&p.dark, "dark")
			set(&p.dnd, "dnd")
			set(&p.airplane, "airplane")
			set(&p.night, "night")
			if !p.awake.busy {
				p.awake.on = sys.KeepAwake()
			}
			if !p.profile.busy {
				p.profiles = s.profiles
				p.curProfile = s.profile
				p.profile.ok = len(s.profiles) > 0
				p.profile.on = s.profile != "" && s.profile != "balanced"
				p.profile.state = profileLabel(s.profile)
			}
		}
	})
}

func profileLabel(p string) string {
	switch p {
	case "power-saver":
		return "Power saver"
	case "balanced":
		return "Balanced"
	case "performance":
		return "Performance"
	}
	return p
}

func (p *overviewPage) cycleProfile() {
	if len(p.profiles) == 0 {
		return
	}
	next := p.profiles[0]
	for i, pr := range p.profiles {
		if pr == p.curProfile {
			next = p.profiles[(i+1)%len(p.profiles)]
		}
	}
	p.profile.busy = true
	p.toggleGen++
	p.curProfile = next
	p.profile.state = profileLabel(next)
	p.profile.on = next != "balanced"
	p.a.Do("", func() error { return sys.SetPowerProfile(next) }, func(error) { p.profile.busy = false; p.toggleGen++ })
}

func (p *overviewPage) handleTile(gtx C, t *quickTile) {
	if !t.click.Clicked(gtx) || t.busy {
		return
	}
	if t.cycle != nil {
		t.cycle()
		return
	}
	t.on = !t.on
	t.busy = true
	p.toggleGen++
	on := t.on
	p.a.Do("", func() error { return t.toggle(on) }, func(err error) {
		t.busy = false
		p.toggleGen++
		if err != nil {
			t.on = !on
		}
		if t == &p.dark && err == nil {
			p.a.systemDark = on
			p.a.applyTheme()
		}
	})
}

func (p *overviewPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	tiles := []*quickTile{&p.wifi, &p.bt, &p.airplane, &p.dark, &p.night, &p.dnd, &p.awake, &p.profile}
	for _, t := range tiles {
		p.handleTile(gtx, t)
	}
	if p.addMenu.Clicked(gtx) {
		a.Do("Linux Centre is now in your app menu", func() error { return sys.Integrate(iconPNG) }, func(err error) {
			if err == nil {
				a.cfg.MenuPromptDone = true
				a.cfg.save()
			}
		})
	}
	if p.dismissMenu.Clicked(gtx) {
		a.cfg.MenuPromptDone = true
		a.cfg.save()
	}
	p.handlePower(gtx)

	var blocks []W
	if !a.cfg.MenuPromptDone && !sys.IsIntegrated() {
		blocks = append(blocks, p.menuBanner)
	}
	if hp := p.healthPage(); hp != nil && len(hp.Alerts()) > 0 {
		if p.healthOpen.Clicked(gtx) {
			a.Navigate(hp)
		}
		blocks = append(blocks, func(gtx C) D { return p.alertBanner(gtx, hp.Alerts()) })
	}
	blocks = append(blocks, p.hero, func(gtx C) D { return th.Section(gtx, "Right now") }, p.stats)
	var visible []*quickTile
	for _, t := range tiles {
		if t.ok {
			visible = append(visible, t)
		}
	}
	if len(visible) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Quick settings") }, func(gtx C) D {
			cells := make([]W, len(visible))
			for i, t := range visible {
				t := t
				cells[i] = func(gtx C) D { return p.tile(gtx, t) }
			}
			return grid(gtx, columnsFor(gtx, 190, 4), 10, cells)
		})
	}
	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Power") }, p.powerButtons)
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

func (p *overviewPage) menuBanner(gtx C) D {
	th := p.a.th
	return layout.Inset{Top: ui.S3, Bottom: ui.S2}.Layout(gtx, func(gtx C) D {
		return th.Card(gtx, func(gtx C) D {
			return layout.UniformInset(ui.S4).Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return th.IconTile(gtx, ui.IcApps, th.P.Accent, 40) }),
					layout.Rigid(ui.Spacer(14, 0)),
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(th.Title("Add Linux Centre to your app menu?").Layout),
							layout.Rigid(th.Muted("Open it from your launcher like any other app. Nothing is installed system-wide.").Layout),
						)
					}),
					layout.Rigid(ui.Spacer(12, 0)),
					layout.Rigid(th.Button(&p.dismissMenu, "Not now", ui.Ghost).Layout),
					layout.Rigid(ui.Spacer(8, 0)),
					layout.Rigid(th.Button(&p.addMenu, "Add to menu", ui.Primary).Layout),
				)
			})
		})
	})
}

func (p *overviewPage) healthPage() *healthPage {
	for _, pg := range p.a.pages {
		if hp, ok := pg.(*healthPage); ok {
			return hp
		}
	}
	return nil
}

func (p *overviewPage) alertBanner(gtx C, alerts []string) D {
	th := p.a.th
	sub := ""
	if len(alerts) > 1 {
		sub = strings.Join(alerts[1:], ". ")
	}
	return layout.Inset{Top: ui.S3, Bottom: ui.S2}.Layout(gtx, func(gtx C) D {
		return th.Card(gtx, func(gtx C) D {
			return layout.UniformInset(ui.S4).Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return th.IconTile(gtx, ui.IcWarning, th.P.Warning, 40) }),
					layout.Rigid(ui.Spacer(14, 0)),
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(th.Title(alerts[0]).Layout),
							layout.Rigid(func(gtx C) D {
								if sub == "" {
									return D{}
								}
								return th.Muted(sub).Layout(gtx)
							}),
						)
					}),
					layout.Rigid(ui.Spacer(12, 0)),
					layout.Rigid(th.Button(&p.healthOpen, "See details", ui.Secondary).Layout),
				)
			})
		})
	})
}

func (p *overviewPage) hero(gtx C) D {
	th := p.a.th
	i := p.info
	return layout.Inset{Top: ui.S4}.Layout(gtx, func(gtx C) D {
		return th.Card(gtx, func(gtx C) D {
			return layout.UniformInset(ui.S5).Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						ic := ui.IcComputer
						if i.IsLaptop {
							ic = ui.IcLaptop
						}
						return th.IconTile(gtx, ic, th.P.Accent, 56)
					}),
					layout.Rigid(ui.Spacer(16, 0)),
					layout.Flexed(1, func(gtx C) D {
						name := i.Hostname
						if name == "" {
							name = "This computer"
						}
						model := strings.TrimSpace(i.Vendor + " " + i.Model)
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(ui.OneLine(th.Text(ui.THeadline, th.P.Text, name)).Layout),
							layout.Rigid(func(gtx C) D {
								if model == "" {
									return D{}
								}
								return ui.OneLine(th.Text(ui.TBody, th.P.TextMuted, model)).Layout(gtx)
							}),
							layout.Rigid(ui.OneLine(th.Faint(joinNonEmpty(" · ", i.OS, i.Desktop, i.CPU))).Layout),
						)
					}),
					layout.Rigid(func(gtx C) D {
						if i.BootTime.IsZero() {
							return D{}
						}
						return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
							layout.Rigid(th.Faint("Up for").Layout),
							layout.Rigid(th.Text(ui.TTitle, th.P.Text, sys.HumanDuration(time.Since(i.BootTime))).Layout),
						)
					}),
				)
			})
		})
	})
}

func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, s := range parts {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, sep)
}

func (p *overviewPage) stats(gtx C) D {
	th := p.a.th
	var cells []W
	cells = append(cells, func(gtx C) D {
		return p.a.statCard(gtx, "Processor", fmt.Sprintf("%.0f%%", p.cpuNow*100),
			fmt.Sprintf("%d threads", p.info.Cores), p.cpuNow, th.P.Chart[0], p.cpuHist.vals)
	})
	memFrac := 0.0
	if p.mem.Total > 0 {
		memFrac = float64(p.mem.Used()) / float64(p.mem.Total)
	}
	cells = append(cells, func(gtx C) D {
		return p.a.statCard(gtx, "Memory", sys.HumanBytes(p.mem.Used()),
			"of "+sys.HumanBytes(p.mem.Total), memFrac, usageColor(th, memFrac), nil)
	})
	diskFrac := 0.0
	if p.diskTotal > 0 {
		diskFrac = float64(p.diskUsed) / float64(p.diskTotal)
	}
	cells = append(cells, func(gtx C) D {
		return p.a.statCard(gtx, "Storage", sys.HumanBytes(p.diskTotal-p.diskUsed)+" free",
			sys.HumanBytes(p.diskUsed)+" of "+sys.HumanBytes(p.diskTotal)+" used", diskFrac, usageColor(th, diskFrac), nil)
	})
	if p.battery.Present {
		b := p.battery
		detail := batteryStatus(b)
		cells = append(cells, func(gtx C) D {
			c := th.P.Success
			if b.Percent <= 20 && b.Status != "Charging" {
				c = th.P.Danger
			}
			return p.a.statCard(gtx, "Battery", fmt.Sprintf("%d%%", b.Percent), detail, float64(b.Percent)/100, c, nil)
		})
	} else if p.cpuTemp > 0 {
		cells = append(cells, func(gtx C) D {
			return p.a.statCard(gtx, "CPU temperature", fmt.Sprintf("%.0f °C", p.cpuTemp), "Processor package",
				p.cpuTemp/100, tempColor(th, p.cpuTemp), nil)
		})
	}
	cols := columnsFor(gtx, 180, 4)
	d := grid(gtx, cols, 12, cells)
	// Secondary line: temperature + network throughput.
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return d }),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: ui.S3}.Layout(gtx, func(gtx C) D {
				return th.Card(gtx, func(gtx C) D {
					return layout.Inset{Left: ui.S4, Right: ui.S4, Top: ui.S3, Bottom: ui.S3}.Layout(gtx, func(gtx C) D {
						var items []layout.FlexChild
						add := func(ic *widget.Icon, c color.NRGBA, label, value string) {
							items = append(items, layout.Flexed(1, func(gtx C) D {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx C) D { return ui.Icon(gtx, ic, 18, c) }),
									layout.Rigid(ui.Spacer(8, 0)),
									layout.Rigid(th.Muted(label).Layout),
									layout.Rigid(ui.Spacer(6, 0)),
									layout.Rigid(th.Text(ui.TSmallMed, th.P.Text, value).Layout),
								)
							}))
						}
						if p.cpuTemp > 0 {
							add(ui.IcThermo, tempColor(th, p.cpuTemp), "CPU", fmt.Sprintf("%.0f °C", p.cpuTemp))
						}
						add(ui.IcArrowDown, th.P.Chart[1], "Download", sys.HumanRate(p.rx))
						add(ui.IcArrowUp, th.P.Chart[2], "Upload", sys.HumanRate(p.tx))
						if p.mem.SwapTotal > 0 {
							add(ui.IcCPU, th.P.Chart[3], "Swap", sys.HumanBytes(p.mem.SwapTotal-p.mem.SwapFree))
						}
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx, items...)
					})
				})
			})
		}),
	)
}

func batteryStatus(b sys.Battery) string {
	switch b.Status {
	case "Charging":
		if b.TimeLeft > 0 {
			return "Charging · full in " + sys.HumanDuration(b.TimeLeft)
		}
		return "Charging"
	case "Discharging":
		if b.TimeLeft > 0 {
			return sys.HumanDuration(b.TimeLeft) + " remaining"
		}
		return "On battery"
	case "Full":
		return "Fully charged"
	case "Not charging":
		return "Plugged in, not charging"
	}
	return b.Status
}

func (p *overviewPage) tile(gtx C, t *quickTile) D {
	th := p.a.th
	return t.click.Layout(gtx, func(gtx C) D {
		h := gtx.Dp(64)
		sz := image.Pt(gtx.Constraints.Max.X, h)
		r := gtx.Dp(14)
		bg, fg, sub := th.P.Surface, th.P.Text, th.P.TextMuted
		icBg, icFg := th.P.SurfaceAlt, th.P.TextMuted
		if t.on {
			bg, fg, sub = th.P.Accent, th.P.OnAccent, ui.WithAlpha(th.P.OnAccent, 0xcc)
			icBg, icFg = ui.WithAlpha(th.P.OnAccent, 0x2a), th.P.OnAccent
		}
		if t.click.Hovered() {
			if t.on {
				bg = th.P.AccentHover
			} else {
				bg = ui.Mix(th.P.Surface, th.P.Text, 0.04)
			}
		}
		if t.on {
			ui.FillRRect(gtx.Ops, image.Rectangle{Max: sz}, r, bg)
		} else {
			ui.BorderRRect(gtx, image.Rectangle{Max: sz}, r, bg, th.P.Border)
		}
		gtx.Constraints = layout.Exact(sz)
		layout.Inset{Left: ui.S3, Right: ui.S3}.Layout(gtx, func(gtx C) D {
			return ui.VCenter(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						px := gtx.Dp(38)
						ui.FillCircle(gtx.Ops, image.Pt(px/2, px/2), px/2, icBg)
						gtx.Constraints = layout.Exact(image.Pt(px, px))
						return layout.Center.Layout(gtx, func(gtx C) D { return ui.Icon(gtx, t.icon, 20, icFg) })
					}),
					layout.Rigid(ui.Spacer(10, 0)),
					layout.Flexed(1, func(gtx C) D {
						state := t.state
						if state == "" {
							state = map[bool]string{true: "On", false: "Off"}[t.on]
							if t == &p.awake && t.on {
								state = "While this app is open"
							}
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(ui.OneLine(th.Text(ui.TBodyMed, fg, t.title)).Layout),
							layout.Rigid(ui.OneLine(th.Text(ui.TSmall, sub, state)).Layout),
						)
					}),
				)
			})
		})
		ui.Pointer(gtx, sz)
		return D{Size: sz}
	})
}

func (p *overviewPage) handlePower(gtx C) {
	a := p.a
	if p.lockBtn.Clicked(gtx) {
		a.Do("", sys.LockScreen, nil)
	}
	if p.sleepBtn.Clicked(gtx) {
		a.Do("", sys.Suspend, nil)
	}
	if p.restartBtn.Clicked(gtx) {
		a.Confirm("Restart now?", "Open apps will be closed. Unsaved work may be lost.", "Restart", false, func() {
			a.Do("", sys.Reboot, nil)
		})
	}
	if p.offBtn.Clicked(gtx) {
		a.Confirm("Shut down now?", "Open apps will be closed. Unsaved work may be lost.", "Shut down", true, func() {
			a.Do("", sys.PowerOff, nil)
		})
	}
}

func (p *overviewPage) powerButtons(gtx C) D {
	th := p.a.th
	btn := func(c *widget.Clickable, ic *widget.Icon, label string, kind ui.ButtonKind) W {
		return func(gtx C) D { return th.Button(c, label, kind).WithIcon(ic).WithWide().Layout(gtx) }
	}
	return grid(gtx, columnsFor(gtx, 150, 4), 10, []W{
		btn(&p.lockBtn, ui.IcLock, "Lock", ui.Secondary),
		btn(&p.sleepBtn, ui.IcSleep, "Sleep", ui.Secondary),
		btn(&p.restartBtn, ui.IcRestart, "Restart", ui.Secondary),
		btn(&p.offBtn, ui.IcPower, "Shut down", ui.Secondary),
	})
}

var _ = unit.Dp(0)
