package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

type procRow struct {
	click     widget.Clickable
	end, kill widget.Clickable
}

type tasksPage struct {
	a    *App
	list widget.List

	sampler          sys.ProcSampler
	cpu              sys.CPUSampler
	procs            []sys.Process
	sampling         bool
	cpuHist, memHist history
	cpuNow           float64
	mem              sys.MemInfo
	cores            int

	search   widget.Editor
	sortSeg  ui.Segmented
	sortBy   int
	allUsers widget.Bool
	rows     map[int]*procRow
	selected int
	uid      int
}

func newTasksPage(a *App) Page {
	p := &tasksPage{a: a, rows: map[int]*procRow{}, uid: os.Getuid()}
	p.search.SingleLine = true
	p.allUsers.Value = a.cfg.ShowAllProcs
	return p
}

func (p *tasksPage) Title() string      { return "Task manager" }
func (p *tasksPage) Subtitle() string   { return "See what's running and stop apps that misbehave" }
func (p *tasksPage) Icon() *widget.Icon { return ui.IcTasks }
func (p *tasksPage) Keywords() string {
	return "processes task manager kill end force quit cpu memory ram usage running frozen system monitor"
}

func (p *tasksPage) Show() { p.Tick() }

type taskSample struct {
	procs []sys.Process
	cpu   float64
	cores int
	mem   sys.MemInfo
}

func (p *tasksPage) Tick() {
	if p.sampling {
		return
	}
	p.sampling = true
	Async(p.a, func() taskSample {
		total, per := p.cpu.Sample()
		return taskSample{p.sampler.Sample(), total, len(per), sys.ReadMemInfo()}
	}, func(s taskSample) {
		p.sampling = false
		p.procs = s.procs
		p.cpuNow, p.mem = s.cpu, s.mem
		if s.cores > 0 {
			p.cores = s.cores
		}
		p.cpuHist.push(s.cpu)
		if s.mem.Total > 0 {
			p.memHist.push(float64(s.mem.Used()) / float64(s.mem.Total))
		}
	})
}

