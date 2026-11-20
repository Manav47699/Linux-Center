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
