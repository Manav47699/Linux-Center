package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type volRow struct {
	v                  sys.Volume
	open, mount, eject widget.Clickable
	busy               bool
}

type cleanRow struct {
	t     sys.CleanupTask
	clean widget.Clickable
	busy  bool
	done  bool
}

type entryRow struct {
	node   *sys.DirNode  // set for folders
	file   sys.FileEntry // set for files
	click  widget.Clickable
	del    widget.Clickable
	reveal widget.Clickable
}

type storagePage struct {
	a    *App
	list widget.List

	vols       []*volRow
	volsLoaded bool
	health     driveHealthState

	scanner   *sys.Scanner
	result    *sys.ScanResult
	scanning  bool
	scanErr   error
	scannedAt time.Time
	rescan    widget.Clickable

	cleanups     []*cleanRow
	cleanLoading bool
	cleanLoaded  bool

	rows       map[any]*entryRow
	browse     *sys.DirNode
	browseList widget.List
	files      []sys.FileEntry
	filesFor   *sys.DirNode
	back       widget.Clickable
	browseAll  widget.Clickable
	openDir    widget.Clickable
	largest    []*entryRow
}

func newStoragePage(a *App) Page { return &storagePage{a: a, rows: map[any]*entryRow{}} }

func (p *storagePage) Title() string      { return "Storage" }
func (p *storagePage) Subtitle() string   { return "See what's using space and free it up" }
func (p *storagePage) Icon() *widget.Icon { return ui.IcStorage }
func (p *storagePage) Keywords() string {
	return "disk space drive usage clean cleanup cache trash delete large files folders usb eject mount partition health smart nvme ssd wear self-test"
}

func (p *storagePage) Show() {
	p.loadVolumes()
	p.loadHealth()
	if p.result == nil && !p.scanning {
		p.startScan()
	}
	if !p.cleanLoaded && !p.cleanLoading {
		p.loadCleanups()
	}
}

func (p *storagePage) Tick() {
	p.tickHealth()
	if p.scanning {
		p.a.invalidate() // progress counters
	}
}

func (p *storagePage) loadVolumes() {
	Async(p.a, sys.Volumes, func(vs []sys.Volume) {
		p.volsLoaded = true
		old := map[string]*volRow{}
		for _, r := range p.vols {
			old[r.v.Device+r.v.Mount] = r
		}
		p.vols = p.vols[:0]
		for _, v := range vs {
			r := old[v.Device+v.Mount]
			if r == nil {
				r = &volRow{}
			}
			r.v = v
			p.vols = append(p.vols, r)
		}
	})
}

func (p *storagePage) startScan() {
	home, _ := os.UserHomeDir()
	p.scanner = &sys.Scanner{}
	p.scanning = true
	p.scanErr = nil
	sc := p.scanner
	type res struct {
		r   *sys.ScanResult
		err error
	}
	Async(p.a, func() res { r, err := sc.Scan(home); return res{r, err} }, func(r res) {
		if sc != p.scanner {
			return
		}
		p.scanning = false
		p.scanErr = r.err
		if r.r != nil {
			p.result = r.r
			p.scannedAt = time.Now()
			p.browse = nil
			p.rows = map[any]*entryRow{}
			p.largest = nil
			for _, f := range r.r.Largest {
				p.largest = append(p.largest, &entryRow{file: f})
			}
		}
	})
}

func (p *storagePage) loadCleanups() {
	p.cleanLoading = true
	Async(p.a, sys.CleanupTasks, func(ts []sys.CleanupTask) {
		p.cleanLoading, p.cleanLoaded = false, true
		p.cleanups = nil
		for _, t := range ts {
			p.cleanups = append(p.cleanups, &cleanRow{t: t})
		}
	})
}

func (p *storagePage) row(key any) *entryRow {
	r := p.rows[key]
	if r == nil {
		r = &entryRow{}
		p.rows[key] = r
	}
	return r
}

var categoryIcons = [sys.NumCategories]*widget.Icon{ui.IcApps, ui.IcImage, ui.IcMovie, ui.IcMusic, ui.IcDoc, ui.IcArchive, ui.IcCode, ui.IcCache, ui.IcDelete, ui.IcFile}

