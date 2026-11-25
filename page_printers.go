package main

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type printerRow struct {
	p                        sys.Printer
	def, test, pause, remove widget.Clickable
	cancels                  map[string]*widget.Clickable
}

type foundRow struct {
	f   sys.FoundPrinter
	add widget.Clickable
}

type printersPage struct {
	a    *App
	list widget.List

	available bool
	loaded    bool
	loading   bool
	printers  []*printerRow

	searching bool
	searched  bool
	found     []*foundRow
	search    widget.Clickable

	addr    widget.Editor
	addAddr widget.Clickable
	busy    bool

	scanners      []string
	scanSearching bool
	scanSearched  bool
	scanFind      widget.Clickable
	ticks         int
}

func newPrintersPage(a *App) Page {
	p := &printersPage{a: a}
	p.addr.SingleLine = true
	return p
}

func (p *printersPage) Title() string { return "Printers" }
func (p *printersPage) Subtitle() string {
	return "Add printers, see what's printing and find scanners"
}
func (p *printersPage) Icon() *widget.Icon { return ui.IcPrint }
func (p *printersPage) Keywords() string {
	return "printer print cups queue job test page scanner scan ipp airprint driverless default"
}

func (p *printersPage) Show() {
	p.refresh()
	if !p.searched && !p.searching {
		p.find()
	}
}

func (p *printersPage) Tick() {
	p.ticks++
	if p.ticks%5 == 0 {
		p.refresh()
	}
}

func (p *printersPage) refresh() {
	if p.loading {
		return
	}
	p.loading = true
	type st struct {
		ok bool
		pr []sys.Printer
	}
	Async(p.a, func() st {
		s := st{ok: sys.HasCUPS()}
		if s.ok {
			s.pr = sys.Printers()
		}
		return s
	}, func(s st) {
		p.loading, p.loaded, p.available = false, true, s.ok
		old := map[string]*printerRow{}
		for _, r := range p.printers {
			old[r.p.Name] = r
		}
		p.printers = p.printers[:0]
		for _, pr := range s.pr {
			r := old[pr.Name]
			if r == nil {
				r = &printerRow{cancels: map[string]*widget.Clickable{}}
			}
			r.p = pr
			p.printers = append(p.printers, r)
		}
	})
}

func (p *printersPage) find() {
	p.searching = true
	have := make([]sys.Printer, len(p.printers))
	for i, r := range p.printers {
		have[i] = r.p
	}
	Async(p.a, func() []sys.FoundPrinter { return sys.FindPrinters(have) }, func(f []sys.FoundPrinter) {
		p.searching, p.searched = false, true
		p.found = p.found[:0]
		for _, x := range f {
			p.found = append(p.found, &foundRow{f: x})
		}
	})
}

func (p *printersPage) handle(gtx C) {
	a := p.a
	if p.search.Clicked(gtx) && !p.searching {
		p.find()
	}
	if p.scanFind.Clicked(gtx) && !p.scanSearching {
		p.scanSearching = true
		Async(a, sys.Scanners, func(s []string) {
			p.scanSearching, p.scanSearched, p.scanners = false, true, s
		})
	}
	done := func(error) { p.busy = false; p.refresh(); p.find() }
	for _, r := range p.found {
		if r.add.Clicked(gtx) && !p.busy {
			f := r.f
			p.busy = true
			a.Do(f.Title+" is ready to use", func() error { return sys.AddPrinter(f.Title, f.URI) }, done)
		}
	}
	if p.addAddr.Clicked(gtx) && !p.busy {
		uri, err := sys.PrinterAddress(p.addr.Text())
		if err != nil {
			a.Error(err)
		} else {
			host := strings.TrimSpace(p.addr.Text())
			p.busy = true
			a.Do("Printer added", func() error { return sys.AddPrinter("Printer "+host, uri) }, func(err error) {
				if err == nil {
					p.addr.SetText("")
				}
				done(err)
			})
		}
	}
	for _, r := range p.printers {
		r := r
		name := r.p.Name
		if r.def.Clicked(gtx) {
			a.Do(name+" is now the default printer", func() error { return sys.SetDefaultPrinter(name) }, func(error) { p.refresh() })
		}
		if r.test.Clicked(gtx) {
			a.Do("Test page sent to "+name, func() error { return sys.PrintTestPage(name) }, func(error) { p.refresh() })
		}
		if r.pause.Clicked(gtx) {
			on := r.p.State == "disabled"
			a.Do("", func() error { return sys.SetPrinterEnabled(name, on) }, func(error) { p.refresh() })
		}
		if r.remove.Clicked(gtx) {
			a.Confirm("Remove "+name+"?", "Apps won't be able to print to it until you add it again.", "Remove", true, func() {
				a.Do("Printer removed", func() error { return sys.RemovePrinter(name) }, done)
			})
		}
		for id, c := range r.cancels {
			if c.Clicked(gtx) {
				id := id
				a.Do("Print job cancelled", func() error { return sys.CancelPrintJob(id) }, func(error) { p.refresh() })
			}
		}
	}
}

