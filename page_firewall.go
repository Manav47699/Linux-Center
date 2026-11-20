package main

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// firewallPage switches the firewall on or off and manages which ports
// other devices may connect to, through ufw or firewalld.
type firewallPage struct {
	a    *App
	list widget.List

	loaded, loading bool
	st              sys.FirewallState
	busy            bool

	enabled widget.Bool
	unlock  widget.Clickable
	port    widget.Editor
	allow   widget.Clickable
	remove  []widget.Clickable
	presets []firewallPreset
}

type firewallPreset struct {
	title, subtitle string
	ports           []string // ufw spelling; converted for firewalld
	btn             widget.Clickable
}

func newFirewallPage(a *App) Page {
	p := &firewallPage{a: a}
	p.port.SingleLine = true
	p.port.Submit = true
	p.presets = []firewallPreset{
		{title: "Remote login (SSH)", subtitle: "Port 22/tcp", ports: []string{"22/tcp"}},
		{title: "Phone link (KDE Connect, GSConnect)", subtitle: "Ports 1714–1764, TCP and UDP",
			ports: []string{"1714:1764/tcp", "1714:1764/udp"}},
		{title: "Web server", subtitle: "Ports 80 and 443/tcp", ports: []string{"80/tcp", "443/tcp"}},
	}
	return p
}

func (p *firewallPage) Title() string { return "Firewall" }
func (p *firewallPage) Subtitle() string {
	return "Control which devices on the network can connect to you"
}
func (p *firewallPage) Icon() *widget.Icon { return ui.IcFirewall }
func (p *firewallPage) Keywords() string {
	return "firewall ufw firewalld security network ports block allow incoming ssh protect"
}

func (p *firewallPage) Show() { p.reload() }
func (p *firewallPage) Tick() {}

func (p *firewallPage) reload() {
	if p.loading {
		return
	}
	p.loading = true
	Async(p.a, sys.ReadFirewall, func(st sys.FirewallState) {
		p.loading, p.loaded = false, true
		p.st = st
		if !p.busy {
			p.enabled.Value = st.Enabled
		}
		p.remove = make([]widget.Clickable, len(st.Rules))
	})
}

// run performs a privileged firewall change and refreshes the page.
func (p *firewallPage) run(success string, work func() error) {
	p.busy = true
	p.a.Do(success, work, func(error) {
		p.busy = false
		p.reload()
	})
}

func (p *firewallPage) addPort(text string) {
	kind := p.st.Kind
	port, err := sys.ParsePort(kind, text)
	if err != nil {
		p.a.Error(err)
		return
	}
	p.port.SetText("")
	p.run("Port "+port+" is now open", func() error { return sys.AllowPort(kind, port) })
}

func (p *firewallPage) handle(gtx C) {
	kind := p.st.Kind
	if p.enabled.Update(gtx) && !p.busy {
		on := p.enabled.Value
		msg := "Firewall turned off"
		if on {
			msg = "Firewall turned on"
		}
		p.run(msg, func() error { return sys.SetFirewallEnabled(kind, on) })
	}
	if p.unlock.Clicked(gtx) {
		p.run("", sys.UnlockFirewallRules)
	}
	for {
		ev, ok := p.port.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok && !p.busy {
			p.addPort(p.port.Text())
		}
	}
	if p.allow.Clicked(gtx) && !p.busy {
		p.addPort(p.port.Text())
	}
	for i := range p.presets {
		pr := &p.presets[i]
		if pr.btn.Clicked(gtx) && !p.busy {
			p.run(pr.title+" allowed", func() error {
				for _, raw := range pr.ports {
					port, err := sys.ParsePort(kind, raw)
					if err != nil {
						return err
					}
					if err := sys.AllowPort(kind, port); err != nil {
						return err
					}
				}
				return nil
			})
		}
	}
	for i := range p.remove {
		if p.remove[i].Clicked(gtx) && !p.busy && i < len(p.st.Rules) {
			r := p.st.Rules[i]
			p.a.Confirm("Remove this rule?", r.Label, "Remove", true, func() {
				p.run("Rule removed", func() error { return sys.RemoveFirewallRule(kind, r) })
			})
		}
	}
}