func (p *storagePage) catColor(c sys.Category) colorT {
	th := p.a.th
	switch c {
	case sys.CatCache:
		return th.P.Warning
	case sys.CatTrash:
		return th.P.Danger
	case sys.CatOther:
		return th.P.Chart[7]
	}
	return th.P.Chart[int(c)%7]
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

func (p *storagePage) confirmDelete(path string, size uint64, onDone func(permanent bool)) {
	var perm widget.Bool
	name := filepath.Base(path)
	d := &ui.Dialog{
		Title:       "Delete “" + name + "”?",
		Message:     fmt.Sprintf("%s · %s", sys.HumanBytes(size), path),
		ConfirmText: "Delete",
		Danger:      true,
	}
	d.Body = func(gtx C) D {
		th := p.a.th
		perm.Update(gtx)
		sub := "You can restore it from the Trash later."
		if perm.Value {
			sub = "This can't be undone."
		}
		return th.Card(gtx, func(gtx C) D {
			return th.Row(gtx, ui.Row{Title: "Delete permanently", Subtitle: sub, Wrap: true,
				Trailing: func(gtx C) D { return th.Switch(gtx, &perm) }})
		})
	}
	d.OnConfirm = func() bool {
		permanent := perm.Value
		p.a.Do("", func() error {
			if permanent {
				return sys.DeletePermanently(path)
			}
			return sys.MoveToTrash(path)
		}, func(err error) {
			if err != nil {
				return
			}
			if permanent {
				p.a.Toast(name + " deleted · " + sys.HumanBytes(size) + " freed")
			} else {
				p.a.Toast(name + " moved to Trash. Empty the Trash to free the space.")
			}
			onDone(permanent)
			p.loadVolumes()
			p.loadCleanups()
		})
		return true
	}
	p.a.Dialog(d)
}

// removeFileSize subtracts a deleted file from its ancestors in the tree.
func (p *storagePage) removeFileSize(path string, size uint64) {
	if p.result == nil {
		return
	}
	dir := filepath.Dir(path)
	n := p.findNode(dir)
	for a := n; a != nil; a = a.Parent {
		if a.Size >= size {
			a.Size -= size
		}
	}
}

func (p *storagePage) findNode(path string) *sys.DirNode {
	if p.result == nil {
		return nil
	}
	root := p.result.Root
	rel, err := filepath.Rel(root.Name, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return nil
	}
	n := root
	if rel == "." {
		return n
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		var next *sys.DirNode
		for _, c := range n.Children {
			if c.Name == part {
				next = c
				break
			}
		}
		if next == nil {
			return n
		}
		n = next
	}
	return n
}

func (p *storagePage) enter(n *sys.DirNode) {
	p.browse = n
	p.browseList.Position = layout.Position{}
	p.files = nil
	p.filesFor = n
	path := n.Path()
	Async(p.a, func() []sys.FileEntry { return sys.DirFiles(path, 300) }, func(fs []sys.FileEntry) {
		if p.filesFor == n {
			p.files = fs
		}
	})
}

func (p *storagePage) handle(gtx C) {
	a := p.a
	p.handleHealth(gtx)
	if p.rescan.Clicked(gtx) && !p.scanning {
		p.startScan()
		p.loadCleanups()
		p.loadVolumes()
	}
	for _, r := range p.vols {
		r := r
		v := r.v
		if r.open.Clicked(gtx) {
			a.Do("", func() error { return sys.OpenPath(v.Mount) }, nil)
		}
		if r.mount.Clicked(gtx) && !r.busy {
			r.busy = true
			a.Do(v.Label+" mounted", func() error { _, err := sys.MountVolume(v.Device); return err }, func(error) { r.busy = false; p.loadVolumes() })
		}
		if r.eject.Clicked(gtx) && !r.busy {
			r.busy = true
			a.Do("It's now safe to remove "+v.Label, func() error { return sys.EjectVolume(v.Device, v.Parent) }, func(error) { r.busy = false; p.loadVolumes() })
		}
	}
	for _, c := range p.cleanups {
		c := c
		if c.clean.Clicked(gtx) && !c.busy {
			run := func() {
				c.busy = true
				a.Do("", c.t.Run, func(err error) {
					c.busy = false
					if err == nil {
						c.done = true
						if c.t.SizeKnown && c.t.Size > 0 {
							a.Toast(c.t.Title + " cleaned · " + sys.HumanBytes(c.t.Size) + " freed")
						} else {
							a.Toast(c.t.Title + " cleaned")
						}
						p.loadVolumes()
					}
				})
			}
			if c.t.ID == "cache" || c.t.ID == "trash" {
				msg := "Apps may start a little slower the first time while they rebuild their cache."
				if c.t.ID == "cache" {
					msg += p.cacheBreakdown()
				}
				if c.t.ID == "trash" {
					msg = "Everything in the Trash will be permanently deleted."
				}
				a.Confirm("Clean "+strings.ToLower(c.t.Title)+"?", msg, "Clean", c.t.ID == "trash", run)
			} else {
				run()
			}
		}
	}
	if p.back.Clicked(gtx) && p.browse != nil {
		if p.browse.Parent != nil {
			p.enter(p.browse.Parent)
		} else {
			p.browse = nil
		}
	}
	if p.browseAll.Clicked(gtx) && p.result != nil {
		p.enter(p.result.Root)
	}
	if p.openDir.Clicked(gtx) && p.browse != nil {
		path := p.browse.Path()
		a.Do("", func() error { return sys.OpenPath(path) }, nil)
	}
	// Folder and file rows.
	for key, r := range p.rows {
		r := r
		if r.click.Clicked(gtx) {
			if r.node != nil {
				p.enter(r.node)
			} else {
				path := r.file.Path
				a.Do("", func() error { return sys.OpenPath(path) }, nil)
			}
		}
		if r.reveal.Clicked(gtx) {
			path := r.file.Path
			a.Do("", func() error { return sys.RevealPath(path) }, nil)
		}
		if r.del.Clicked(gtx) {
			if r.node != nil {
				n := r.node
				p.confirmDelete(n.Path(), n.Size, func(bool) {
					n.Remove()
					delete(p.rows, key)
				})
			} else {
				f := r.file
				p.confirmDelete(f.Path, f.Size, func(bool) {
					p.removeFileSize(f.Path, f.Size)
					delete(p.rows, key)
					p.files = removeFile(p.files, f.Path)
					p.largest = removeLargest(p.largest, f.Path)
				})
			}
		}
	}
	for _, r := range p.largest {
		r := r
		if r.reveal.Clicked(gtx) {
			path := r.file.Path
			a.Do("", func() error { return sys.RevealPath(path) }, nil)
		}
		if r.click.Clicked(gtx) {
			path := r.file.Path
			a.Do("", func() error { return sys.OpenPath(path) }, nil)
		}
		if r.del.Clicked(gtx) {
			f := r.file
			p.confirmDelete(f.Path, f.Size, func(bool) {
				p.removeFileSize(f.Path, f.Size)
				p.largest = removeLargest(p.largest, f.Path)
				p.files = removeFile(p.files, f.Path)
			})
		}
	}
}

// cacheBreakdown names the biggest things inside ~/.cache so nobody wipes
// a large download cache (models, SDKs) without realising it.
func (p *storagePage) cacheBreakdown() string {
	home, _ := os.UserHomeDir()
	n := p.findNode(filepath.Join(home, ".cache"))
	if n == nil || n.Name != ".cache" || len(n.Children) == 0 {
		return ""
	}
	var parts []string
	for _, c := range n.Children[:min(5, len(n.Children))] {
		parts = append(parts, fmt.Sprintf("%s (%s)", c.Name, sys.HumanBytes(c.Size)))
	}
	return "\n\nLargest items: " + strings.Join(parts, ", ") + ". If you'd rather keep some, open “Browse all folders” → .cache and delete individual folders instead."
}

func removeFile(fs []sys.FileEntry, path string) []sys.FileEntry {
	out := fs[:0]
	for _, f := range fs {
		if f.Path != path {
			out = append(out, f)
		}
	}
	return out
}

func removeLargest(rs []*entryRow, path string) []*entryRow {
	out := rs[:0]
	for _, r := range rs {
		if r.file.Path != path {
			out = append(out, r)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Layout
// ---------------------------------------------------------------------------

func (p *storagePage) Layout(gtx C) D {
	p.handle(gtx)
	if p.browse != nil {
		return p.layoutBrowse(gtx)
	}
	a, th := p.a, p.a.th
	var blocks []W
	if len(p.vols) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Drives") }, func(gtx C) D {
			rows := make([]W, len(p.vols))
			for i, r := range p.vols {
				r := r
				rows[i] = func(gtx C) D { return p.volumeRow(gtx, r) }
			}
			return th.List(gtx, rows...)
		})
	}
	blocks = append(blocks, p.healthBlocks()...)
	blocks = append(blocks, func(gtx C) D {
		return th.SectionWith(gtx, "Your files", func(gtx C) D {
			if p.scanning {
				return D{}
			}
			return th.Button(&p.rescan, "Rescan", ui.Ghost).WithIcon(ui.IcRefresh).WithSmall().Layout(gtx)
		})
	}, p.categoriesCard)

	blocks = append(blocks, func(gtx C) D {
		var total uint64
		for _, c := range p.cleanups {
			if !c.done {
				total += c.t.Size
			}
		}
		title := "Free up space"
		if total > 0 {
			title += " · up to " + sys.HumanBytes(total)
		}
		return th.Section(gtx, title)
	}, p.cleanupCard)

	if p.result != nil && len(p.result.Root.Children) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Largest folders") }, func(gtx C) D {
			root := p.result.Root
			n := min(8, len(root.Children))
			rows := make([]W, 0, n+1)
			for _, c := range root.Children[:n] {
				c := c
				rows = append(rows, func(gtx C) D { return p.nodeRow(gtx, c, root.Size) })
			}
			rows = append(rows, func(gtx C) D {
				return th.Row(gtx, ui.Row{Icon: ui.IcFolderOpen, IconColor: th.P.Accent, Title: "Browse all folders",
					Subtitle: fmt.Sprintf("%s files in your home folder", humanCount(root.Files)), Click: &p.browseAll, Chevron: true})
			})
			return th.List(gtx, rows...)
		})
	}
	if len(p.largest) > 0 {
		blocks = append(blocks, func(gtx C) D { return th.Section(gtx, "Largest files") }, func(gtx C) D {
			n := min(12, len(p.largest))
			rows := make([]W, n)
			for i, r := range p.largest[:n] {
				r := r
				rows[i] = func(gtx C) D { return p.fileRow(gtx, r, true) }
			}
			return th.List(gtx, rows...)
		})
	}
	return a.Content(gtx, p, &p.list, nil, blocks...)
}

