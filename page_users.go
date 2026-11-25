package main

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type userRow struct {
	u     sys.UserAccount
	click widget.Clickable
}

type usersPage struct {
	a    *App
	list widget.List

	available bool
	loaded    bool
	users     []*userRow
	add       widget.Clickable
	fp        fingerprintUI
}

func newUsersPage(a *App) Page { return &usersPage{a: a} }

func (p *usersPage) Title() string { return "Users" }
func (p *usersPage) Subtitle() string {
	return "Accounts on this computer, who's an administrator, and passwords"
}
func (p *usersPage) Icon() *widget.Icon { return ui.IcPeople }
func (p *usersPage) Keywords() string {
	return "users accounts add user remove user administrator admin standard password login automatic picture avatar family fingerprint fprint biometric"
}

func (p *usersPage) Show() { p.refresh(); p.loadFingerprints() }
func (p *usersPage) Tick() {}

func (p *usersPage) refresh() {
	type st struct {
		ok bool
		u  []sys.UserAccount
	}
	Async(p.a, func() st {
		u, err := sys.UserAccounts()
		return st{err == nil, u}
	}, func(s st) {
		p.loaded, p.available = true, s.ok
		p.users = p.users[:0]
		for _, u := range s.u {
			p.users = append(p.users, &userRow{u: u})
		}
	})
}

func (p *usersPage) all() []sys.UserAccount {
	out := make([]sys.UserAccount, len(p.users))
	for i, r := range p.users {
		out[i] = r.u
	}
	return out
}

func (p *usersPage) avatar(gtx C, u sys.UserAccount, size int) D {
	th := p.a.th
	if u.Icon != "" {
		if img, ok := p.a.images.Get(u.Icon, size*2); ok {
			px := gtx.Dp(unit.Dp(size))
			gtx.Constraints = layout.Exact(image.Pt(px, px))
			defer clip.Ellipse{Max: image.Pt(px, px)}.Push(gtx.Ops).Pop()
			return widget.Image{Src: img, Fit: widget.Cover, Scale: 1}.Layout(gtx)
		}
	}
	return th.LetterTile(gtx, u.Title(), unit.Dp(size))
}

func (p *usersPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	if p.add.Clicked(gtx) {
		p.addDialog()
	}
	p.handleFingerprints(gtx)
	for _, r := range p.users {
		if r.click.Clicked(gtx) {
			p.userDialog(r.u)
		}
	}
	if !p.loaded {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D { return th.Loading(gtx, "Loading accounts…") })
	}
	if !p.available {
		return a.Content(gtx, p, &p.list, nil, func(gtx C) D {
			return th.Empty(gtx, ui.IcPeople, "Accounts can't be managed here",
				"Linux Centre uses the AccountsService system service, which isn't running on this computer.")
		})
	}
	action := th.Button(&p.add, "Add user", ui.Primary).WithIcon(ui.IcPersonAdd).Layout
	blocks := []W{
		func(gtx C) D { return th.Section(gtx, "Accounts") },
		func(gtx C) D {
			rows := make([]W, len(p.users))
			for i, r := range p.users {
				r := r
				rows[i] = func(gtx C) D {
					u := r.u
					var sub []string
					if u.Current {
						sub = append(sub, "You")
					}
					sub = append(sub, u.Name)
					if u.AutoLogin {
						sub = append(sub, "logs in automatically")
					}
					switch {
					case u.Locked:
						sub = append(sub, "disabled")
					case u.PasswordMode == 1:
						sub = append(sub, "chooses a password at first login")
					}
					badge := func(gtx C) D { return th.Badge(gtx, "Standard", th.P.TextMuted, th.P.SurfaceAlt) }
					if u.Admin {
						badge = func(gtx C) D { return th.Badge(gtx, "Administrator", th.P.Accent, th.P.AccentSoft) }
					}
					return th.Row(gtx, ui.Row{Leading: func(gtx C) D { return p.avatar(gtx, u, 40) },
						Title: u.Title(), Subtitle: strings.Join(sub, " · "), Click: &r.click, Chevron: true, Trailing: badge})
				}
			}
			return th.List(gtx, rows...)
		},
		func(gtx C) D {
			return layout.Inset{Top: ui.S3}.Layout(gtx, th.Muted("Administrators can install software, change system settings and see other people's files. Give it only to people you trust.").Layout)
		},
	}
	blocks = append(blocks, p.fingerprintBlocks()...)
	return a.Content(gtx, p, &p.list, action, blocks...)
}

