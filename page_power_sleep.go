package main

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// Sleep, hibernate and swap parts of the Battery & power page.

type sleepState struct {
	mode, modes []string // [current], available
	cur         string
	kept        bool
	stats       sys.SuspendStats
	drain       []sys.SleepDrain
	wake        []sys.WakeDevice
	swap        []sys.SwapArea
	hibBlockers []string
	zramGen     bool
	zramSize    string
	cpuKept     bool
}

type sleepUI struct {
	st        sleepState
	loaded    bool
	modeSeg   ui.Segmented
	busy      bool
	triedMode string // mode switched to this session, not yet kept
	triedAt   int    // suspend success count when it was switched
	keep      widget.Clickable
	wakeOpen  widget.Clickable
	zramSeg   ui.Segmented
	cpuKeep   widget.Bool
}

func loadSleepState() sleepState {
	var s sleepState
	s.cur, s.modes = sys.MemSleep()
	s.kept = sys.SleepModeKept()
	s.stats = sys.ReadSuspendStats()
	s.drain = sys.RecentSleepDrain()
	s.wake = sys.WakeDevices()
	s.swap = sys.SwapAreas()
	if !sys.CanHibernate() {
		s.hibBlockers = sys.HibernateBlockers()
	}
	s.zramGen, s.zramSize = sys.ZramGenerator()
	s.cpuKept = sys.CPUSettingsKept()
	return s
}

func (p *powerPage) loadSleep() {
	Async(p.a, loadSleepState, func(s sleepState) {
		p.sl.st, p.sl.loaded = s, true
		if !p.sl.busy {
			p.sl.cpuKeep.Value = s.cpuKept
		}
	})
}

var sleepModeLabels = map[string]string{
	"s2idle":  "Modern standby",
	"deep":    "Deep sleep",
	"shallow": "Light sleep",
}

func (p *powerPage) handleSleep(gtx C) {
	a, sl := p.a, &p.sl
	if i, ok := sl.modeSeg.Update(gtx); ok && !sl.busy && i < len(sl.st.modes) {
		mode := sl.st.modes[i]
		if mode == sl.st.cur {
			return
		}
		a.Confirm("Switch to "+strings.ToLower(sleepModeLabels[mode])+"?",
			"This applies until you restart. Put the computer to sleep and wake it up to check it works; if it does, you'll be offered to keep it. If it doesn't wake, hold the power button and it goes back to the old mode after restarting.",
			"Switch", false, func() {
				sl.busy = true
				a.Do("Sleep mode changed until restart", func() error { return sys.SetMemSleep(mode, false) }, func(err error) {
					sl.busy = false
					if err == nil {
						sl.triedMode = mode
						sl.triedAt = sl.st.stats.Success
					}
					p.loadSleep()
				})
			})
	}
	if sl.keep.Clicked(gtx) && !sl.busy {
		mode := sl.triedMode
		sl.busy = true
		a.Do("Sleep mode kept after restart", func() error { return sys.SetMemSleep(mode, true) }, func(error) {
			sl.busy = false
			sl.triedMode = ""
			p.loadSleep()
		})
	}
	if sl.wakeOpen.Clicked(gtx) {
		p.wakeDialog()
	}
	if i, ok := sl.zramSeg.Update(gtx); ok && i < len(sys.ZramSizes) {
		expr := sys.ZramSizes[i].Expr
		a.Do("Compressed memory size saved. It applies after a restart", func() error { return sys.SetZramSize(expr) }, func(error) { p.loadSleep() })
	}
	if sl.cpuKeep.Update(gtx) {
		on := sl.cpuKeep.Value
		sl.busy = true
		msg := "Processor settings will be kept after restart"
		if !on {
			msg = "Processor settings will reset on restart"
		}
		a.Do(msg, func() error { return sys.KeepCPUSettings(on) }, func(error) {
			sl.busy = false
			p.loadSleep()
		})
	}
}

func (p *powerPage) wakeDialog() {
	a := p.a
	devs := p.sl.st.wake
	bools := make([]widget.Bool, len(devs))
	for i, d := range devs {
		bools[i].Value = d.Enabled
	}
	var list widget.List
	list.Axis = layout.Vertical
	d := &ui.Dialog{Title: "What can wake this computer",
		Message:     "Turning a device off here stops it from waking the computer from sleep. This resets when you restart.",
		ConfirmText: "Done", CancelText: "-", Width: 520, OnConfirm: func() bool { p.loadSleep(); return true }}
	d.Body = func(gtx C) D {
		th := a.th
		for i := range bools {
			if bools[i].Update(gtx) {
				name := devs[i].Name
				a.Do("", func() error { return sys.ToggleWakeDevice(name) }, nil)
			}
		}
		gtx.Constraints.Max.Y = gtx.Dp(340)
		return th.Card(gtx, func(gtx C) D {
			return list.Layout(gtx, len(devs), func(gtx C, i int) D {
				return th.Row(gtx, ui.Row{Title: devs[i].Title, Subtitle: devs[i].Name,
					Trailing: func(gtx C) D { return th.Switch(gtx, &bools[i]) }})
			})
		})
	}
	a.Dialog(d)
}

