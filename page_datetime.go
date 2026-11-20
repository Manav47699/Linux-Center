package main

import (
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type dateTimePage struct {
	a    *App
	list widget.List

	loaded   bool
	settings sys.TimeSettings
	ntp      widget.Bool
	tzClick  widget.Clickable
	setTime  widget.Clickable
	now      time.Time

	clock24  gChoice
	seconds  gToggle
	weekday  gToggle
	showDate gToggle
}

func newDateTimePage(a *App) Page {
	return &dateTimePage{a: a,
		clock24:  gChoice{schema: sys.SchemaInterface, key: "clock-format", values: []string{"24h", "12h"}, labels: []string{"24-hour", "AM / PM"}},
		seconds:  gToggle{schema: sys.SchemaInterface, key: "clock-show-seconds"},
		weekday:  gToggle{schema: sys.SchemaInterface, key: "clock-show-weekday"},
		showDate: gToggle{schema: sys.SchemaInterface, key: "clock-show-date"},
	}
}

func (p *dateTimePage) Title() string      { return "Date & time" }
func (p *dateTimePage) Subtitle() string   { return "Time zone, clock format and network time" }
func (p *dateTimePage) Icon() *widget.Icon { return ui.IcClock }
func (p *dateTimePage) Keywords() string {
	return "date time clock timezone time zone ntp automatic 24 hour am pm seconds weekday"
}

func (p *dateTimePage) Show() {
	p.a.loadSettings([]*gToggle{&p.seconds, &p.weekday, &p.showDate}, []*gChoice{&p.clock24}, nil)
	p.refresh()
}

func (p *dateTimePage) refresh() {
	Async(p.a, sys.ReadTimeSettings, func(s sys.TimeSettings) {
		p.loaded = true
		p.settings = s
		p.ntp.Value = s.NTP
	})
}

func (p *dateTimePage) Tick() { p.a.invalidate() }

func (p *dateTimePage) pickTimezone() {
	var search widget.Editor
	search.SingleLine = true
	var zones []string
	var clicks []widget.Clickable
	Async(p.a, sys.Timezones, func(z []string) { zones = z; clicks = make([]widget.Clickable, len(z)) })
	list := widget.List{List: layout.List{Axis: layout.Vertical}}
	d := &ui.Dialog{Title: "Time zone", Message: "Search for a city or region.", CancelText: "Close", Width: 460}
	focused := false
	d.Body = func(gtx C) D {
		th := p.a.th
		if !focused {
			gtx.Execute(keyFocus(&search))
			focused = true
		}
		q := strings.ToLower(strings.ReplaceAll(search.Text(), " ", "_"))
		var vis []int
		for i, z := range zones {
			if q == "" || strings.Contains(strings.ToLower(z), q) {
				vis = append(vis, i)
			}
		}
		for _, i := range vis {
			if clicks[i].Clicked(gtx) {
				tz := zones[i]
				p.a.ov.Close(d)
				p.a.Do("Time zone set to "+tzLabel(tz), func() error { return sys.SetTimezone(tz) }, func(error) { p.refresh() })
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return th.Field(gtx, &search, "e.g. London, Kolkata, New York", ui.IcSearch) }),
			layout.Rigid(ui.Spacer(0, 10)),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.Y = gtx.Dp(320)
				gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
				return th.Card(gtx, func(gtx C) D {
					return list.List.Layout(gtx, len(vis), func(gtx C, k int) D {
						i := vis[k]
						return th.Row(gtx, ui.Row{Title: tzLabel(zones[i]), Subtitle: zones[i], Click: &clicks[i],
							Selected: zones[i] == p.settings.Timezone})
					})
				})
			}),
		)
	}
	p.a.Dialog(d)
}

func tzLabel(tz string) string {
	parts := strings.Split(tz, "/")
	return strings.ReplaceAll(parts[len(parts)-1], "_", " ")
}