func humanCount(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1f million", float64(n)/1e6)
	case n >= 10_000:
		return fmt.Sprintf("%d thousand", n/1000)
	}
	return itoa(n)
}

func (p *storagePage) volumeRow(gtx C, r *volRow) D {
	th := p.a.th
	v := r.v
	ic := ui.IcStorage
	if v.Removable {
		ic = ui.IcUSB
	}
	sub := v.FSType
	frac := 0.0
	if v.Mounted && v.Size > 0 {
		frac = float64(v.Used) / float64(v.Size)
		sub = fmt.Sprintf("%s free of %s", sys.HumanBytes(v.Free), sys.HumanBytes(v.Size))
	} else if !v.Mounted {
		sub = sys.HumanBytes(v.Size) + " · Not mounted"
	}
	return th.Row(gtx, ui.Row{
		Leading: func(gtx C) D { return th.IconTile(gtx, ic, th.P.Accent, 36) },
		Title:   v.Label, Subtitle: sub,
		Trailing: func(gtx C) D {
			var kids []layout.FlexChild
			if v.Mounted {
				kids = append(kids, layout.Rigid(th.Button(&r.open, "Open", ui.Ghost).WithSmall().Layout))
			}
			if v.Removable && v.Mounted {
				kids = append(kids, layout.Rigid(th.Button(&r.eject, "Eject", ui.Secondary).WithIcon(ui.IcEject).WithSmall().WithBusy(r.busy).Layout))
			}
			if !v.Mounted {
				kids = append(kids, layout.Rigid(th.Button(&r.mount, "Mount", ui.Secondary).WithSmall().WithBusy(r.busy).Layout))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
		},
		Below: func(gtx C) D {
			if !v.Mounted {
				return D{}
			}
			return th.Bar(gtx, frac, usageColor(th, frac), 6)
		},
	})
}

func (p *storagePage) categoriesCard(gtx C) D {
	th := p.a.th
	return th.Card(gtx, func(gtx C) D {
		return layout.UniformInset(ui.S5).Layout(gtx, func(gtx C) D {
			if p.result == nil {
				if p.scanErr != nil {
					return th.Empty(gtx, ui.IcWarning, "Couldn't scan your files", p.scanErr.Error())
				}
				files := p.scanner.FilesSeen.Load()
				bytes := p.scanner.BytesSeen.Load()
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return th.Spinner(gtx, 22) }),
					layout.Rigid(ui.Spacer(14, 0)),
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(th.Title("Analysing your home folder…").Layout),
							layout.Rigid(th.Muted(fmt.Sprintf("%s files · %s so far", humanCount(int(files)), sys.HumanBytes(bytes))).Layout),
						)
					}),
				)
			}
			r := p.result
			total := r.Root.Size
			var segs []ui.Segment
			type cat struct {
				c    sys.Category
				size uint64
			}
			var cats []cat
			for i := sys.Category(0); i < sys.NumCategories; i++ {
				if r.ByCategory[i] > 0 {
					cats = append(cats, cat{i, r.ByCategory[i]})
				}
			}
			for i := 0; i < len(cats); i++ {
				for j := i + 1; j < len(cats); j++ {
					if cats[j].size > cats[i].size {
						cats[i], cats[j] = cats[j], cats[i]
					}
				}
			}
			for _, c := range cats {
				if total > 0 {
					segs = append(segs, ui.Segment{Frac: float64(c.size) / float64(total), Color: p.catColor(c.c)})
				}
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(th.Text(ui.TStat, th.P.Text, sys.HumanBytes(total)).Layout),
						layout.Rigid(ui.Spacer(8, 0)),
						layout.Flexed(1, th.Muted("used by your files").Layout),
						layout.Rigid(th.Faint("Scanned "+timeAgo(p.scannedAt)).Layout),
					)
				}),
				layout.Rigid(ui.Spacer(0, 12)),
				layout.Rigid(func(gtx C) D { return th.StackedBar(gtx, segs, 14) }),
				layout.Rigid(ui.Spacer(0, 16)),
				layout.Rigid(func(gtx C) D {
					cells := make([]W, len(cats))
					for i, c := range cats {
						c := c
						cells[i] = func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									return th.IconTile(gtx, categoryIcons[c.c], p.catColor(c.c), 32)
								}),
								layout.Rigid(ui.Spacer(10, 0)),
								layout.Flexed(1, func(gtx C) D {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(ui.OneLine(th.Text(ui.TSmallMed, th.P.Text, sys.CategoryNames[c.c])).Layout),
										layout.Rigid(ui.OneLine(th.Faint(sys.HumanBytes(c.size))).Layout),
									)
								}),
							)
						}
					}
					return grid(gtx, columnsFor(gtx, 190, 4), 14, cells)
				}),
			)
		})
	})
}

