package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"linuxcentre/internal/sys"
	"linuxcentre/internal/ui"
)

// runSnapshot renders every page off-screen to PNG files. It is a
// development aid (used for screenshots and visual checks):
//
//	linux-centre --snapshot ./shots [light|dark] [page-filter]
func runSnapshot(dir string, args []string) error {
	// Screenshots end up in public places; never show the real host name
	// or the first-run banner in them.
	sys.DemoHostname = "my-computer"
	if v := os.Getenv("LC_SNAP_HOSTNAME"); v != "" {
		sys.DemoHostname = v
	}
	a := NewApp()
	a.cfg.MenuPromptDone = true
	if len(args) > 0 && (args[0] == "light" || args[0] == "dark") {
		a.th.SetDark(args[0] == "dark")
		a.cfg.Theme = args[0]
		args = args[1:]
	}
	filter := ""
	if len(args) > 0 {
		filter = strings.ToLower(args[0])
	}
	a.images = ui.NewImageCache(func() {})
	a.buildPages()
	wait := 4
	if v, err := strconv.Atoi(os.Getenv("LC_SNAP_WAIT")); err == nil && v > 0 {
		wait = v
	}
	scale := float32(1.25)
	if v, err := strconv.ParseFloat(os.Getenv("LC_SNAP_SCALE"), 32); err == nil && v > 0 {
		scale = float32(v)
	}
	w, h := int(1180*scale), int(780*scale)
	// LC_SNAP_HEIGHT renders a taller window to check whole pages.
	if v, err := strconv.Atoi(os.Getenv("LC_SNAP_HEIGHT")); err == nil && v > 0 {
		h = int(float32(v) * scale)
	}
	win, err := headless.NewWindow(w, h)
	if err != nil {
		return err
	}
	defer win.Release()
	os.MkdirAll(dir, 0o755)
	var router input.Router
	frame := func() {
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Now:         time.Now(),
			Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
			Constraints: layout.Exact(image.Pt(w, h)),
			Source:      router.Source(),
		}
		a.drain()
		a.layout(gtx)
		router.Frame(&ops)
		win.Frame(&ops)
	}
	for i, p := range a.pages {
		if filter != "" && !strings.Contains(strings.ToLower(p.Title()), filter) {
			continue
		}
		a.current = nil
		t0 := time.Now()
		a.Navigate(p)
		showD := time.Since(t0)
		t0 = time.Now()
		p.Tick()
		tickD := time.Since(t0)
		if os.Getenv("LC_SNAP_TIME") != "" {
			fmt.Printf("%-28s show %6.1fms  tick %6.1fms\n", p.Title(), float64(showD.Microseconds())/1000, float64(tickD.Microseconds())/1000)
		}
		for k := 0; k < wait; k++ {
			frame()
			time.Sleep(700 * time.Millisecond)
			p.Tick()
		}
		frame()
		if os.Getenv("LC_SNAP_TIME") != "" {
			var worst, total time.Duration
			for k := 0; k < 20; k++ {
				t0 := time.Now()
				frame()
				d := time.Since(t0)
				total += d
				worst = max(worst, d)
			}
			fmt.Printf("%-28s avg %6.1fms  worst %6.1fms\n", p.Title(), float64(total.Microseconds())/20000, float64(worst.Microseconds())/1000)
		}
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		if err := win.Screenshot(img); err != nil {
			return err
		}
		name := fmt.Sprintf("%02d-%s.png", i, strings.NewReplacer(" ", "-", "&", "and", "/", "-").Replace(strings.ToLower(p.Title())))
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		png.Encode(f, img)
		f.Close()
		fmt.Println(name)
	}
	return nil
}
