package sys

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Printers (CUPS). Modern network printers speak IPP Everywhere, so they
// are added "driverless" (-m everywhere) and need no vendor driver.
// ---------------------------------------------------------------------------

type Printer struct {
	Name     string
	State    string // idle, printing, disabled
	Message  string
	URI      string
	Default  bool
	Jobs     []PrintJob
	Location string
}

type PrintJob struct {
	ID    string // "Office-12"
	Owner string
	Size  string
}

// FoundPrinter is a printer on the network or USB that isn't set up yet.
type FoundPrinter struct {
	URI   string
	Title string
	Kind  string // network, direct (USB)
}

func HasCUPS() bool {
	if !Has("lpstat") || !Has("lpadmin") {
		return false
	}
	out, _ := Run("systemctl", "is-active", "cups")
	if out == "active" {
		return true
	}
	// Socket activation: cups.socket starts the daemon on demand.
	out, _ = Run("systemctl", "is-active", "cups.socket")
	return out == "active"
}

func Printers() []Printer {
	pOut, _ := Run("lpstat", "-p", "-d")
	vOut, _ := Run("lpstat", "-v")
	oOut, _ := Run("lpstat", "-o")
	return parsePrinters(pOut, vOut, oOut)
}

func parsePrinters(p, v, o string) []Printer {
	var list []*Printer
	byName := map[string]*Printer{}
	def := ""
	for _, l := range strings.Split(p, "\n") {
		switch {
		case strings.HasPrefix(l, "printer "):
			f := strings.Fields(l)
			if len(f) < 3 {
				continue
			}
			pr := &Printer{Name: f[1], State: "idle"}
			switch {
			case strings.Contains(l, "disabled"):
				pr.State = "disabled"
			case strings.Contains(l, "now printing"):
				pr.State = "printing"
			}
			list = append(list, pr)
			byName[pr.Name] = pr
		case strings.HasPrefix(l, "\t") && len(list) > 0:
			list[len(list)-1].Message = strings.TrimSpace(l)
		case strings.HasPrefix(l, "system default destination: "):
			def = strings.TrimSpace(strings.TrimPrefix(l, "system default destination: "))
		}
	}
	for _, l := range strings.Split(v, "\n") {
		// "device for Office: ipp://..."
		rest, ok := strings.CutPrefix(l, "device for ")
		if !ok {
			continue
		}
		name, uri, ok := strings.Cut(rest, ": ")
		if pr := byName[name]; ok && pr != nil {
			pr.URI = strings.TrimSpace(uri)
		}
	}
	for _, l := range strings.Split(o, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 {
			continue
		}
		i := strings.LastIndex(f[0], "-")
		if i <= 0 {
			continue
		}
		if pr := byName[f[0][:i]]; pr != nil {
			pr.Jobs = append(pr.Jobs, PrintJob{ID: f[0], Owner: f[1], Size: f[2]})
		}
	}
	out := make([]Printer, len(list))
	for i, pr := range list {
		pr.Default = pr.Name == def
		out[i] = *pr
	}
	return out
}

// FindPrinters lists printers CUPS can see that aren't set up yet: network
// printers announced over DNS-SD and USB printers.
func FindPrinters(configured []Printer) []FoundPrinter {
	out, _ := RunTimeout(30*time.Second, "lpinfo", "-l", "-v")
	have := map[string]bool{}
	for _, p := range configured {
		have[p.URI] = true
	}
	var res []FoundPrinter
	for _, f := range parseLpinfo(out) {
		if !have[f.URI] {
			res = append(res, f)
		}
	}
	return res
}

func parseLpinfo(out string) []FoundPrinter {
	var res []FoundPrinter
	var cur *FoundPrinter
	flush := func() {
		if cur == nil {
			return
		}
		// Bare scheme entries ("network ipp") are backends, not printers.
		if strings.Contains(cur.URI, ":") && (strings.Contains(cur.URI, "://") || strings.HasPrefix(cur.URI, "usb:")) &&
			cur.Kind != "serial" && !strings.HasPrefix(cur.URI, "hpfax") {
			if cur.Title == "" || cur.Title == "Unknown" {
				cur.Title = printerNameFromURI(cur.URI)
			}
			res = append(res, *cur)
		}
		cur = nil
	}
	for _, l := range strings.Split(out, "\n") {
		t := strings.TrimSpace(l)
		if uri, ok := strings.CutPrefix(t, "Device: uri = "); ok {
			flush()
			cur = &FoundPrinter{URI: uri}
			continue
		}
		if cur == nil {
			continue
		}
		k, v, ok := strings.Cut(t, " = ")
		if !ok {
			continue
		}
		switch k {
		case "class":
			cur.Kind = v
		case "info":
			cur.Title = v
		case "make-and-model":
			if cur.Title == "" {
				cur.Title = v
			}
		}
	}
	flush()
	return res
}

