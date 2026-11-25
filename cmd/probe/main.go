// probe prints what the backend sees; handy when testing on a new distro.
package main

import (
	"fmt"
	"os"
	"time"

	"linuxcentre/internal/sys"
)

func main() {
	fmt.Printf("%+v\n\n", sys.LoadSystemInfo())
	for _, c := range sys.ReadSensors() {
		fmt.Printf("%s (%s): %+v %+v\n", c.Title, c.Name, c.Temps, c.Fans)
	}
	for _, v := range sys.Volumes() {
		fmt.Printf("vol %+v\n", v)
	}
	b := sys.ReadBattery()
	fmt.Printf("battery %s charge %+v\n", b.Dir, b.Charge)
	cur, avail := sys.PowerProfiles()
	fmt.Println("profiles", cur, avail)
	e, ok := sys.ReadEPP()
	fmt.Printf("epp %v %+v\n", ok, e)
	kc, km := sys.KbdBacklight()
	fmt.Println("kbd", kc, km)
	lid, ok := sys.ReadLidSettings()
	fmt.Printf("lid %v %+v\n", ok, lid)
	for _, d := range sys.RecentSleepDrain() {
		fmt.Printf("sleep %s %.1fh %.0f->%.0f (%.2f%%/h)\n", d.Start.Format("Jan 2 15:04"), d.Hours(), d.FromPct, d.ToPct, d.PerHour())
	}
	fmt.Println("hibernate blockers:", sys.HibernateBlockers())
	hs, err := sys.DriveHealths()
	fmt.Println("drive health err:", err)
	for _, h := range hs {
		fmt.Printf("drive %+v\n", h)
	}
	if len(os.Args) > 1 {
		var s sys.Scanner
		t := time.Now()
		r, err := s.Scan(os.Args[1])
		fmt.Println("scan", time.Since(t), err, s.FilesSeen.Load())
		if r != nil {
			fmt.Println(sys.HumanBytes(r.Root.Size))
			for i, v := range r.ByCategory {
				fmt.Println(sys.CategoryNames[i], sys.HumanBytes(v))
			}
			for _, c := range r.Root.Children[:min(8, len(r.Root.Children))] {
				fmt.Println("  ", c.Name, sys.HumanBytes(c.Size))
			}
		}
	}
}