func (p *firewallPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Checking the firewall…") })
	}
	if p.st.Kind == sys.FirewallNone {
		msg := "Install ufw or firewalld from your software centre to protect this computer on public networks."
		if hint := sys.FirewallInstallHint(); hint != "" {
			msg += " In a terminal: " + hint
		}
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Card(gtx, func(gtx C) D { return th.Empty(gtx, ui.IcFirewall, "No firewall installed", msg) })
		})
	}
	p.handle(gtx)

	name := "ufw"
	if p.st.Kind == sys.FirewallFirewalld {
		name = "firewalld"
		if p.st.Zone != "" {
			name += " · zone " + p.st.Zone
		}
	}
	status := func(gtx C) D {
		sub := "Off: apps on this computer can accept connections from anyone on the network"
		col := th.P.Warning
		if p.st.Enabled {
			sub = "On: other devices can only reach the services you allow below"
			col = th.P.Success
		}
		return th.List(gtx, func(gtx C) D {
			return th.Row(gtx, ui.Row{Icon: ui.IcFirewall, IconColor: col, Title: "Firewall", Subtitle: sub + " (" + name + ")", Wrap: true,
				Trailing: func(gtx C) D {
					if p.busy {
						return th.Spinner(gtx, 24)
					}
					return th.Switch(gtx, &p.enabled)
				}})
		})
	}
	blocks := []W{func(gtx C) D { return layout.Inset{Top: ui.S4}.Layout(gtx, status) }}
	if p.st.Enabled && p.st.Incoming != "" {
		policy := map[string]string{
			"deny":   "Blocked unless allowed below",
			"reject": "Refused unless allowed below",
			"allow":  "Allowed (the firewall isn't blocking anything)",
		}[p.st.Incoming]
		blocks = append(blocks, func(gtx C) D {
			return layout.Inset{Top: ui.S3}.Layout(gtx, func(gtx C) D {
				return th.List(gtx, func(gtx C) D {
					return th.Row(gtx, ui.Row{Icon: ui.IcArrowDown, Title: "New incoming connections", Subtitle: policy, Wrap: true})
				})
			})
		})
	}

	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Allowed") })
	switch {
	case !p.st.RulesKnown && p.st.Kind == sys.FirewallUFW:
		blocks = append(blocks, func(gtx C) D {
			return th.List(gtx, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcLock, Title: "Rules are private", Wrap: true,
					Subtitle: "ufw only shows its rules to an administrator.",
					Trailing: th.Button(&p.unlock, "Show rules", ui.Secondary).WithSmall().Layout})
			})
		})
	case !p.st.RulesKnown:
		blocks = append(blocks, func(gtx C) D {
			return th.Card(gtx, func(gtx C) D {
				return th.Empty(gtx, ui.IcFirewall, "Turn the firewall on to see its rules", "")
			})
		})
	case len(p.st.Rules) == 0:
		blocks = append(blocks, func(gtx C) D {
			return th.Card(gtx, func(gtx C) D {
				return th.Empty(gtx, ui.IcCheckCircle, "Nothing is allowed in", "That's the safest setup for a laptop or desktop.")
			})
		})
	default:
		blocks = append(blocks, func(gtx C) D {
			rows := make([]W, len(p.st.Rules))
			for i, r := range p.st.Rules {
				i, r := i, r
				rows[i] = func(gtx C) D {
					ic := ui.IcLink
					if r.Kind == "service" {
						ic = ui.IcServices
					}
					return th.Row(gtx, ui.Row{Icon: ic, Title: r.Label, Trailing: func(gtx C) D {
						if i >= len(p.remove) {
							return D{}
						}
						return th.IconButton(gtx, &p.remove[i], ui.IcDelete, 32, th.P.TextMuted)
					}})
				}
			}
			return th.List(gtx, rows...)
		})
	}

	blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Allow something in") }, func(gtx C) D {
		rows := []W{func(gtx C) D {
			return layout.UniformInset(ui.S4).Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return th.Field(gtx, &p.port, "Port, e.g. 8080/tcp", ui.IcLink) }),
					layout.Rigid(ui.Spacer(10, 0)),
					layout.Rigid(th.Button(&p.allow, "Allow", ui.Primary).WithDisabled(p.busy || strings.TrimSpace(p.port.Text()) == "").Layout),
				)
			})
		}}
		for i := range p.presets {
			pr := &p.presets[i]
			rows = append(rows, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcAdd, Title: pr.title, Subtitle: pr.subtitle,
					Trailing: th.Button(&pr.btn, "Allow", ui.Secondary).WithSmall().WithDisabled(p.busy).Layout})
			})
		}
		return th.List(gtx, rows...)
	})
	return a.Content(gtx, p, &p.list, nil, blocks...)
}
