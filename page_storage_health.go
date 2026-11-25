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

// Drive health lives in its own file to keep page_storage.go manageable.

type healthRow struct {
	h    sys.DriveHealth
	test widget.Clickable
	busy bool
}

type driveHealthState struct {
	rows     []*healthRow
	loading  bool
	loadedAt time.Time
}

func (p *storagePage) loadHealth() {
	s := &p.health
	if s.loading {
		return
	}
	s.loading = true
	Async(p.a, func() []sys.DriveHealth {
		hs, _ := sys.DriveHealths()
		return hs
	}, func(hs []sys.DriveHealth) {
		s.loading = false
		s.loadedAt = time.Now()
		old := map[string]*healthRow{}
		for _, r := range s.rows {
			old[string(r.h.Object)] = r
		}
		s.rows = s.rows[:0]
		for _, h := range hs {
			r := old[string(h.Object)]
			if r == nil {
				r = &healthRow{}
			}
			r.h = h
			s.rows = append(s.rows, r)
		}
	})
}

// tickHealth refreshes while a self-test is running.
func (p *storagePage) tickHealth() {
	for _, r := range p.health.rows {
		if r.h.SelfTestRunning && time.Since(p.health.loadedAt) > 5*time.Second {
			p.loadHealth()
			return
		}
	}
}

func (p *storagePage) handleHealth(gtx C) {
	for _, r := range p.health.rows {
		r := r
		if r.test.Clicked(gtx) && !r.busy {
			r.busy = true
			h := r.h
			p.a.Do("Quick test started. It takes about two minutes", func() error { return sys.StartDriveSelfTest(h) }, func(error) {
				r.busy = false
				p.loadHealth()
			})
		}
	}
}

func (p *storagePage) healthBlocks() []W {
	th := p.a.th
	if len(p.health.rows) == 0 {
		return nil
	}
	return []W{
		func(gtx C) D { return th.Section(gtx, "Drive health") },
		func(gtx C) D {
			rows := make([]W, len(p.health.rows))
			for i, r := range p.health.rows {
				r := r
				rows[i] = func(gtx C) D { return p.healthRow(gtx, r) }
			}
			return th.List(gtx, rows...)
		},
	}
}

func (p *storagePage) healthRow(gtx C, r *healthRow) D {
	th := p.a.th
	h := r.h
	label, fg := "Unknown", th.P.TextMuted
	switch h.State {
	case sys.HealthGood:
		label, fg = "Healthy", th.P.Success
	case sys.HealthWearing:
		label, fg = "Wearing", th.P.Warning
	case sys.HealthFailing:
		label, fg = "Failing", th.P.Danger
	}
	kind := "Hard drive"
	switch {
	case h.NVMe:
		kind = "NVMe SSD"
	case !h.Rotating:
		kind = "SSD"
	}
	if h.USB {
		kind += " over USB"
	}
	var facts []string
	if h.Reason != "" {
		facts = append(facts, h.Reason)
	}
	if h.PercentUsed >= 0 {
		facts = append(facts, fmt.Sprintf("%d%% of rated life used", h.PercentUsed))
	}
	if h.SpareLeft >= 0 && h.SpareLeft < 100 {
		facts = append(facts, fmt.Sprintf("%d%% spare left", h.SpareLeft))
	}
	if h.BadSectors > 0 {
		facts = append(facts, fmt.Sprintf("%d bad sectors", h.BadSectors))
	}
	if h.PowerOnHours > 0 {
		facts = append(facts, "on for "+powerOnText(h.PowerOnHours))
	}
	if h.TempC > 0 {
		facts = append(facts, fmt.Sprintf("%.0f °C", h.TempC))
	}
	switch {
	case h.SelfTestRunning:
		facts = append(facts, fmt.Sprintf("self-test running, %d%% left", h.SelfTestRemaining))
	case h.SelfTestResult != "" && h.SelfTestResult != "success" && h.SelfTestResult != "inprogress":
		facts = append(facts, "last self-test: "+strings.ReplaceAll(h.SelfTestResult, "_", " "))
	}
	title := h.Title
	if title == "" {
		title = h.Device
	}
	sub := joinNonEmpty(" · ", kind, sys.HumanBytes(h.Size))
	if len(facts) > 0 {
		sub += "\n" + strings.Join(facts, " · ")
	}
	ic := ui.IcStorage
	if h.USB {
		ic = ui.IcUSB
	}
	return th.Row(gtx, ui.Row{Icon: ic, IconColor: fg, Title: title, Subtitle: sub, Wrap: true,
		Trailing: func(gtx C) D {
			return th.Badge(gtx, label, fg, ui.WithAlpha(fg, 0x22))
		},
		Below: func(gtx C) D {
			if h.State == sys.HealthUnknown || h.SelfTestRunning {
				return D{}
			}
			return layout.Flex{}.Layout(gtx, layout.Rigid(
				th.Button(&r.test, "Run a quick test", ui.Secondary).WithIcon(ui.IcCheckCircle).WithSmall().WithBusy(r.busy).Layout))
		}})
}

func powerOnText(h uint64) string {
	switch {
	case h < 48:
		return fmt.Sprintf("%d hours", h)
	case h < 24*60:
		return fmt.Sprintf("%d days", h/24)
	}
	return fmt.Sprintf("%.1f years", float64(h)/(24*365))
}
