package main

import (
	"fmt"
	"image"
	"io"
	"strings"
	"syscall"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type aboutPage struct {
	a    *App
	list widget.List

	info               sys.SystemInfo
	loaded             bool
	diskTotal          uint64
	rename, copy, menu widget.Clickable
	integrated         bool
	unlock             widget.Clickable
}

func newAboutPage(a *App) Page { return &aboutPage{a: a} }

func (p *aboutPage) Title() string      { return "About" }
func (p *aboutPage) Subtitle() string   { return "Your computer's hardware and software" }
func (p *aboutPage) Icon() *widget.Icon { return ui.IcInfo }
func (p *aboutPage) Keywords() string {
	return "about system info specs hardware cpu gpu ram kernel version os name hostname rename device"
}

func (p *aboutPage) Show() {
	type st struct {
		info  sys.SystemInfo
		disk  uint64
		integ bool
	}
	Async(p.a, func() st {
		var s syscall.Statfs_t
		var total uint64
		if syscall.Statfs("/", &s) == nil {
			total = s.Blocks * uint64(s.Bsize)
		}
		return st{sys.LoadSystemInfo(), total, sys.IsIntegrated()}
	}, func(s st) {
		p.loaded = true
		p.info, p.diskTotal, p.integrated = s.info, s.disk, s.integ
	})
}

func (p *aboutPage) Tick() {}

func (p *aboutPage) summary() string {
	i := p.info
	var b strings.Builder
	w := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "%s: %s\n", k, v)
		}
	}
	w("Device name", i.Hostname)
	w("Model", strings.TrimSpace(i.Vendor+" "+i.Model))
	w("Processor", fmt.Sprintf("%s (%d threads)", i.CPU, i.Cores))
	w("Memory", sys.HumanBytes(i.MemTotal))
	w("Graphics", strings.Join(i.GPUs, ", "))
	w("Disk", sys.HumanBytes(p.diskTotal))
	w("Firmware", i.BIOS)
	w("OS", i.OS)
	w("Kernel", i.Kernel)
	w("Desktop", strings.TrimSpace(i.Desktop+" "+i.ShellVer))
	w("Windowing", i.Session)
	w("Architecture", i.Arch)
	return b.String()
}

func (p *aboutPage) renameDialog() {
	var ed widget.Editor
	ed.SingleLine = true
	ed.SetText(p.info.Hostname)
	focused := false
	d := &ui.Dialog{Title: "Rename this computer", Message: "Other devices on your network and over Bluetooth will see this name.", ConfirmText: "Rename"}
	d.Body = func(gtx C) D {
		if !focused {
			gtx.Execute(keyFocus(&ed))
			focused = true
		}
		return p.a.th.Field(gtx, &ed, "Device name", ui.IcLaptop)
	}
	d.OnConfirm = func() bool {
		name := strings.TrimSpace(ed.Text())
		if name == "" {
			return false
		}
		p.a.Do("Computer renamed to "+name, func() error { return sys.SetHostname(name) }, func(err error) {
			if err == nil {
				p.info.Hostname = name
			}
		})
		return true
	}
	p.a.Dialog(d)
}

func (p *aboutPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if p.rename.Clicked(gtx) {
		p.renameDialog()
	}
	if p.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(p.summary()))})
		a.Toast("System details copied")
	}
	if p.menu.Clicked(gtx) {
		if p.integrated {
			a.Do("Removed from the app menu", sys.RemoveIntegration, func(err error) { p.integrated = err != nil })
		} else {
			a.Do("Added to the app menu", func() error { return sys.Integrate(iconPNG) }, func(err error) { p.integrated = err == nil })
		}
		a.cfg.MenuPromptDone = true
		a.cfg.save()
	}
	if p.unlock.Clicked(gtx) {
		a.Do("Administrator actions unlocked for this session", func() error { _, err := sys.RunRoot("true"); return err }, nil)
	}
	i := p.info
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Collecting system details…") })
	}
	ic := ui.IcComputer
	if i.IsLaptop {
		ic = ui.IcLaptop
	}
	blocks := []W{
		func(gtx C) D {
			return layout.Inset{Top: ui.S4}.Layout(gtx, func(gtx C) D {
				return th.List(gtx, func(gtx C) D {
					return th.Row(gtx, ui.Row{Leading: func(gtx C) D { return th.IconTile(gtx, ic, th.P.Accent, 44) },
						Title: i.Hostname, Subtitle: "Device name", Click: &p.rename,
						Trailing: func(gtx C) D { return ui.Icon(gtx, ui.IcEdit, 18, th.P.TextMuted) }})
				})
			})
		},
		func(gtx C) D {
			return th.SectionWith(gtx, "Hardware", th.Button(&p.copy, "Copy details", ui.Ghost).WithIcon(ui.IcCopy).WithSmall().Layout)
		},
		func(gtx C) D {
			gpus := strings.Join(i.GPUs, ", ")
			return th.List(gtx,
				infoRow(th, "Model", strings.TrimSpace(i.Vendor+" "+i.Model)),
				infoRow(th, "Processor", fmt.Sprintf("%s · %d threads", i.CPU, i.Cores)),
				infoRow(th, "Memory", sys.HumanBytes(i.MemTotal)),
				infoRow(th, "Graphics", gpus),
				infoRow(th, "System disk", sys.HumanBytes(p.diskTotal)),
				infoRow(th, "Firmware", i.BIOS),
			)
		},
		func(gtx C) D { return th.Section(gtx, "Software") },
		func(gtx C) D {
			win := map[string]string{"wayland": "Wayland", "x11": "X11"}[i.Session]
			return th.List(gtx,
				infoRow(th, "Operating system", i.OS),
				infoRow(th, "Desktop", strings.TrimSpace(i.Desktop+" "+i.ShellVer)),
				infoRow(th, "Windowing system", win),
				infoRow(th, "Kernel", i.Kernel),
				infoRow(th, "Architecture", i.Arch),
			)
		},
		func(gtx C) D { return th.Section(gtx, "Linux Centre") },
		func(gtx C) D {
			menuLabel, menuSub := "Add to app menu", "Show Linux Centre in your launcher"
			if p.integrated {
				menuLabel, menuSub = "Remove from app menu", "Linux Centre is in your launcher"
			}
			adminSub := "Asks for your password once, then remembers it until you close the app"
			if sys.RootUnlocked() {
				adminSub = "Unlocked for this session"
			}
			return th.List(gtx,
				func(gtx C) D {
					return th.Row(gtx, ui.Row{Leading: func(gtx C) D {
						px := gtx.Dp(36)
						gtx.Constraints = layout.Exact(image.Pt(px, px))
						return widget.Image{Src: a.logo, Fit: widget.Contain, Scale: 1}.Layout(gtx)
					}, Title: "Linux Centre " + version, Subtitle: "One place to control your Linux computer"})
				},
				func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcApps, Title: menuLabel, Subtitle: menuSub, Click: &p.menu, Chevron: true})
				},
				func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcLockOpen, Title: "Administrator actions", Subtitle: adminSub, Click: &p.unlock, Wrap: true,
						Trailing: func(gtx C) D {
							if sys.RootUnlocked() {
								return th.Badge(gtx, "Unlocked", th.P.Success, ui.WithAlpha(th.P.Success, 0x22))
							}
							return th.Badge(gtx, "Locked", th.P.TextMuted, th.P.SurfaceAlt)
						}})
				},
			)
		},
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}