func (p *powerPage) sleepBlocks() []W {
	th, sl := p.a.th, &p.sl
	if !sl.loaded {
		return nil
	}
	s := sl.st
	var rows []W
	if len(s.modes) > 1 {
		rows = append(rows, func(gtx C) D {
			labels := make([]string, len(s.modes))
			sel := -1
			for i, m := range s.modes {
				labels[i] = sleepModeLabels[m]
				if labels[i] == "" {
					labels[i] = m
				}
				if m == s.cur {
					sel = i
				}
			}
			sub := "Modern standby wakes instantly but can drain more battery. Deep sleep uses almost nothing but takes a moment to wake, and not every laptop wakes reliably from it."
			if s.kept {
				sub += " Your choice is kept after restart."
			}
			return th.Row(gtx, ui.Row{Icon: ui.IcSleep, Title: "Sleep mode", Subtitle: sub, Wrap: true,
				Below: func(gtx C) D {
					if sl.busy {
						return th.Spinner(gtx, 20)
					}
					return th.Segmented(gtx, &sl.modeSeg, labels, sel)
				}})
		})
		if sl.triedMode != "" && sl.triedMode == s.cur {
			woke := s.stats.Success > sl.triedAt
			rows = append(rows, func(gtx C) D {
				if !woke {
					return th.Row(gtx, ui.Row{Icon: ui.IcInfo, Title: "Try it out",
						Subtitle: "Put the computer to sleep and wake it up. If it wakes normally, you can keep this mode.", Wrap: true})
				}
				return th.Row(gtx, ui.Row{Icon: ui.IcCheckCircle, IconColor: th.P.Success, Title: "It woke up fine",
					Subtitle: "Keep " + strings.ToLower(sleepModeLabels[s.cur]) + " after restarting?", Wrap: true,
					Trailing: th.Button(&sl.keep, "Keep", ui.Primary).WithSmall().WithBusy(sl.busy).Layout})
			})
		}
	}
	if s.stats.Fail > 0 {
		rows = append(rows, func(gtx C) D {
			sub := fmt.Sprintf("Sleep failed %d times since startup.", s.stats.Fail)
			if s.stats.LastFailedDev != "" {
				sub += " Last problem: " + s.stats.LastFailedDev + "."
			}
			return th.Row(gtx, ui.Row{Icon: ui.IcWarning, IconColor: th.P.Warning, Title: "Sleep problems", Subtitle: sub, Wrap: true})
		})
	}
	if len(s.drain) > 0 {
		var total, hours float64
		for _, d := range s.drain {
			total += d.FromPct - d.ToPct
			hours += d.Hours()
		}
		rate := total / hours
		last := s.drain[len(s.drain)-1]
		rows = append(rows, func(gtx C) D {
			sub := fmt.Sprintf("Across %d sleeps in the last two weeks. Last time: %.0f%% over %.1f hours.", len(s.drain), last.FromPct-last.ToPct, last.Hours())
			col := th.P.Success
			switch {
			case rate > 3:
				col = th.P.Danger
				sub += " That's high: a laptop asleep normally loses about 1% an hour or less. Deep sleep or turning off wake devices may help."
			case rate > 1.5:
				col = th.P.Warning
			}
			return th.Row(gtx, ui.Row{Icon: ui.IcBattery20, Title: "Battery used while asleep", Subtitle: sub, Wrap: true,
				Trailing: func(gtx C) D { return th.Badge(gtx, fmt.Sprintf("%.1f%% / hour", rate), col, ui.WithAlpha(col, 0x22)) }})
		})
	}
	if len(s.wake) > 0 {
		on := 0
		for _, d := range s.wake {
			if d.Enabled {
				on++
			}
		}
		rows = append(rows, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcPower, Title: "What can wake this computer",
				Subtitle: fmt.Sprintf("%d of %d devices are allowed", on, len(s.wake)), Click: &sl.wakeOpen, Chevron: true})
		})
	}
	if len(s.swap) > 0 || s.zramGen {
		rows = append(rows, func(gtx C) D {
			var parts []string
			for _, a := range s.swap {
				kind := map[string]string{"zram": "compressed memory", "file": "file", "partition": "partition"}[a.Type]
				parts = append(parts, fmt.Sprintf("%s %s, %s used", sys.HumanBytes(a.Size), kind, sys.HumanBytes(a.Used)))
			}
			sub := strings.Join(parts, " · ")
			if sub == "" {
				sub = "No swap space"
			}
			return th.Row(gtx, ui.Row{Icon: ui.IcSwap, Title: "Swap space", Subtitle: sub, Wrap: true,
				Below: func(gtx C) D {
					if !s.zramGen {
						return D{}
					}
					labels := make([]string, len(sys.ZramSizes))
					sel := -1
					for i, z := range sys.ZramSizes {
						labels[i] = z.Label
						if strings.ReplaceAll(z.Expr, " ", "") == strings.ReplaceAll(s.zramSize, " ", "") {
							sel = i
						}
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(th.Muted("Compressed memory (zram) size, applied after restart:").Layout),
						layout.Rigid(ui.Spacer(0, 6)),
						layout.Rigid(func(gtx C) D { return th.Segmented(gtx, &sl.zramSeg, labels, sel) }))
				}})
		})
	}
	if len(s.hibBlockers) > 0 {
		rows = append(rows, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcHistory, Title: "Why hibernate isn't offered",
				Subtitle: strings.Join(s.hibBlockers, ". ") + ".", Wrap: true})
		})
	}
	if len(rows) == 0 {
		return nil
	}
	return []W{func(gtx C) D { return th.Section(gtx, "Sleep & hibernate") }, func(gtx C) D { return th.List(gtx, rows...) }}
}

// cpuKeepRow is shown in the Processor section.
func (p *powerPage) cpuKeepRow() W {
	th := p.a.th
	return func(gtx C) D {
		return th.Row(gtx, ui.Row{Icon: ui.IcRestore, Title: "Keep after restart",
			Subtitle: "Linux normally resets the governor, energy preference and turbo when it starts. Turn on to keep your choices", Wrap: true,
			Trailing: func(gtx C) D { return th.Switch(gtx, &p.sl.cpuKeep) }})
	}
}
