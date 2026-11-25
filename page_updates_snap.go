package main

import (
	"fmt"
	"time"

	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// Restore points (Timeshift / Snapper) on the Updates page.

type restoreUI struct {
	st       sys.SnapshotStatus
	detected bool
	create   widget.Clickable
	show     widget.Clickable
	open     widget.Clickable
	busy     bool
}

func (p *updatesPage) detectSnapshots() {
	Async(p.a, sys.DetectSnapshotTool, func(s sys.SnapshotStatus) {
		p.rp.st, p.rp.detected = s, true
	})
}

func (p *updatesPage) handleSnapshots(gtx C) {
	a, r := p.a, &p.rp
	if r.show.Clicked(gtx) && !r.busy {
		r.busy = true
		st := r.st
		Async(a, func() []sys.Snapshot {
			s, err := sys.ListSnapshots(st)
			if err != nil {
				a.Post(func() { a.Error(err) })
			}
			return s
		}, func(s []sys.Snapshot) {
			r.busy = false
			r.st.Snapshots, r.st.Known = s, true
		})
	}
	if r.create.Clicked(gtx) && !r.busy {
		r.busy = true
		st := r.st
		desc := "Linux Centre, " + time.Now().Format("2 Jan 2006 15:04")
		a.Do("Restore point created", func() error { return sys.CreateSnapshot(st, desc) }, func(err error) {
			r.busy = false
			if err == nil {
				if s, err := sys.ListSnapshots(st); err == nil {
					r.st.Snapshots, r.st.Known = s, true
				}
			}
		})
	}
	if r.open.Clicked(gtx) && r.st.GUI != "" {
		a.Do("", func() error { return sys.Start(r.st.GUI) }, nil)
	}
}

func (p *updatesPage) snapshotBlocks() []W {
	th, r := p.a.th, &p.rp
	if !r.detected {
		return nil
	}
	s := r.st
	row := func(gtx C) D {
		switch {
		case s.Tool == sys.SnapNone && s.RootFS == "btrfs":
			return th.Row(gtx, ui.Row{Icon: ui.IcBackup, Title: "No restore points",
				Subtitle: "Your system uses Btrfs, which can take instant restore points. Install Snapper or Timeshift from Apps to turn them on.", Wrap: true})
		case s.Tool == sys.SnapNone:
			return th.Row(gtx, ui.Row{Icon: ui.IcBackup, Title: "No restore points",
				Subtitle: "Install Timeshift from Apps to save a copy of the system you can go back to if an update breaks something.", Wrap: true})
		case !s.Configured:
			return th.Row(gtx, ui.Row{Icon: ui.IcBackup, Title: "Timeshift isn't set up yet",
				Subtitle: "Open it once to choose where restore points are kept.", Wrap: true,
				Trailing: th.Button(&r.open, "Open Timeshift", ui.Secondary).WithSmall().Layout})
		}
		sub := "Take one before big updates so you can go back if something breaks."
		if s.Known {
			if n := len(s.Snapshots); n > 0 {
				last := s.Snapshots[n-1]
				sub = fmt.Sprintf("%d restore points. Newest: %s", n, last.When.Format("2 Jan 2006 15:04"))
				if last.Description != "" {
					sub += " (" + last.Description + ")"
				}
			} else {
				sub = "No restore points yet."
			}
		}
		if s.GUI != "" {
			sub += " To go back to one, open " + toolTitle(s.Tool) + "."
		}
		return th.Row(gtx, ui.Row{Icon: ui.IcBackup, Title: "Restore points (" + toolTitle(s.Tool) + ")", Subtitle: sub, Wrap: true,
			Below: func(gtx C) D {
				return flexRow(gtx,
					th.Button(&r.create, "Create one now", ui.Primary).WithSmall().WithBusy(r.busy).Layout,
					th.Button(&r.show, "Show list", ui.Ghost).WithSmall().Layout,
					func(gtx C) D {
						if s.GUI == "" {
							return D{}
						}
						return th.Button(&r.open, "Open "+toolTitle(s.Tool), ui.Ghost).WithSmall().Layout(gtx)
					})
			}})
	}
	return []W{func(gtx C) D { return th.Section(gtx, "Restore points") }, func(gtx C) D { return th.List(gtx, row) }}
}

func toolTitle(t sys.SnapshotTool) string {
	if t == sys.SnapSnapper {
		return "Snapper"
	}
	return "Timeshift"
}