func (p *storagePage) cleanupCard(gtx C) D {
	th := p.a.th
	if p.cleanLoading && len(p.cleanups) == 0 {
		return th.Card(gtx, func(gtx C) D { return th.Loading(gtx, "Looking for things you can safely remove…") })
	}
	icons := map[string]*widget.Icon{"trash": ui.IcDelete, "cache": ui.IcCache, "pkgcache": ui.IcArchive, "autoremove": ui.IcApps,
		"journal": ui.IcDoc, "snaps": ui.IcHistory, "flatpak": ui.IcApps, "crash": ui.IcWarning, "thumbs": ui.IcImage}
	rows := make([]W, 0, len(p.cleanups))
	for _, c := range p.cleanups {
		c := c
		rows = append(rows, func(gtx C) D {
			sub := c.t.Description
			if c.t.NeedsRoot {
				sub += " · Needs administrator"
			}
			return th.Row(gtx, ui.Row{Icon: icons[c.t.ID], Title: c.t.Title, Subtitle: sub, Wrap: true,
				Trailing: func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							if !c.t.SizeKnown || (c.t.Size == 0 && !c.done) {
								return D{}
							}
							txt := sys.HumanBytes(c.t.Size)
							if c.done {
								txt = "Cleaned"
							}
							return layout.Inset{Right: ui.S3}.Layout(gtx, th.Text(ui.TBodyMed, th.P.Text, txt).Layout)
						}),
						layout.Rigid(func(gtx C) D {
							switch {
							case c.done:
								return ui.Icon(gtx, ui.IcCheckCircle, 20, th.P.Success)
							case c.t.SizeKnown && c.t.Size == 0:
								return th.Faint("Nothing to clean").Layout(gtx)
							}
							return th.Button(&c.clean, "Clean", ui.Tonal).WithSmall().WithBusy(c.busy).Layout(gtx)
						}),
					)
				}})
		})
	}
	return th.List(gtx, rows...)
}

