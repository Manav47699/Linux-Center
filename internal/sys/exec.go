// Package sys contains everything Linux Centre knows about the machine it
// runs on. Nothing in here touches the UI; functions either read from
// /proc and /sys directly or shell out to the standard tool for the job
// (nmcli, wpctl, systemctl, ...). Anything that needs root goes through
// the RootHelper so the user is asked for their password at most once.
package sys

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// DefaultTimeout bounds every command that is not explicitly long-running.
const DefaultTimeout = 15 * time.Second

// Has reports whether an executable is available on PATH. Results are cached.
func Has(name string) bool {
	hasMu.Lock()
	defer hasMu.Unlock()
	if v, ok := hasCache[name]; ok {
		return v
	}
	_, err := exec.LookPath(name)
	hasCache[name] = err == nil
	return err == nil
}

var (
	hasMu    sync.Mutex
	hasCache = map[string]bool{}
)

// Run executes a command with the default timeout and returns trimmed stdout.
// On failure the error carries stderr, which is usually the most useful
// thing to show a user.
func Run(name string, args ...string) (string, error) {
	return RunTimeout(DefaultTimeout, name, args...)
}

func RunTimeout(d time.Duration, name string, args ...string) (string, error) {
	return runInput(d, nil, name, args...)
}

// RunInput is RunTimeout with data fed to the command's standard input.
// Secrets (Wi-Fi passwords and the like) go through here so they never
// show up in the process list, where any user on the machine can read them.
func RunInput(d time.Duration, input string, name string, args ...string) (string, error) {
	return runInput(d, strings.NewReader(input), name, args...)
}

func runInput(d time.Duration, stdin io.Reader, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := strings.TrimSpace(stdout.String())
	if ctx.Err() == context.DeadlineExceeded {
		return out, fmt.Errorf("%s timed out", name)
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = out
		}
		if msg == "" {
			msg = err.Error()
		}
		return out, errors.New(firstLine(msg))
	}
	return out, nil
}

// Start launches a program detached from Linux Centre (for "Open" buttons).
func Start(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func firstLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	// Prefer the last line that looks like an error; tools tend to print
	// progress first and the reason last.
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if l != "" {
			if len(l) > 220 {
				l = l[:220] + "…"
			}
			return l
		}
	}
	return s
}

// ReadFile returns trimmed file contents or "" on any error. Most of /sys
// is optional, so callers treat "" as "not available".
func ReadFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func ReadInt(path string) (int64, bool) {
	s := ReadFile(path)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseInt(s, 10, 64)
	return v, err == nil
}

// Quote returns s quoted for safe use inside a POSIX shell script.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ---------------------------------------------------------------------------
// Root helper
//
// The first privileged action starts `pkexec <this binary> --root-helper`.
// polkit shows its usual password dialog; after that the helper stays alive
// for the session and executes scripts sent over a pipe. When Linux Centre
// exits the pipe closes and the helper exits with it.
// ---------------------------------------------------------------------------

const RootHelperFlag = "--root-helper"

var ErrAuthCancelled = errors.New("Administrator permission was not granted")

type rootHelper struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  *bufio.Writer
	stdout *bufio.Reader
	seq    int
}

var root rootHelper

// RootAvailable reports whether privileged actions are possible at all.
func RootAvailable() bool { return os.Geteuid() == 0 || Has("pkexec") }

// RootUnlocked reports whether the helper is already authenticated.
func RootUnlocked() bool {
	root.mu.Lock()
	defer root.mu.Unlock()
	return os.Geteuid() == 0 || root.cmd != nil
}

// RunRoot runs a shell script as root and returns its combined output.
func RunRoot(script string) (string, error) {
	var buf strings.Builder
	err := RunRootStream(script, func(line string) {
		buf.WriteString(line)
		buf.WriteByte('\n')
	})
	out := strings.TrimSpace(buf.String())
	if err != nil && !errors.Is(err, ErrAuthCancelled) && out != "" {
		return out, errors.New(firstLine(out))
	}
	return out, err
}