func printerNameFromURI(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return uri
	}
	if u.Scheme == "dnssd" {
		if name, _, ok := strings.Cut(u.Host, "._"); ok {
			return name
		}
	}
	if u.Host != "" {
		return u.Host
	}
	return uri
}

var queueNameBad = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// QueueName turns "HP LaserJet 400 (Office)" into "HP_LaserJet_400_Office".
func QueueName(title string) string {
	s := strings.Trim(queueNameBad.ReplaceAllString(title, "_"), "_")
	if len(s) > 60 {
		s = s[:60]
	}
	if s == "" {
		s = "Printer"
	}
	return s
}

// runLpadmin uses the lpadmin group when the user is in it and falls back
// to the administrator helper otherwise.
func runLpadmin(args ...string) error {
	_, err := Run("lpadmin", args...)
	if err == nil {
		return nil
	}
	if !strings.Contains(strings.ToLower(err.Error()), "forbidden") && !strings.Contains(strings.ToLower(err.Error()), "not authorized") &&
		!strings.Contains(strings.ToLower(err.Error()), "unauthorized") {
		return err
	}
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = Quote(a)
	}
	_, err = RunRoot("lpadmin " + strings.Join(q, " "))
	return err
}

// AddPrinter sets up a printer as a driverless IPP Everywhere queue.
func AddPrinter(name, uri string) error {
	if !strings.Contains(uri, "://") && !strings.HasPrefix(uri, "usb:") {
		return errors.New("invalid printer address")
	}
	err := runLpadmin("-p", QueueName(name), "-E", "-v", uri, "-m", "everywhere")
	if err != nil && strings.Contains(err.Error(), "everywhere") {
		return errors.New("this printer doesn't support driverless printing. It may need a driver from its manufacturer")
	}
	return err
}

// PrinterAddress turns "192.168.1.20" or "printer.local" into an IPP URI.
func PrinterAddress(host string) (string, error) {
	host = strings.TrimSpace(host)
	if strings.Contains(host, "://") {
		return host, nil
	}
	if host == "" || strings.ContainsAny(host, " /'\"") {
		return "", errors.New("enter an address like 192.168.1.20 or printer.local")
	}
	return "ipp://" + host + "/ipp/print", nil
}

func RemovePrinter(name string) error { return runLpadmin("-x", name) }

func SetDefaultPrinter(name string) error {
	if err := runLpadmin("-d", name); err != nil {
		// A per-user default needs no permission at all.
		_, err = Run("lpoptions", "-d", name)
		return err
	}
	return nil
}

func PrintTestPage(name string) error {
	for _, p := range []string{"/usr/share/cups/data/testprint", "/usr/share/cups/data/default-testpage.pdf"} {
		if fileExists(p) {
			_, err := Run("lp", "-d", name, "-t", "Linux Centre test page", p)
			return err
		}
	}
	return errors.New("CUPS's test page isn't installed")
}

func CancelPrintJob(id string) error {
	_, err := Run("cancel", id)
	return err
}

// SetPrinterEnabled resumes or pauses a printer.
func SetPrinterEnabled(name string, on bool) error {
	cmd := "cupsdisable"
	if on {
		cmd = "cupsenable"
	}
	if _, err := Run(cmd, name); err != nil {
		_, err = RunRoot(cmd + " " + Quote(name))
		return err
	}
	return nil
}

// Scanners lists scanners SANE can see (slow: it probes the network).
func Scanners() []string {
	if !Has("scanimage") {
		return nil
	}
	out, _ := RunTimeout(30*time.Second, "scanimage", "-f", "%v %m%n")
	var res []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			res = append(res, l)
		}
	}
	return res
}