func (p *printersPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	p.handle(gtx)
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Looking for printers…") })
	}
	if !p.available {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Empty(gtx, ui.IcPrint, "Printing isn't set up",
				"This system doesn't have the CUPS printing service running. Install the \"cups\" package from Apps or your software store.")
		})
	}
	var blocks []W
	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Your printers") })
	if len(p.printers) == 0 {
		blocks = append(blocks, func(gtx C) D {
			return th.List(gtx, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcPrint, Title: "No printers yet",
					Subtitle: "Printers on your network are listed below. Most modern printers work without installing a driver.", Wrap: true})
			})
		})
	} else {
		blocks = append(blocks, func(gtx C) D {
			rows := make([]W, len(p.printers))
			for i, r := range p.printers {
				r := r
				rows[i] = func(gtx C) D { return p.printerRow(gtx, r) }
			}
			return th.List(gtx, rows...)
		})
	}

	blocks = append(blocks, func(gtx C) D {
		return th.SectionWith(gtx, "Add a printer", func(gtx C) D {
			return th.Button(&p.search, "Search again", ui.Ghost).WithIcon(ui.IcRefresh).WithSmall().WithBusy(p.searching).Layout(gtx)
		})
	}, func(gtx C) D {
		var rows []W
		switch {
		case p.searching && len(p.found) == 0:
			rows = append(rows, func(gtx C) D { return th.Loading(gtx, "Searching your network and USB ports…") })
		case len(p.found) == 0:
			rows = append(rows, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcInfo, Title: "No new printers found",
					Subtitle: "Make sure the printer is on and connected to the same network, or add it by address below.", Wrap: true})
			})
		}
		for _, r := range p.found {
			r := r
			rows = append(rows, func(gtx C) D {
				kind := "On your network"
				if r.f.Kind == "direct" {
					kind = "Connected by USB"
				}
				return th.Row(gtx, ui.Row{Icon: ui.IcPrint, Title: r.f.Title, Subtitle: kind,
					Trailing: th.Button(&r.add, "Add", ui.Primary).WithSmall().WithBusy(p.busy).Layout})
			})
		}
		rows = append(rows, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcGlobe, Title: "Add by address", Subtitle: "For network printers that don't show up. Find the address in the printer's own menu.", Wrap: true,
				Below: func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx C) D { return th.Field(gtx, &p.addr, "e.g. 192.168.1.20", ui.IcPrint) }),
						layout.Rigid(ui.Spacer(8, 0)),
						layout.Rigid(th.Button(&p.addAddr, "Add", ui.Secondary).WithBusy(p.busy).Layout),
					)
				}})
		})
		return th.List(gtx, rows...)
	})

	if sys.Has("scanimage") {
		blocks = append(blocks, func(gtx C) D {
			return th.SectionWith(gtx, "Scanners", func(gtx C) D {
				return th.Button(&p.scanFind, "Look for scanners", ui.Ghost).WithIcon(ui.IcSearch).WithSmall().WithBusy(p.scanSearching).Layout(gtx)
			})
		}, func(gtx C) D {
			var rows []W
			switch {
			case !p.scanSearched:
				rows = append(rows, func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcScanner, Title: "Scanners aren't checked automatically",
						Subtitle: "Looking for them can take up to half a minute.", Wrap: true})
				})
			case len(p.scanners) == 0:
				rows = append(rows, func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcScanner, Title: "No scanners found",
						Subtitle: "Most network scanners work with the \"sane-airscan\" package. Install it from Apps or your software store.", Wrap: true})
				})
			}
			for _, s := range p.scanners {
				s := s
				rows = append(rows, func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcScanner, Title: s, Subtitle: "Use it from Document Scanner, Skanlite or any scanning app"})
				})
			}
			return th.List(gtx, rows...)
		})
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

func (p *printersPage) printerRow(gtx C, r *printerRow) D {
	th := p.a.th
	pr := r.p
	state := map[string]string{"idle": "Ready", "printing": "Printing", "disabled": "Paused"}[pr.State]
	sub := joinNonEmpty(" · ", state, pr.Message)
	if len(pr.Jobs) > 0 {
		sub += fmt.Sprintf(" · %d waiting", len(pr.Jobs))
	}
	pauseLabel := "Pause"
	if pr.State == "disabled" {
		pauseLabel = "Resume"
	}
	return th.Row(gtx, ui.Row{Icon: ui.IcPrint, Title: pr.Name, Subtitle: sub, Wrap: true,
		Trailing: func(gtx C) D {
			if pr.Default {
				return th.Badge(gtx, "Default", th.P.Accent, th.P.AccentSoft)
			}
			return D{}
		},
		Below: func(gtx C) D {
			children := []layout.FlexChild{}
			if !pr.Default {
				children = append(children, layout.Rigid(th.Button(&r.def, "Make default", ui.Secondary).WithSmall().Layout), layout.Rigid(ui.Spacer(8, 0)))
			}
			children = append(children,
				layout.Rigid(th.Button(&r.test, "Print test page", ui.Ghost).WithSmall().Layout),
				layout.Rigid(ui.Spacer(8, 0)),
				layout.Rigid(th.Button(&r.pause, pauseLabel, ui.Ghost).WithSmall().Layout),
				layout.Rigid(ui.Spacer(8, 0)),
				layout.Rigid(th.Button(&r.remove, "Remove", ui.Ghost).WithSmall().Layout),
			)
			btns := func(gtx C) D { return layout.Flex{}.Layout(gtx, children...) }
			if len(pr.Jobs) == 0 {
				return btns(gtx)
			}
			jobs := []layout.FlexChild{layout.Rigid(btns), layout.Rigid(ui.Spacer(0, 6))}
			for _, j := range pr.Jobs {
				j := j
				c := r.cancels[j.ID]
				if c == nil {
					c = new(widget.Clickable)
					r.cancels[j.ID] = c
				}
				jobs = append(jobs, layout.Rigid(func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, th.Muted(fmt.Sprintf("Job %s from %s, %s bytes", j.ID, j.Owner, j.Size)).Layout),
						layout.Rigid(th.Button(c, "Cancel", ui.Ghost).WithSmall().Layout))
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, jobs...)
		}})
}