// RunRootStream runs a shell script as root, calling onLine for every line
// of output as it is produced.
func RunRootStream(script string, onLine func(string)) error {
	if os.Geteuid() == 0 {
		return runShellStream(script, onLine)
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	if err := root.ensure(); err != nil {
		return err
	}
	return root.request(script, onLine)
}

func (r *rootHelper) request(script string, onLine func(string)) error {
	r.seq++
	marker := fmt.Sprintf("\x00LCDONE%d:", r.seq)
	// Each request is "<seq> <length>\n<script>", so scripts may contain anything.
	if _, err := fmt.Fprintf(r.stdin, "%d %d\n%s", r.seq, len(script), script); err != nil {
		r.reset()
		return err
	}
	if err := r.stdin.Flush(); err != nil {
		r.reset()
		return err
	}
	for {
		line, err := r.stdout.ReadString('\n')
		if err != nil {
			r.reset()
			return errors.New("the administrator helper stopped unexpectedly")
		}
		line = strings.TrimRight(line, "\n")
		if strings.HasPrefix(line, marker) {
			code, _ := strconv.Atoi(strings.TrimPrefix(line, marker))
			if code != 0 {
				return fmt.Errorf("command failed (exit code %d)", code)
			}
			return nil
		}
		if onLine != nil {
			onLine(line)
		}
	}
}

func (r *rootHelper) ensure() error {
	if r.cmd != nil || r.stdin != nil {
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	self, _ = filepath.EvalSymlinks(self)
	cmd := exec.Command("pkexec", self, RootHelperFlag)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	r.cmd = cmd
	r.stdin = bufio.NewWriter(in)
	r.stdout = bufio.NewReaderSize(out, 64*1024)
	// The helper announces itself once authentication succeeded.
	line, err := r.stdout.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "LCREADY" {
		r.reset()
		return ErrAuthCancelled
	}
	return nil
}

func (r *rootHelper) reset() {
	if r.cmd != nil && r.cmd.Process != nil {
		r.cmd.Process.Kill()
		r.cmd.Wait()
	}
	r.cmd, r.stdin, r.stdout = nil, nil, nil
}

// attach connects the client to an already-running helper (used by tests).
func (r *rootHelper) attach(w io.Writer, rd io.Reader) error {
	r.stdin = bufio.NewWriter(w)
	r.stdout = bufio.NewReaderSize(rd, 64*1024)
	line, err := r.stdout.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "LCREADY" {
		return ErrAuthCancelled
	}
	return nil
}

// ServeRootHelper is the entry point of the privileged side. It is invoked
// by main() when the binary is started with RootHelperFlag.
func ServeRootHelper() {
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "root helper must be started through pkexec")
		os.Exit(1)
	}
	os.Setenv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	os.Setenv("DEBIAN_FRONTEND", "noninteractive")
	os.Setenv("LC_ALL", "C")
	// Start from a predictable place: files root creates are not world
	// writable, and relative paths never resolve inside the user's folder.
	syscall.Umask(0o022)
	os.Chdir("/")
	serveHelper(os.Stdin, os.Stdout)
}

// serveHelper is the helper's request loop, separated from process setup
// so it can be tested without root.
func serveHelper(r io.Reader, w io.Writer) {
	in := bufio.NewReader(r)
	out := bufio.NewWriter(w)
	fmt.Fprintln(out, "LCREADY")
	out.Flush()
	for {
		header, err := in.ReadString('\n')
		if err != nil {
			return
		}
		var seq, n int
		if _, err := fmt.Sscanf(header, "%d %d", &seq, &n); err != nil || n < 0 || n > 1<<20 {
			return
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(in, buf); err != nil {
			return
		}
		code := 0
		err = runShellStream(string(buf), func(l string) {
			fmt.Fprintln(out, strings.ReplaceAll(l, "\x00", ""))
			out.Flush()
		})
		if err != nil {
			code = 1
			var ee *exec.ExitError
			if errors.As(err, &ee) && ee.ExitCode() > 0 {
				code = ee.ExitCode()
			}
		}
		fmt.Fprintf(out, "\x00LCDONE%d:%d\n", seq, code)
		out.Flush()
	}
}

func runShellStream(script string, onLine func(string)) error {
	cmd := exec.Command("/bin/sh", "-c", script)
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		pw.Close()
		pr.Close()
		return err
	}
	pw.Close()
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	sc.Split(scanLinesOrCR)
	for sc.Scan() {
		if onLine != nil {
			onLine(sc.Text())
		}
	}
	pr.Close()
	return cmd.Wait()
}

// scanLinesOrCR splits on \n and \r so progress bars from apt/dnf show up
// as individual updates instead of one giant line.
func scanLinesOrCR(data []byte, atEOF bool) (int, []byte, error) {
	for i, b := range data {
		if b == '\n' || b == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}
