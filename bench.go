package main

import (
	"fmt"
	"os"
	"sort"
	"time"

	"gioui.org/app"
)

// frameBench is a development aid (LC_BENCH=1): it redraws continuously,
// cycles through every page and prints real on-screen frame timings, then
// quits. It measures what the window actually costs at the desktop's scale.
type frameBench struct {
	on    bool
	start time.Time
	last  time.Time
	work  []time.Duration
	gaps  []time.Duration
	t0    time.Time
	page  int
	scale float32
	size  string
}

var processStart = time.Now()

func newFrameBench(on bool) *frameBench { return &frameBench{on: on} }

func (b *frameBench) before(a *App, e app.FrameEvent) {
	if !b.on {
		return
	}
	now := time.Now()
	if b.start.IsZero() {
		b.start = now
		fmt.Fprintf(os.Stderr, "first frame after %.0fms\n", float64(now.Sub(processStart).Microseconds())/1000)
	} else {
		b.gaps = append(b.gaps, now.Sub(b.last))
	}
	b.last = now
	b.t0 = now
	b.scale = e.Metric.PxPerDp
	b.size = fmt.Sprintf("%dx%d px", e.Size.X, e.Size.Y)
	if p := int(now.Sub(b.start) / (400 * time.Millisecond)); p != b.page {
		b.page = p
		a.Navigate(a.pages[p%len(a.pages)])
	}
}

func (b *frameBench) after(a *App) bool {
	if !b.on {
		return false
	}
	d := time.Since(b.t0)
	b.work = append(b.work, d)
	if d > 12*time.Millisecond {
		fmt.Fprintf(os.Stderr, "slow frame %5.1fms on %s (frame %d)\n", float64(d.Microseconds())/1000, a.current.Title(), len(b.work))
	}
	if time.Since(b.start) > 9*time.Second {
		pct := func(d []time.Duration, q float64) float64 {
			s := append([]time.Duration(nil), d...)
			sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
			return float64(s[int(float64(len(s)-1)*q)].Microseconds()) / 1000
		}
		fmt.Fprintf(os.Stderr, "frames=%d px/dp=%.2f buffer=%s\n", len(b.work), b.scale, b.size)
		fmt.Fprintf(os.Stderr, "cpu work  p50=%.1fms p95=%.1fms max=%.1fms\n", pct(b.work, .5), pct(b.work, .95), pct(b.work, 1))
		fmt.Fprintf(os.Stderr, "interval  p50=%.1fms p95=%.1fms max=%.1fms\n", pct(b.gaps, .5), pct(b.gaps, .95), pct(b.gaps, 1))
		return true
	}
	a.w.Invalidate()
	return false
}