func (p *tasksPage) visible() []sys.Process {
	q := strings.ToLower(strings.TrimSpace(p.search.Text()))
	out := make([]sys.Process, 0, len(p.procs))
	for _, pr := range p.procs {
		if !p.allUsers.Value && pr.UID != p.uid {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(pr.Name+" "+pr.Command), q) && itoa(pr.PID) != q {
			continue
		}
		out = append(out, pr)
	}
	sort.SliceStable(out, func(i, j int) bool {
		switch p.sortBy {
		case 1:
			return out[i].Memory > out[j].Memory
		case 2:
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		if out[i].CPU != out[j].CPU {
			return out[i].CPU > out[j].CPU
		}
		return out[i].Memory > out[j].Memory
	})
	return out
}

func (p *tasksPage) row(pid int) *procRow {
	r := p.rows[pid]
	if r == nil {
		r = &procRow{}
		p.rows[pid] = r
	}
	return r
}

func (p *tasksPage) handle(gtx C) {
	a := p.a
	if i, ok := p.sortSeg.Update(gtx); ok {
		p.sortBy = i
	}
	if p.allUsers.Update(gtx) {
		a.cfg.ShowAllProcs = p.allUsers.Value
		a.cfg.save()
	}
	alive := map[int]bool{}
	for _, pr := range p.procs {
		alive[pr.PID] = true
	}
	for pid, r := range p.rows {
		if !alive[pid] {
			delete(p.rows, pid)
			continue
		}
		if r.click.Clicked(gtx) {
			if p.selected == pid {
				p.selected = 0
			} else {
				p.selected = pid
			}
		}
		name := ""
		for _, pr := range p.procs {
			if pr.PID == pid {
				name = pr.Name
			}
		}
		pid := pid
		if r.end.Clicked(gtx) {
			a.Do("Asked "+name+" to quit", func() error { return sys.KillProcess(pid, false) }, func(error) { p.Tick() })
		}
		if r.kill.Clicked(gtx) {
			a.Confirm("Force stop "+name+"?", "The app is stopped immediately. Any unsaved work in it will be lost.", "Force stop", true, func() {
				a.Do(name+" was stopped", func() error { return sys.KillProcess(pid, true) }, func(error) { p.Tick() })
			})
		}
	}
}

func (p *tasksPage) Layout(gtx C) D {
	a, th := p.a, p.a.th
	p.handle(gtx)
	procs := p.visible()
	memFrac := 0.0
	if p.mem.Total > 0 {
		memFrac = float64(p.mem.Used()) / float64(p.mem.Total)
	}
	head := []W{
		func(gtx C) D {
			return layout.Inset{Top: ui.S4}.Layout(gtx, func(gtx C) D {
				return grid(gtx, 2, 12, []W{
					func(gtx C) D {
						return a.statCard(gtx, "Processor", fmt.Sprintf("%.0f%%", p.cpuNow*100), fmt.Sprintf("%d processes", len(p.procs)), p.cpuNow, th.P.Chart[0], p.cpuHist.vals)
					},
					func(gtx C) D {
						return a.statCard(gtx, "Memory", sys.HumanBytes(p.mem.Used()), fmt.Sprintf("%.0f%% of %s", memFrac*100, sys.HumanBytes(p.mem.Total)), memFrac, th.P.Chart[3], p.memHist.vals)
					},
				})
			})
		},
		func(gtx C) D {
			return layout.Inset{Top: ui.S5, Bottom: ui.S3}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return th.Field(gtx, &p.search, "Search by name or PID", ui.IcSearch) }),
					layout.Rigid(ui.Spacer(12, 0)),
					layout.Rigid(func(gtx C) D { return th.Segmented(gtx, &p.sortSeg, []string{"CPU", "Memory", "Name"}, p.sortBy) }),
					layout.Rigid(ui.Spacer(14, 0)),
					layout.Rigid(th.Muted("All users").Layout),
					layout.Rigid(ui.Spacer(8, 0)),
					layout.Rigid(func(gtx C) D { return th.Switch(gtx, &p.allUsers) }),
				)
			})
		},
	}
	n := len(procs)
	return a.ContentN(gtx, p, &p.list, nil, len(head)+n, func(gtx C, i int) D {
		if i < len(head) {
			return head[i](gtx)
		}
		k := i - len(head)
		pr := procs[k]
		return listSlice(gtx, th, k, n, func(gtx C) D { return p.procRow(gtx, pr) })
	})
}

func (p *tasksPage) procRow(gtx C, pr sys.Process) D {
	th := p.a.th
	r := p.row(pr.PID)
	cpu := pr.CPU
	if p.cores > 0 {
		cpu /= float64(p.cores) // percent of the whole machine, like most task managers
	}
	selected := p.selected == pr.PID
	sub := fmt.Sprintf("PID %d", pr.PID)
	if pr.UID != p.uid {
		sub += " · " + pr.User
	}
	if pr.Threads > 1 {
		sub += fmt.Sprintf(" · %d threads", pr.Threads)
	}
	cpuCol := th.P.Text
	if cpu >= 50 {
		cpuCol = th.P.Danger
	} else if cpu >= 15 {
		cpuCol = th.P.Warning
	}
	return th.Row(gtx, ui.Row{
		Title: pr.Name, Subtitle: sub, Click: &r.click, Selected: selected,
		Trailing: func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(70)
					return th.Text(ui.TBodyMed, cpuCol, fmt.Sprintf("%.1f%%", cpu)).Layout(gtx)
				}),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(86)
					return th.Text(ui.TBody, th.P.TextMuted, sys.HumanBytes(pr.Memory)).Layout(gtx)
				}),
			)
		},
		Below: func(gtx C) D {
			if !selected {
				return D{}
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if pr.Command == "" {
						return D{}
					}
					l := th.Faint(pr.Command)
					l.MaxLines = 2
					return layout.Inset{Bottom: ui.S3}.Layout(gtx, l.Layout)
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(th.Button(&r.end, "End task", ui.Secondary).WithSmall().Layout),
						layout.Rigid(ui.Spacer(8, 0)),
						layout.Rigid(th.Button(&r.kill, "Force stop", ui.Danger).WithSmall().Layout),
					)
				}),
			)
		},
	})
}