func (p *usersPage) userDialog(u sys.UserAccount) {
	a := p.a
	var name, pass widget.Editor
	name.SingleLine, pass.SingleLine = true, true
	pass.Mask = '•'
	name.SetText(u.RealName)
	var typeSeg ui.Segmented
	auto := widget.Bool{Value: u.AutoLogin}
	var saveName, setPass, pic, remove widget.Clickable
	all := p.all()
	sel := 0
	if u.Admin {
		sel = 1
	}
	var d *ui.Dialog
	done := func(error) { p.refresh() }
	d = &ui.Dialog{Title: u.Title(), ConfirmText: "Done", CancelText: "-", Width: 560, OnConfirm: func() bool { return true }}
	d.Body = func(gtx C) D {
		th := a.th
		if saveName.Clicked(gtx) {
			n := name.Text()
			a.Do("Name changed", func() error { return sys.SetUserRealName(u, n) }, done)
		}
		if i, ok := typeSeg.Update(gtx); ok && i != sel {
			admin := i == 1
			prev := sel
			sel = i
			a.Do("Account type changed", func() error { return sys.SetUserAdmin(u, admin, all) }, func(err error) {
				if err != nil {
					sel = prev
				}
				done(err)
			})
		}
		if auto.Update(gtx) {
			on := auto.Value
			a.Do("", func() error { return sys.SetUserAutoLogin(u, on) }, done)
		}
		if setPass.Clicked(gtx) {
			pw := pass.Text()
			a.Do("Password changed", func() error { return sys.SetUserPassword(u, pw) }, func(err error) {
				if err == nil {
					pass.SetText("")
				}
				done(err)
			})
		}
		if pic.Clicked(gtx) {
			Async(a, func() error {
				path, err := sys.PickFile("Choose a picture", "Images", []string{"*.jpg", "*.jpeg", "*.png", "*.webp"})
				if err != nil {
					if err == sys.ErrNoFileChosen {
						return nil
					}
					return err
				}
				return sys.SetUserIcon(u, path)
			}, func(err error) {
				if err != nil {
					a.Error(err)
				}
				done(err)
			})
		}
		if remove.Clicked(gtx) {
			a.ov.Close(d)
			p.removeDialog(u, all)
		}
		rows := []W{
			func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcPerson, Title: "Full name",
					Below: func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D { return th.Field(gtx, &name, "Full name", ui.IcEdit) }),
							layout.Rigid(ui.Spacer(8, 0)),
							layout.Rigid(th.Button(&saveName, "Save", ui.Secondary).Layout))
					}})
			},
			func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcShield, Title: "Account type",
					Below: func(gtx C) D { return th.Segmented(gtx, &typeSeg, []string{"Standard", "Administrator"}, sel) }})
			},
			func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcLockOpen, Title: "Log in automatically",
					Subtitle: "Skips the password at startup. Anyone who turns on the computer gets this account", Wrap: true,
					Trailing: func(gtx C) D { return th.Switch(gtx, &auto) }})
			},
			func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcLock, Title: "Password",
					Below: func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D { return th.Field(gtx, &pass, "New password", ui.IcLock) }),
							layout.Rigid(ui.Spacer(8, 0)),
							layout.Rigid(th.Button(&setPass, "Change", ui.Secondary).Layout))
					}})
			},
			func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcImage, Title: "Picture", Click: &pic, Chevron: true})
			},
		}
		if !u.Current {
			rows = append(rows, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcDelete, Title: "Remove this account", Danger: true, Click: &remove})
			})
		}
		return th.List(gtx, rows...)
	}
	a.Dialog(d)
}