func (p *storagePage) nodeRow(gtx C, n *sys.DirNode, parentSize uint64) D {
	th := p.a.th
	r := p.row(n)
	r.node = n
	frac := 0.0
	if parentSize > 0 {
		frac = float64(n.Size) / float64(parentSize)
	}
	ic, col := ui.IcFolder, th.P.Accent
	if strings.HasPrefix(n.Name, ".") {
		col = th.P.TextMuted
	}
	return th.Row(gtx, ui.Row{
		Leading: func(gtx C) D { return th.IconTile(gtx, ic, col, 34) },
		Title:   n.Name, Subtitle: fmt.Sprintf("%s · %s files", sys.HumanBytes(n.Size), humanCount(n.Files)),
		Click: &r.click,
		Trailing: func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					w := gtx.Dp(110)
					gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(6)))
					return th.Bar(gtx, frac, col, 6)
				}),
				layout.Rigid(ui.Spacer(12, 0)),
				layout.Rigid(func(gtx C) D { return th.IconButton(gtx, &r.del, ui.IcDelete, 32, th.P.TextMuted) }),
			)
		},
	})
}

func (p *storagePage) fileRow(gtx C, r *entryRow, showDir bool) D {
	th := p.a.th
	f := r.file
	sub := sys.HumanBytes(f.Size)
	if showDir {
		home, _ := os.UserHomeDir()
		dir := filepath.Dir(f.Path)
		if strings.HasPrefix(dir, home) {
			dir = "~" + strings.TrimPrefix(dir, home)
		}
		sub += " · " + dir
	}
	ic := fileIcon(f.Path)
	return th.Row(gtx, ui.Row{
		Leading: func(gtx C) D { return th.IconTile(gtx, ic, th.P.TextMuted, 34) },
		Title:   filepath.Base(f.Path), Subtitle: sub, Click: &r.click,
		Trailing: func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return th.IconButton(gtx, &r.reveal, ui.IcFolderOpen, 32, th.P.TextMuted) }),
				layout.Rigid(func(gtx C) D { return th.IconButton(gtx, &r.del, ui.IcDelete, 32, th.P.TextMuted) }),
			)
		},
	})
}

