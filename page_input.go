package main

import (
	"fmt"
	"strings"

	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type inputPage struct {
	a    *App
	list widget.List

	mouseSpeed, touchSpeed, repeatDelay, repeatRate gSlider
	mouseNatural, leftHanded                        gToggle
	tap, touchNatural, twoFinger, dwt               gToggle
	touchOn                                         gChoice
	repeat                                          gToggle
	hasTouchpad                                     bool
	kb                                              layoutsUI
}

func newInputPage(a *App) Page {
	m, t, k := sys.SchemaMouse, sys.SchemaTouchpad, sys.SchemaKeyboard
	return &inputPage{a: a,
		mouseSpeed:   gSlider{schema: m, key: "speed", min: -1, max: 1},
		mouseNatural: gToggle{schema: m, key: "natural-scroll"},
		leftHanded:   gToggle{schema: m, key: "left-handed"},
		touchSpeed:   gSlider{schema: t, key: "speed", min: -1, max: 1},
		tap:          gToggle{schema: t, key: "tap-to-click"},
		touchNatural: gToggle{schema: t, key: "natural-scroll"},
		twoFinger:    gToggle{schema: t, key: "two-finger-scrolling-enabled"},
		dwt:          gToggle{schema: t, key: "disable-while-typing"},
		touchOn: gChoice{schema: t, key: "send-events", values: []string{"enabled", "disabled-on-external-mouse", "disabled"},
			labels: []string{"On", "Off with a mouse", "Off"}},
		repeat:      gToggle{schema: k, key: "repeat"},
		repeatDelay: gSlider{schema: k, key: "delay", min: 100, max: 1500, uint: true},
		repeatRate:  gSlider{schema: k, key: "repeat-interval", min: 100, max: 10, uint: true},
	}
}

func (p *inputPage) Title() string { return "Mouse & keyboard" }
func (p *inputPage) Subtitle() string {
	return "Pointer speed, touchpad, key repeat and keyboard layouts"
}
func (p *inputPage) Icon() *widget.Icon { return ui.IcMouse }
func (p *inputPage) Keywords() string {
	return "mouse touchpad trackpad tap click scroll natural speed sensitivity keyboard repeat delay left handed layout language input method ibus fcitx qwerty azerty dvorak"
}

func (p *inputPage) Show() {
	p.a.loadSettings(
		[]*gToggle{&p.mouseNatural, &p.leftHanded, &p.tap, &p.touchNatural, &p.twoFinger, &p.dwt, &p.repeat},
		[]*gChoice{&p.touchOn},
		[]*gSlider{&p.mouseSpeed, &p.touchSpeed, &p.repeatDelay, &p.repeatRate})
	Async(p.a, func() bool {
		ok, _ := hasTouchpad()
		return ok
	}, func(ok bool) { p.hasTouchpad = ok })
	p.loadLayouts()
}

func (p *inputPage) Tick() {}

// hasTouchpad checks /proc/bus/input/devices for a touchpad.
func hasTouchpad() (bool, error) {
	s := sys.ReadFile("/proc/bus/input/devices")
	for _, l := range strings.Split(s, "\n") {
		if len(l) > 3 && l[:3] == "N: " {
			low := strings.ToLower(l)
			if strings.Contains(low, "touchpad") || strings.Contains(low, "trackpad") || strings.Contains(low, "synaptics") || strings.Contains(low, "glidepoint") {
				return true, nil
			}
		}
	}
	return false, nil
}

func (p *inputPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	speed := func(v float64) string {
		switch {
		case v < -0.6:
			return "Slow"
		case v < -0.2:
			return "Slower"
		case v <= 0.2:
			return "Default"
		case v <= 0.6:
			return "Faster"
		}
		return "Fast"
	}
	p.handleLayouts(gtx)
	if !p.mouseSpeed.ok && !p.repeat.ok && !p.kb.supported {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Empty(gtx, ui.IcMouse, "Not available on this desktop",
				"Mouse and keyboard options are read from GNOME-compatible settings, which this desktop doesn't use.")
		})
	}
	var blocks []W
	if p.mouseSpeed.ok {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Mouse") },
			func(gtx C) D {
				return th.List(gtx,
					a.sliderRow(&p.mouseSpeed, ui.IcMouse, "Pointer speed", speed),
					a.toggleRow(&p.mouseNatural, ui.IcTouchpad, "Natural scrolling", "Content moves in the direction you scroll"),
					a.toggleRow(&p.leftHanded, ui.IcMouse, "Left-handed", "Swap the primary and secondary buttons"),
				)
			})
	}
	if p.hasTouchpad && p.tap.ok {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Touchpad") }, func(gtx C) D {
			return th.List(gtx,
				a.choiceRow(&p.touchOn, ui.IcTouchpad, "Touchpad", ""),
				a.sliderRow(&p.touchSpeed, ui.IcSpeed, "Touchpad speed", speed),
				a.toggleRow(&p.tap, ui.IcTouchpad, "Tap to click", "Tap with one finger instead of pressing"),
				a.toggleRow(&p.touchNatural, ui.IcTouchpad, "Natural scrolling", "Content follows your fingers"),
				a.toggleRow(&p.twoFinger, ui.IcTouchpad, "Two-finger scrolling", ""),
				a.toggleRow(&p.dwt, ui.IcKeyboard, "Disable while typing", "Avoid accidental clicks with your palm"),
			)
		})
	}
	rows := []W{a.toggleRow(&p.repeat, ui.IcKeyboard, "Repeat keys", "Holding a key types it repeatedly")}
	if p.repeat.b.Value {
		rows = append(rows,
			a.sliderRow(&p.repeatDelay, ui.IcTimer, "Delay before repeating", func(v float64) string { return fmt.Sprintf("%.0f ms", v) }),
			a.sliderRow(&p.repeatRate, ui.IcSpeed, "Repeat speed", func(v float64) string { return fmt.Sprintf("%.0f / s", 1000/v) }),
		)
	}
	if p.repeat.ok {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Keyboard") }, func(gtx C) D { return th.List(gtx, rows...) })
	}
	blocks = append(blocks, p.layoutBlocks()...)
	return a.Content(gtx, p, &p.list, nil, blocks...)
}