func (p *usersPage) removeDialog(u sys.UserAccount, all []sys.UserAccount) {
	a := p.a
	keep := widget.Bool{Value: true}
	d := &ui.Dialog{Title: "Remove " + u.Title() + "?", Danger: true, ConfirmText: "Remove",
		Message: "They won't be able to log in any more."}
	d.Body = func(gtx C) D {
		keep.Update(gtx)
		return a.th.Row(gtx, ui.Row{Title: "Keep their files", Subtitle: "Their home folder stays in /home, so nothing is lost", Wrap: true,
			Trailing: func(gtx C) D { return a.th.Switch(gtx, &keep) }})
	}
	d.OnConfirm = func() bool {
		removeFiles := !keep.Value
		a.Do(u.Title()+" removed", func() error { return sys.DeleteUser(u, removeFiles, all) }, func(error) { p.refresh() })
		return true
	}
	a.Dialog(d)
}

func (p *usersPage) addDialog() {
	a := p.a
	var full, login, pass widget.Editor
	full.SingleLine, login.SingleLine, pass.SingleLine = true, true, true
	pass.Mask = '•'
	var typeSeg, passSeg ui.Segmented
	typ, pmode := 0, 0
	loginEdited := false
	lastFull := ""
	focused := false
	d := &ui.Dialog{Title: "Add a user", ConfirmText: "Add", Width: 520}
	d.Body = func(gtx C) D {
		th := a.th
		if !focused {
			gtx.Execute(keyFocus(&full))
			focused = true
		}
		if full.Text() != lastFull {
			lastFull = full.Text()
			if !loginEdited {
				login.SetText(sys.LoginNameFor(lastFull))
			}
		}
		for {
			ev, ok := login.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.ChangeEvent); ok && login.Text() != sys.LoginNameFor(lastFull) {
				loginEdited = true
			}
		}
		if i, ok := typeSeg.Update(gtx); ok {
			typ = i
		}
		if i, ok := passSeg.Update(gtx); ok {
			pmode = i
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return th.Field(gtx, &full, "Full name", ui.IcPerson) }),
			layout.Rigid(ui.Spacer(0, 8)),
			layout.Rigid(func(gtx C) D { return th.Field(gtx, &login, "Login name", ui.IcPerson) }),
			layout.Rigid(ui.Spacer(0, 12)),
			layout.Rigid(func(gtx C) D { return th.Segmented(gtx, &typeSeg, []string{"Standard", "Administrator"}, typ) }),
			layout.Rigid(ui.Spacer(0, 12)),
			layout.Rigid(func(gtx C) D {
				return th.Segmented(gtx, &passSeg, []string{"They choose a password at first login", "Set a password now"}, pmode)
			}),
			layout.Rigid(func(gtx C) D {
				if pmode == 0 {
					return D{}
				}
				return layout.Inset{Top: ui.S2}.Layout(gtx, func(gtx C) D { return th.Field(gtx, &pass, "Password", ui.IcLock) })
			}),
		)
	}
	d.OnConfirm = func() bool {
		name, lg := strings.TrimSpace(full.Text()), strings.TrimSpace(login.Text())
		if name == "" || lg == "" {
			a.Error(errText("Enter a full name and a login name"))
			return false
		}
		pw := ""
		if pmode == 1 {
			pw = pass.Text()
		}
		admin := typ == 1
		a.Do(name+" can now log in", func() error { return sys.CreateUser(name, lg, admin, pw) }, func(error) { p.refresh() })
		return true
	}
	a.Dialog(d)
}

type errText string

func (e errText) Error() string { return string(e) }
