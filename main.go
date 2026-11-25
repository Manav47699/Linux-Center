// Linux Centre: an all-in-one settings and system control app for Linux.
//
// The whole program is a single self-contained executable. Run it from
// anywhere; on first launch it offers to add itself to the app menu.
package main

import (
	_ "embed"
	"os"

	"gioui.org/app"

	"linuxcentre/internal/sys"
)

//go:embed assets/icon.png
var iconPNG []byte

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "1.2.0"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case sys.RootHelperFlag:
			sys.ServeRootHelper()
			return
		case "status", "get", "set", "help", "--help", "-h":
			os.Exit(runCLI(os.Args[1:]))
		case "--version", "-v":
			os.Stdout.WriteString("Linux Centre " + version + "\n")
			return
		case "--report":
			// A forum-ready system report. Personal details are masked
			// unless --no-redact is given.
			redact := !(len(os.Args) > 2 && os.Args[2] == "--no-redact")
			os.Stdout.WriteString(sys.BuildReport(version, redact))
			return
		case "--install":
			if err := sys.Integrate(iconPNG); err != nil {
				os.Stderr.WriteString(err.Error() + "\n")
				os.Exit(1)
			}
			os.Stdout.WriteString("Linux Centre was added to your app menu.\n")
			return
		case "--snapshot":
			if len(os.Args) < 3 {
				os.Exit(2)
			}
			if err := runSnapshot(os.Args[2], os.Args[3:]); err != nil {
				os.Stderr.WriteString(err.Error() + "\n")
				os.Exit(1)
			}
			return
		case "--uninstall":
			sys.RemoveIntegration()
			os.Stdout.WriteString("Linux Centre was removed from your app menu.\n")
			return
		}
	}
	app.ID = sys.AppID
	sys.RefreshIntegration(iconPNG)
	go func() {
		a := NewApp()
		a.Run()
		os.Exit(0)
	}()
	app.Main()
}
