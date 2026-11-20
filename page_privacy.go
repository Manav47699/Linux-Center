package main

import (
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// privacyPage collects lock screen, notification and privacy switches.
type privacyPage struct {
	a    *App
	list widget.List

	dnd, lockNotif    gToggle
	lock              gToggle
	lockDelay         gChoice
	location, recent  gToggle
	camera, mic       gToggle
	oldTrash, oldTemp gToggle
	trashAge          gChoice
}

func newPrivacyPage(a *App) Page {
	pr, ss := sys.SchemaPrivacy, sys.SchemaScreensaver
	return &privacyPage{a: a,
		dnd:       gToggle{schema: sys.SchemaNotifications, key: "show-banners", invert: true},
		lockNotif: gToggle{schema: sys.SchemaNotifications, key: "show-in-lock-screen"},
		lock:      gToggle{schema: ss, key: "lock-enabled"},
		lockDelay: gChoice{schema: ss, key: "lock-delay", values: []string{"0", "30", "60", "300", "1800"},
			labels: []string{"Screen off", "30 sec", "1 min", "5 min", "30 min"}},
		location: gToggle{schema: sys.SchemaLocation, key: "enabled"},
		recent:   gToggle{schema: pr, key: "remember-recent-files"},
		camera:   gToggle{schema: pr, key: "disable-camera", invert: true},
		mic:      gToggle{schema: pr, key: "disable-microphone", invert: true},
		oldTrash: gToggle{schema: pr, key: "remove-old-trash-files"},
		oldTemp:  gToggle{schema: pr, key: "remove-old-temp-files"},
		trashAge: gChoice{schema: pr, key: "old-files-age", values: []string{"1", "7", "14", "30"},
			labels: []string{"1 day", "7 days", "14 days", "30 days"}},
	}
}

func (p *privacyPage) Title() string      { return "Privacy & notifications" }
func (p *privacyPage) Subtitle() string   { return "Screen lock, notifications and what apps may access" }
func (p *privacyPage) Icon() *widget.Icon { return ui.IcShield }
func (p *privacyPage) Keywords() string {
	return "privacy security lock screen password notifications do not disturb location camera microphone recent files history trash"
}

func (p *privacyPage) Show() {
	p.a.loadSettings(
		[]*gToggle{&p.dnd, &p.lockNotif, &p.lock, &p.location, &p.recent, &p.camera, &p.mic, &p.oldTrash, &p.oldTemp},
		[]*gChoice{&p.lockDelay, &p.trashAge}, nil)
}

func (p *privacyPage) Tick() {}

func (p *privacyPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if !p.lock.ok && !p.dnd.ok {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Empty(gtx, ui.IcShield, "Not available on this desktop", "These options come from GNOME-compatible settings.")
		})
	}
	lockRows := []W{a.toggleRow(&p.lock, ui.IcLock, "Automatic screen lock", "Ask for your password when the screen turns off")}
	if p.lock.b.Value {
		lockRows = append(lockRows, a.choiceRow(&p.lockDelay, ui.IcTimer, "Lock after", ""))
	}
	trashRows := []W{
		a.toggleRow(&p.oldTrash, ui.IcDelete, "Empty Trash automatically", "Delete files that have been in the Trash for a while"),
		a.toggleRow(&p.oldTemp, ui.IcCache, "Delete old temporary files", ""),
	}
	if p.oldTrash.b.Value || p.oldTemp.b.Value {
		trashRows = append(trashRows, a.choiceRow(&p.trashAge, ui.IcHistory, "Older than", ""))
	}
	blocks := []W{
		func(gtx C) D { return th.Section(gtx, "Notifications") },
		func(gtx C) D {
			return th.List(gtx,
				a.toggleRow(&p.dnd, ui.IcNotifOff, "Do not disturb", "Silence notification pop-ups"),
				a.toggleRow(&p.lockNotif, ui.IcNotif, "Show on lock screen", "Notifications appear while the screen is locked"),
			)
		},
		func(gtx C) D { return th.Section(gtx, "Screen lock") },
		func(gtx C) D { return th.List(gtx, lockRows...) },
		func(gtx C) D { return th.Section(gtx, "App access") },
		func(gtx C) D {
			return th.List(gtx,
				a.toggleRow(&p.location, ui.IcPin, "Location services", "Let apps find out roughly where you are"),
				a.toggleRow(&p.camera, ui.IcVisibility, "Camera", "Allow apps to use the camera"),
				a.toggleRow(&p.mic, ui.IcMic, "Microphone", "Allow apps to use the microphone"),
				a.toggleRow(&p.recent, ui.IcHistory, "Remember recent files", "Show recently used files in apps and the file manager"),
			)
		},
		func(gtx C) D { return th.Section(gtx, "Housekeeping") },
		func(gtx C) D { return th.List(gtx, trashRows...) },
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

// accessibilityPage gathers options that make the desktop easier to use.
type accessibilityPage struct {
	a    *App
	list widget.List

	contrast, reader, keyboard, magnifier, sticky, bounce, locate, animations gToggle
	textScale, cursorSize                                                     gChoice
}

func newAccessibilityPage(a *App) Page {
	ap, kb := "org.gnome.desktop.a11y.applications", "org.gnome.desktop.a11y.keyboard"
	return &accessibilityPage{a: a,
		contrast:   gToggle{schema: "org.gnome.desktop.a11y.interface", key: "high-contrast"},
		reader:     gToggle{schema: ap, key: "screen-reader-enabled"},
		keyboard:   gToggle{schema: ap, key: "screen-keyboard-enabled"},
		magnifier:  gToggle{schema: ap, key: "screen-magnifier-enabled"},
		sticky:     gToggle{schema: kb, key: "stickykeys-enable"},
		bounce:     gToggle{schema: kb, key: "bouncekeys-enable"},
		locate:     gToggle{schema: sys.SchemaInterface, key: "locate-pointer"},
		animations: gToggle{schema: sys.SchemaInterface, key: "enable-animations", invert: true},
		textScale: gChoice{schema: sys.SchemaInterface, key: "text-scaling-factor", values: []string{"1.0", "1.25", "1.5"},
			labels: []string{"Default", "Large", "Larger"}},
		cursorSize: gChoice{schema: sys.SchemaInterface, key: "cursor-size", values: []string{"24", "32", "48", "64", "96"},
			labels: []string{"Default", "Medium", "Large", "Larger", "Largest"}},
	}
}

func (p *accessibilityPage) Title() string { return "Accessibility" }
func (p *accessibilityPage) Subtitle() string {
	return "Make the screen, keyboard and pointer easier to use"
}
func (p *accessibilityPage) Icon() *widget.Icon { return ui.IcAccessibility }
func (p *accessibilityPage) Keywords() string {
	return "accessibility a11y large text high contrast screen reader zoom magnifier on-screen keyboard sticky keys cursor size vision"
}

func (p *accessibilityPage) Show() {
	p.a.loadSettings([]*gToggle{&p.contrast, &p.reader, &p.keyboard, &p.magnifier, &p.sticky, &p.bounce, &p.locate, &p.animations},
		[]*gChoice{&p.textScale, &p.cursorSize}, nil)
}

func (p *accessibilityPage) Tick() {}

func (p *accessibilityPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if !p.contrast.ok && !p.reader.ok {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Empty(gtx, ui.IcAccessibility, "Not available on this desktop", "These options come from GNOME-compatible settings.")
		})
	}
	blocks := []W{
		func(gtx C) D { return th.Section(gtx, "Seeing") },
		func(gtx C) D {
			return th.List(gtx,
				a.choiceRow(&p.textScale, ui.IcText, "Text size", ""),
				a.choiceRow(&p.cursorSize, ui.IcMouse, "Pointer size", ""),
				a.toggleRow(&p.contrast, ui.IcDark, "High contrast", "Stronger outlines and colours"),
				a.toggleRow(&p.animations, ui.IcAnimation, "Reduce motion", "Turn off window and menu animations"),
				a.toggleRow(&p.magnifier, ui.IcSearch, "Zoom", "Magnify part of the screen"),
				a.toggleRow(&p.reader, ui.IcSound, "Screen reader", "Read the screen aloud"),
			)
		},
		func(gtx C) D { return th.Section(gtx, "Typing & pointing") },
		func(gtx C) D {
			return th.List(gtx,
				a.toggleRow(&p.keyboard, ui.IcKeyboard, "On-screen keyboard", "Type with the mouse or a touch screen"),
				a.toggleRow(&p.sticky, ui.IcKeyboard, "Sticky keys", "Press shortcut keys one at a time"),
				a.toggleRow(&p.bounce, ui.IcKeyboard, "Bounce keys", "Ignore quickly repeated key presses"),
				a.toggleRow(&p.locate, ui.IcPin, "Locate pointer", "Press Ctrl to highlight where the pointer is"),
			)
		},
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}