func (p *dateTimePage) manualTime() {
	var date, clock widget.Editor
	date.SingleLine, clock.SingleLine = true, true
	now := time.Now()
	date.SetText(now.Format("2006-01-02"))
	clock.SetText(now.Format("15:04"))
	d := &ui.Dialog{Title: "Set date and time", Message: "Automatic time is off, so you can set the clock yourself.", ConfirmText: "Set"}
	errMsg := ""
	d.Body = func(gtx C) D {
		th := p.a.th
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return th.Field(gtx, &date, "YYYY-MM-DD", ui.IcClock) }),
					layout.Rigid(ui.Spacer(10, 0)),
					layout.Flexed(1, func(gtx C) D { return th.Field(gtx, &clock, "HH:MM", ui.IcTimer) }),
				)
			}),
			layout.Rigid(func(gtx C) D {
				if errMsg == "" {
					return D{}
				}
				return layout.Inset{Top: ui.S2}.Layout(gtx, th.Text(ui.TSmall, th.P.Danger, errMsg).Layout)
			}),
		)
	}
	d.OnConfirm = func() bool {
		t, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(date.Text())+" "+strings.TrimSpace(clock.Text()), time.Local)
		if err != nil {
			errMsg = "Use the format 2025-01-31 and 14:30"
			return false
		}
		p.a.Do("Clock updated", func() error { return sys.SetSystemTime(t) }, nil)
		return true
	}
	p.a.Dialog(d)
}

func (p *dateTimePage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if p.ntp.Update(gtx) {
		on := p.ntp.Value
		a.Do("", func() error { return sys.SetNTP(on) }, func(error) { p.refresh() })
	}
	if p.tzClick.Clicked(gtx) {
		p.pickTimezone()
	}
	if p.setTime.Clicked(gtx) {
		p.manualTime()
	}
	now := time.Now()
	format := "15:04"
	if p.clock24.ok && p.clock24.sel == 1 {
		format = "3:04 PM"
	}
	blocks := []W{
		func(gtx C) D {
			return layout.Inset{Top: ui.S4}.Layout(gtx, func(gtx C) D {
				return th.Card(gtx, func(gtx C) D {
					return layout.UniformInset(ui.S5).Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(th.Text(ui.TextStyle{Size: 40, Weight: font.SemiBold}, th.P.Text, now.Format(format)).Layout),
									layout.Rigid(th.Text(ui.TBody, th.P.TextMuted, now.Format("Monday, 2 January 2006")).Layout),
								)
							}),
							layout.Rigid(func(gtx C) D {
								if !p.loaded {
									return D{}
								}
								if p.settings.Synchronized {
									return th.Badge(gtx, "Synced with internet time", th.P.Success, ui.WithAlpha(th.P.Success, 0x22))
								}
								return th.Badge(gtx, "Not synced", th.P.Warning, ui.WithAlpha(th.P.Warning, 0x22))
							}),
						)
					})
				})
			})
		},
		func(gtx C) D { return th.Section(gtx, "Time") },
		func(gtx C) D {
			rows := []W{
				func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcGlobe, Title: "Time zone", Subtitle: p.settings.Timezone, Click: &p.tzClick, Chevron: true,
						Trailing: th.Value(now.Format("UTC-07:00"))})
				},
			}
			if p.settings.CanNTP {
				rows = append(rows, func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcRestart, Title: "Set time automatically", Subtitle: "Keep the clock accurate using internet time servers",
						Trailing: func(gtx C) D { return th.Switch(gtx, &p.ntp) }})
				})
			}
			if !p.ntp.Value {
				rows = append(rows, func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcEdit, Title: "Set date and time manually", Click: &p.setTime, Chevron: true})
				})
			}
			return th.List(gtx, rows...)
		},
	}
	if p.clock24.ok {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Clock in the top bar") }, func(gtx C) D {
			return th.List(gtx,
				a.choiceRow(&p.clock24, ui.IcClock, "Time format", ""),
				a.toggleRow(&p.weekday, ui.IcClock, "Show weekday", ""),
				a.toggleRow(&p.showDate, ui.IcClock, "Show date", ""),
				a.toggleRow(&p.seconds, ui.IcTimer, "Show seconds", ""),
			)
		})
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}
