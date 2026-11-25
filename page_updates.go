package main

import (
	"errors"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type updatesPage struct {
	a    *App
	list widget.List

	checked    bool
	checking   bool
	installing bool
	updates    []sys.PackageUpdate
	checkedAt  time.Time
	err        error
	log        []string
	reboot     bool
	showAll    bool

	check, install, restart, more, firmware widget.Clickable
	rp                                      restoreUI
}

func newUpdatesPage(a *App) Page { return &updatesPage{a: a} }

func (p *updatesPage) Title() string      { return "Updates" }
func (p *updatesPage) Subtitle() string   { return "Keep your system and apps up to date" }
func (p *updatesPage) Icon() *widget.Icon { return ui.IcUpdates }
func (p *updatesPage) Keywords() string {
	return "update upgrade software packages security apt dnf pacman zypper xbps flatpak snap patch firmware bios fwupd restore point snapshot timeshift snapper backup rollback"
}

func (p *updatesPage) Show() {
	if !p.rp.detected {
		p.detectSnapshots()
	}
	if !p.checked && !p.checking {
		p.load(false)
	}
}

func (p *updatesPage) Tick() {}

// load lists pending updates. With refresh it first downloads fresh package
// lists, which needs administrator permission on apt-based systems.
func (p *updatesPage) load(refresh bool) {
	p.checking = true
	p.err = nil
	Async(p.a, func() error {
		if refresh {
			return sys.RefreshPackageLists(nil)
		}
		return nil
	}, func(err error) {
		if errors.Is(err, sys.ErrAuthCancelled) {
			p.checking = false
			p.a.Error(err)
			return
		}
		type res struct {
			ups []sys.PackageUpdate
			err error
			rb  bool
		}
		Async(p.a, func() res { u, e := sys.AvailableUpdates(); return res{u, e, sys.RebootRequired()} }, func(r res) {
			p.checking, p.checked = false, true
			p.updates, p.err, p.reboot = r.ups, r.err, r.rb
			p.checkedAt = time.Now()
		})
	})
}

func (p *updatesPage) handle(gtx C) {
	p.handleSnapshots(gtx)
	a := p.a
	if p.check.Clicked(gtx) && !p.checking && !p.installing {
		p.load(true)
	}
	if p.more.Clicked(gtx) {
		p.showAll = !p.showAll
	}
	if p.restart.Clicked(gtx) {
		a.Confirm("Restart now?", "Updates finish installing when the computer restarts.", "Restart", false, func() { a.Do("", sys.Reboot, nil) })
	}
	if p.firmware.Clicked(gtx) && !p.installing {
		a.Confirm("Update firmware?",
			"Keep the computer plugged in. Some devices finish updating during the next restart, which can take a few minutes; don't turn it off while that happens.",
			"Update firmware", false, func() { p.runInstall("Updating firmware…", sys.InstallFirmware, "Firmware updated") })
	}
	if p.install.Clicked(gtx) && !p.installing {
		p.runInstall("Starting update…", sys.InstallUpdates, "Everything is up to date")
	}
}

// runInstall streams an installer's output into the progress card.
func (p *updatesPage) runInstall(first string, work func(func(string)) error, success string) {
	a := p.a
	p.installing = true
	p.log = []string{first}
	go func() {
		err := work(func(line string) {
			line = strings.TrimRight(line, " ")
			a.Post(func() {
				if line == "" && len(p.log) > 0 && p.log[len(p.log)-1] == "" {
					return
				}
				p.log = append(p.log, line)
				if len(p.log) > 400 {
					p.log = p.log[len(p.log)-400:]
				}
			})
		})
		a.Post(func() {
			p.installing = false
			if err != nil {
				a.Error(err)
				p.log = append(p.log, "", "Stopped: "+err.Error())
			} else {
				a.Toast(success)
				p.log = append(p.log, "", "Done.")
			}
			p.load(false)
		})
	}()
}

func (p *updatesPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	p.handle(gtx)
	blocks := []W{func(gtx C) D { return layout.Inset{Top: ui.S4}.Layout(gtx, p.statusCard) }}
	blocks = append(blocks, p.snapshotBlocks()...)
	if p.reboot {
		blocks = append(blocks, func(gtx C) D {
			return layout.Inset{Top: ui.S3}.Layout(gtx, func(gtx C) D {
				return th.List(gtx, func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcRestart, IconColor: th.P.Warning, Title: "Restart required",
						Subtitle: "Some updates take effect after a restart",
						Trailing: th.Button(&p.restart, "Restart", ui.Secondary).WithSmall().Layout})
				})
			})
		})
	}
	if len(p.log) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Progress") }, p.logCard)
	}
	if len(p.updates) > 0 {
		groups := map[string][]sys.PackageUpdate{}
		var order []string
		for _, u := range p.updates {
			if _, ok := groups[u.Source]; !ok {
				order = append(order, u.Source)
			}
			groups[u.Source] = append(groups[u.Source], u)
		}
		for _, src := range order {
			src := src
			ups := groups[src]
			title := src + " · " + itoa(len(ups))
			if src == "System" {
				title = "System packages · " + itoa(len(ups))
			}
			isFirmware := src == "Firmware"
			blocks = append(blocks, func(gtx C) D { return th.Section(gtx, title) }, func(gtx C) D {
				limit := len(ups)
				if !p.showAll && limit > 12 {
					limit = 12
				}
				rows := make([]W, 0, limit+1)
				for _, u := range ups[:limit] {
					u := u
					rows = append(rows, func(gtx C) D {
						return th.Row(gtx, ui.Row{Title: u.Name, Trailing: th.Value(u.Version)})
					})
				}
				if isFirmware {
					rows = append(rows, func(gtx C) D {
						return th.Row(gtx, ui.Row{Icon: ui.IcFirmware, Title: "Install firmware updates", Wrap: true,
							Subtitle: "Separate from \u201cInstall all\u201d because some need a restart to finish",
							Trailing: th.Button(&p.firmware, "Update", ui.Secondary).WithSmall().WithDisabled(p.installing).Layout})
					})
				}
				if len(ups) > 12 {
					label := "Show all " + itoa(len(ups))
					if p.showAll {
						label = "Show fewer"
					}
					rows = append(rows, func(gtx C) D {
						return th.Row(gtx, ui.Row{Title: label, Click: &p.more, Chevron: !p.showAll})
					})
				}
				return th.List(gtx, rows...)
			})
		}
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

func (p *updatesPage) statusCard(gtx C) D {
	th := p.a.th
	return th.Card(gtx, func(gtx C) D {
		return layout.UniformInset(ui.S5).Layout(gtx, func(gtx C) D {
			var ic = ui.IcCheckCircle
			col := th.P.Success
			title := "You're up to date"
			sub := "Checked " + timeAgo(p.checkedAt)
			switch {
			case p.installing:
				ic, col, title, sub = ui.IcUpdates, th.P.Accent, "Installing updates…", "You can keep using your computer"
			case p.checking:
				ic, col, title, sub = ui.IcRefresh, th.P.Accent, "Checking for updates…", "This can take a minute"
			case p.err != nil:
				ic, col, title, sub = ui.IcWarning, th.P.Warning, "Couldn't check for updates", p.err.Error()
			case len(p.updates) > 0:
				ic, col = ui.IcUpdates, th.P.Accent
				title = itoa(len(p.updates)) + " updates available"
				if len(p.updates) == 1 {
					title = "1 update available"
				}
			}
			if pm := sys.PackageManagerName(); pm != "" && !p.installing && !p.checking {
				sub += " · " + pm
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if p.checking || p.installing {
						return layout.UniformInset(ui.S2).Layout(gtx, func(gtx C) D { return th.Spinner(gtx, 32) })
					}
					return th.IconTile(gtx, ic, col, 48)
				}),
				layout.Rigid(ui.Spacer(16, 0)),
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(th.Text(ui.THeadline, th.P.Text, title).Layout),
						layout.Rigid(th.Muted(sub).Layout),
					)
				}),
				layout.Rigid(th.Button(&p.check, "Check now", ui.Secondary).WithIcon(ui.IcRefresh).WithDisabled(p.checking || p.installing).Layout),
				layout.Rigid(func(gtx C) D {
					if !p.hasSoftwareUpdates() {
						return D{}
					}
					return layout.Inset{Left: ui.S2}.Layout(gtx, th.Button(&p.install, "Install all", ui.Primary).WithBusy(p.installing).Layout)
				}),
			)
		})
	})
}

func (p *updatesPage) logCard(gtx C) D {
	th := p.a.th
	return th.Card(gtx, func(gtx C) D {
		return layout.UniformInset(ui.S4).Layout(gtx, func(gtx C) D {
			lines := p.log
			if len(lines) > 14 {
				lines = lines[len(lines)-14:]
			}
			var kids []layout.FlexChild
			for _, l := range lines {
				l := l
				kids = append(kids, layout.Rigid(func(gtx C) D {
					lb := ui.OneLine(th.Text(ui.TSmall, th.P.TextMuted, l))
					if l == "" {
						lb.Text = " "
					}
					return lb.Layout(gtx)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		})
	})
}

func (p *updatesPage) hasSoftwareUpdates() bool {
	for _, u := range p.updates {
		if u.Source != "Firmware" {
			return true
		}
	}
	return false
}
