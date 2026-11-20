package sys

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Process struct {
	PID     int
	Name    string
	Command string
	User    string
	UID     int
	CPU     float64 // percent of one core
	Memory  uint64  // RSS bytes
	Threads int
	State   string
}

// ProcSampler keeps per-process CPU time between samples.
type ProcSampler struct {
	prev     map[int]uint64
	prevTime time.Time
	users    map[int]string
}

var clkTck = 100.0 // USER_HZ is 100 on every mainstream Linux build

func (s *ProcSampler) Sample() []Process {
	if s.prev == nil {
		s.prev = map[int]uint64{}
		s.users = loadUsers()
	}
	now := time.Now()
	elapsed := now.Sub(s.prevTime).Seconds()
	first := s.prevTime.IsZero()
	s.prevTime = now

	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	pageSize := uint64(os.Getpagesize())
	next := make(map[int]uint64, len(entries))
	procs := make([]Process, 0, len(entries))
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		base := "/proc/" + e.Name()
		stat, err := os.ReadFile(base + "/stat")
		if err != nil {
			continue
		}
		// comm may contain spaces and parentheses; it ends at the last ')'.
		s1 := strings.IndexByte(string(stat), '(')
		s2 := strings.LastIndexByte(string(stat), ')')
		if s1 < 0 || s2 < s1 {
			continue
		}
		p := Process{PID: pid, Name: string(stat[s1+1 : s2])}
		f := strings.Fields(string(stat[s2+2:]))
		if len(f) < 22 {
			continue
		}
		p.State = f[0]
		utime, _ := strconv.ParseUint(f[11], 10, 64)
		stime, _ := strconv.ParseUint(f[12], 10, 64)
		p.Threads, _ = strconv.Atoi(f[17])
		rss, _ := strconv.ParseUint(f[21], 10, 64)
		p.Memory = rss * pageSize
		total := utime + stime
		next[pid] = total
		if prev, ok := s.prev[pid]; ok && !first && elapsed > 0 && total >= prev {
			p.CPU = float64(total-prev) / clkTck / elapsed * 100
		}
		// Kernel threads have no memory and no command line; skip them.
		if p.Memory == 0 {
			continue
		}
		var st syscall.Stat_t
		if syscall.Stat(base, &st) == nil {
			p.UID = int(st.Uid)
			p.User = s.users[p.UID]
			if p.User == "" {
				p.User = strconv.Itoa(p.UID)
			}
		}
		if cmd, err := os.ReadFile(base + "/cmdline"); err == nil && len(cmd) > 0 {
			p.Command = strings.TrimSpace(strings.ReplaceAll(string(cmd), "\x00", " "))
			// Show the friendlier executable name when comm was truncated.
			// (Processes may blank their own command line, so it can be empty.)
			if f := strings.Fields(p.Command); len(p.Name) == 15 && len(f) > 0 {
				if exe := filepath.Base(f[0]); strings.HasPrefix(exe, p.Name) {
					p.Name = exe
				}
			}
		}
		procs = append(procs, p)
	}
	s.prev = next
	return procs
}

func loadUsers() map[int]string {
	m := map[int]string{}
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return m
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Split(sc.Text(), ":")
		if len(parts) > 2 {
			if id, err := strconv.Atoi(parts[2]); err == nil {
				m[id] = parts[0]
			}
		}
	}
	return m
}

// KillProcess sends SIGTERM (or SIGKILL when force is set), escalating to
// root only for processes that belong to someone else.
func KillProcess(pid int, force bool) error {
	sig := syscall.SIGTERM
	name := "TERM"
	if force {
		sig = syscall.SIGKILL
		name = "KILL"
	}
	if pid <= 1 {
		return errors.New("this process can't be stopped")
	}
	err := syscall.Kill(pid, sig)
	if err == syscall.EPERM {
		_, err = RunRoot("kill -" + name + " " + strconv.Itoa(pid))
	}
	return err
}
