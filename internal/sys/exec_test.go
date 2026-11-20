package sys

import (
	"io"
	"strings"
	"testing"
)

func TestRootHelperProtocol(t *testing.T) {
	reqR, reqW := io.Pipe()
	respR, respW := io.Pipe()
	go serveHelper(reqR, respW)

	var h rootHelper
	if err := h.attach(reqW, respR); err != nil {
		t.Fatal(err)
	}
	var lines []string
	script := "echo one; printf 'two\\nthree\\n'; echo 'quote '\\'' ok'"
	if err := h.request(script, func(l string) { lines = append(lines, l) }); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(lines, "|"); got != "one|two|three|quote ' ok" {
		t.Fatalf("unexpected output %q", got)
	}
	// A failing command reports its exit code and the session survives.
	if err := h.request("exit 3", nil); err == nil || !strings.Contains(err.Error(), "3") {
		t.Fatalf("expected exit code 3, got %v", err)
	}
	lines = nil
	if err := h.request("echo again", func(l string) { lines = append(lines, l) }); err != nil || len(lines) != 1 {
		t.Fatalf("helper did not survive a failure: %v %v", err, lines)
	}
}

func TestQuote(t *testing.T) {
	out, err := RunTimeout(DefaultTimeout, "sh", "-c", "printf %s "+Quote("it's a $HOME `test`"))
	if err != nil || out != "it's a $HOME `test`" {
		t.Fatalf("quote broke: %q %v", out, err)
	}
}

func TestDesktopQuote(t *testing.T) {
	if got := desktopQuote("/home/a b/Linux Centre"); got != `"/home/a b/Linux Centre"` {
		t.Fatalf("got %s", got)
	}
}

func TestSplitNM(t *testing.T) {
	f := splitNM(`*:my\:ssid:80:WPA2`)
	if len(f) != 4 || f[1] != "my:ssid" {
		t.Fatalf("got %q", f)
	}
}