func fileIcon(path string) *widget.Icon {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic", ".raw", ".svg":
		return ui.IcImage
	case ".mp4", ".mkv", ".webm", ".avi", ".mov":
		return ui.IcMovie
	case ".mp3", ".flac", ".wav", ".ogg", ".m4a":
		return ui.IcMusic
	case ".zip", ".tar", ".gz", ".xz", ".zst", ".7z", ".rar", ".iso", ".img", ".deb", ".rpm", ".appimage":
		return ui.IcArchive
	case ".pdf", ".doc", ".docx", ".odt", ".txt", ".md":
		return ui.IcDoc
	}
	return ui.IcFile
}

func (p *storagePage) layoutBrowse(gtx C) D {
	a, th := p.a, p.a.th
	n := p.browse
	home, _ := os.UserHomeDir()
	path := n.Path()
	display := path
	if strings.HasPrefix(path, home) {
		display = "~" + strings.TrimPrefix(path, home)
	}
	title := n.Name
	if n.Parent == nil {
		title = "Home folder"
	}
	type item struct {
		node *sys.DirNode
		file *entryRow
	}
	var items []item
	for _, c := range n.Children {
		items = append(items, item{node: c})
	}
	for _, f := range p.files {
		r := p.row("file:" + f.Path)
		r.file = f
		items = append(items, item{file: r})
	}
	p.browseList.Axis = layout.Vertical
	header := func(gtx C) D {
		return a.SubHeader(gtx, &p.back, title, fmt.Sprintf("%s · %s", sys.HumanBytes(n.Size), display),
			th.Button(&p.openDir, "Open in Files", ui.Secondary).WithIcon(ui.IcOpen).WithSmall().Layout)
	}
	return a.ContentN(gtx, browseTitle{}, &p.browseList, nil, len(items)+1, func(gtx C, i int) D {
		if i == 0 {
			return layout.Inset{Bottom: ui.S3}.Layout(gtx, header)
		}
		it := items[i-1]
		// Rows are drawn as one continuous card by rounding only the ends.
		w := func(gtx C) D {
			if it.node != nil {
				return p.nodeRow(gtx, it.node, n.Size)
			}
			return p.fileRow(gtx, it.file, false)
		}
		return listSlice(gtx, th, i-1, len(items), w)
	})
}

// browseTitle gives ContentN an empty header for drill-down views.
type browseTitle struct{}

func (browseTitle) Title() string      { return "" }
func (browseTitle) Subtitle() string   { return "" }
func (browseTitle) Icon() *widget.Icon { return nil }
func (browseTitle) Keywords() string   { return "" }
func (browseTitle) Show()              {}
func (browseTitle) Tick()              {}
func (browseTitle) Layout(C) D         { return D{} }
