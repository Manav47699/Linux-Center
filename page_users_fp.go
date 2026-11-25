package main

import (
	"fmt"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// Fingerprint section of the Users page.

type fingerprintUI struct {
	reader           bool
	enrolled         []string
	login, canChange bool
	loginB           widget.Bool
	add, deleteAll   widget.Clickable
	busy             bool
}

func (p *usersPage) loadFingerprints() {
	type st struct {
		reader, login, can bool
		fingers            []string
	}
	Async(p.a, func() st {
		var s st
		if s.reader = sys.HasFingerprintReader(); s.reader {
			s.fingers = sys.EnrolledFingers()
			s.login, s.can = sys.FingerprintLogin()
		}
		return s
	}, func(s st) {
		f := &p.fp
		f.reader, f.enrolled, f.login, f.canChange = s.reader, s.fingers, s.login, s.can
		f.loginB.Value = s.login
	})
}

func (p *usersPage) handleFingerprints(gtx C) {
	a, f := p.a, &p.fp
	if f.add.Clicked(gtx) && !f.busy {
		p.enrollDialog()
	}
	if f.deleteAll.Clicked(gtx) && !f.busy {
		a.Confirm("Delete your fingerprints?", "You'll log in with your password until you add them again.", "Delete", true, func() {
			a.Do("Fingerprints deleted", sys.DeleteFingerprints, func(error) { p.loadFingerprints() })
		})
	}
	if f.loginB.Update(gtx) {
		on := f.loginB.Value
		a.Do("", func() error { return sys.SetFingerprintLogin(on) }, func(error) { p.loadFingerprints() })
	}
}

func (p *usersPage) enrollDialog() {
	a, f := p.a, &p.fp
	var seg ui.Segmented
	sel := 0
	for i, fn := range sys.FingerNames {
		taken := false
		for _, e := range f.enrolled {
			taken = taken || e == fn.ID
		}
		if !taken {
			sel = i
			break
		}
	}
	msg, stage, stages := "", 0, 0
	running, finished := false, false
	var start widget.Clickable
	labels := make([]string, 4)
	for i := range labels {
		labels[i] = sys.FingerNames[i].Title
	}
	d := &ui.Dialog{Title: "Add a fingerprint", ConfirmText: "Close", CancelText: "-", Width: 560}
	d.OnConfirm = func() bool { return !running }
	d.Body = func(gtx C) D {
		th := a.th
		if i, ok := seg.Update(gtx); ok && !running {
			sel = i
		}
		if start.Clicked(gtx) && !running {
			running, finished, msg, stage = true, false, "Starting…", 0
			finger := sys.FingerNames[sel].ID
			f.busy = true
			go func() {
				err := sys.EnrollFinger(finger, func(m string, s, n int) {
					a.Post(func() { msg, stage, stages = m, s, n })
				})
				a.Post(func() {
					running, finished, f.busy = false, true, false
					if err != nil {
						msg = err.Error()
					} else {
						msg = "Fingerprint saved"
					}
					p.loadFingerprints()
				})
			}()
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return th.Segmented(gtx, &seg, labels, sel) }),
			layout.Rigid(ui.Spacer(0, 14)),
			layout.Rigid(func(gtx C) D {
				if !running && !finished {
					return th.Button(&start, "Start", ui.Primary).WithIcon(ui.IcFingerprint).Layout(gtx)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(th.Text(ui.TBodyMed, th.P.Text, msg).Layout),
					layout.Rigid(ui.Spacer(0, 8)),
					layout.Rigid(func(gtx C) D {
						frac := 0.0
						if stages > 0 {
							frac = float64(stage) / float64(stages)
						}
						return th.Bar(gtx, frac, th.P.Accent, 6)
					}))
			}),
		)
	}
	a.Dialog(d)
}

func (p *usersPage) fingerprintBlocks() []W {
	th, f := p.a.th, &p.fp
	if !f.reader {
		return nil
	}
	rows := []W{func(gtx C) D {
		sub := "None saved yet"
		if n := len(f.enrolled); n > 0 {
			sub = fmt.Sprintf("%d saved for your account", n)
		}
		return th.Row(gtx, ui.Row{Icon: ui.IcFingerprint, Title: "Your fingerprints", Subtitle: sub,
			Trailing: func(gtx C) D {
				return flexRow(gtx,
					func(gtx C) D {
						if len(f.enrolled) == 0 {
							return D{}
						}
						return th.Button(&f.deleteAll, "Delete all", ui.Ghost).WithSmall().Layout(gtx)
					},
					th.Button(&f.add, "Add", ui.Primary).WithSmall().WithBusy(f.busy).Layout)
			}})
	}}
	if f.canChange && len(f.enrolled) > 0 {
		rows = append(rows, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcLockOpen, Title: "Use fingerprints to log in",
				Subtitle: "Also works for unlocking the screen and administrator prompts. Your password keeps working too", Wrap: true,
				Trailing: func(gtx C) D { return th.Switch(gtx, &f.loginB) }})
		})
	}
	return []W{func(gtx C) D { return th.Section(gtx, "Fingerprint") }, func(gtx C) D { return th.List(gtx, rows...) }}
}
