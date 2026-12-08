package app

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

// terminalSession is one shell running on a PTY for one browser connection.
// kameow-term starts nothing but the shell, which lives as long as the
// connection.
//
// The shell starts on the first Resize, so it gets the browser's window size
// from the start. Write before that is dropped. Write never blocks: input is
// queued and fed to the PTY by its own goroutine, so a program that stops
// reading cannot stall the connection; when the queue is full, input is
// dropped, as a terminal does when its input buffer overflows. Output is
// delivered to the output callback from a goroutine. ended is called once,
// when the shell's output ends or the shell exits (whichever comes first,
// after a short grace period for the last output). Close hangs up the shell
// and waits for it, killing it if it ignores the hang-up. A session is not
// restarted: after Close or a failed start, Resize returns an error.
type terminalSession struct {
	newCmd    func() *exec.Cmd
	output    func([]byte) error
	ended     func()
	killAfter time.Duration // how long Close waits after the hang-up before killing
	exitGrace time.Duration // how long to wait for remaining output after the shell exits

	mu       sync.Mutex
	ptmx     *os.File
	cmd      *exec.Cmd
	closed   bool
	input    chan []byte   // queued input, fed to the PTY by feed
	exited   chan struct{} // closed once the shell process has been waited for
	endOnce  sync.Once
	pumpDone chan struct{} // closed when the output pump stops
}

// inputQueue bounds queued input frames; the page sends at most 64 KiB per frame.
const inputQueue = 256

var errSessionClosed = errors.New("terminal session closed")

func newTerminalSession(newCmd func() *exec.Cmd, output func([]byte) error, ended func()) *terminalSession {
	return &terminalSession{
		newCmd: newCmd, output: output, ended: ended,
		killAfter: 2 * time.Second, exitGrace: 300 * time.Millisecond,
	}
}

// Resize sets the window size, clamped to 10-500 columns and 4-200 rows
// (0 means 80x24). The first call starts the shell and returns its error if
// it cannot start; later calls only fail once the session is closed.
func (t *terminalSession) Resize(cols, rows int) error {
	size := &pty.Winsize{Cols: clamp(cols, 10, 500, 80), Rows: clamp(rows, 4, 200, 24)}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return errSessionClosed
	}
	if t.ptmx != nil {
		_ = pty.Setsize(t.ptmx, size) // a failed resize leaves the old size; not worth ending the session
		return nil
	}
	cmd := t.newCmd()
	f, err := pty.StartWithSize(cmd, size)
	if err != nil {
		t.closed = true
		return err
	}
	t.ptmx, t.cmd = f, cmd
	t.input = make(chan []byte, inputQueue)
	t.exited = make(chan struct{})
	t.pumpDone = make(chan struct{})
	go t.pump(f)
	go t.feed(f, t.input)
	go t.wait(cmd)
	return nil
}

func (t *terminalSession) end() { t.endOnce.Do(t.ended) }

// pump copies shell output to the output callback until either side fails.
func (t *terminalSession) pump(f *os.File) {
	defer close(t.pumpDone)
	buf := make([]byte, 32*1024)
	for {
		n, err := f.Read(buf)
		if n > 0 && t.output(buf[:n]) != nil {
			break
		}
		if err != nil {
			break
		}
	}
	t.end()
}

// feed writes queued input to the PTY. A write that blocks (the program is
// not reading) only blocks this goroutine; Close unblocks it by closing the PTY.
func (t *terminalSession) feed(f *os.File, in <-chan []byte) {
	for p := range in {
		if _, err := f.Write(p); err != nil {
			return
		}
	}
}

// wait reaps the shell. A background job can keep the PTY open after the
// shell has exited (on Linux the output then never ends), so the shell's exit
// itself ends the session once the remaining output has had time to arrive.
func (t *terminalSession) wait(cmd *exec.Cmd) {
	_ = cmd.Wait()
	close(t.exited)
	select {
	case <-t.pumpDone:
	case <-time.After(t.exitGrace):
	}
	t.end()
}

// Write queues input for the shell. Input before the first Resize, after
// Close, or beyond the queue is dropped.
func (t *terminalSession) Write(p []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ptmx == nil || t.closed {
		return
	}
	select {
	case t.input <- p:
	default:
	}
}

// Close hangs up the shell and waits for it to exit. It may be called more
// than once.
func (t *terminalSession) Close() {
	t.mu.Lock()
	f, cmd, in, exited := t.ptmx, t.cmd, t.input, t.exited
	t.ptmx, t.closed = nil, true
	t.mu.Unlock()
	if f == nil {
		return
	}
	close(in)
	_ = f.Close() // also unblocks a pending write in feed
	_ = cmd.Process.Signal(syscall.SIGHUP)
	select {
	case <-exited:
	case <-time.After(t.killAfter):
		_ = cmd.Process.Kill()
		<-exited
	}
}

func clamp(n, lo, hi, dflt int) uint16 {
	if n == 0 {
		n = dflt
	}
	return uint16(min(hi, max(lo, n)))
}

// shellEnv is what shellCommand needs to know about the machine.
type shellEnv struct {
	shell   string   // $SHELL
	home    string   // home directory, "" when unknown
	goos    string   // runtime.GOOS
	environ []string // the process environment
}

func currentShellEnv() shellEnv {
	home, _ := os.UserHomeDir()
	return shellEnv{
		shell:   os.Getenv("SHELL"),
		home:    home,
		goos:    runtime.GOOS,
		environ: os.Environ(),
	}
}

// shellCommand builds the command for a new terminal session: the user's
// login shell ($SHELL, or /bin/sh).
func shellCommand(env shellEnv) *exec.Cmd {
	shell := env.shell
	if shell == "" {
		shell = "/bin/sh"
	}
	cmd := exec.Command(shell, "-l")
	hasLocale := false
	for _, kv := range env.environ {
		name, value, _ := strings.Cut(kv, "=")
		switch name {
		case "TERM", "COLORTERM":
			// These describe the terminal kameow-term itself was started in,
			// not the browser terminal.
			continue
		case "LC_ALL", "LC_CTYPE", "LANG":
			hasLocale = hasLocale || value != ""
		}
		cmd.Env = append(cmd.Env, kv)
	}
	cmd.Env = append(cmd.Env, "TERM=xterm-256color", "COLORTERM=truecolor")
	// Services started by systemd or launchd usually have no locale set, and
	// shells then mangle non-ASCII input. Fall back to a UTF-8 locale.
	if !hasLocale {
		cmd.Env = append(cmd.Env, "LANG="+fallbackLocale(env.goos))
	}
	cmd.Dir = env.home
	return cmd
}

func fallbackLocale(goos string) string {
	if goos == "darwin" {
		return "en_US.UTF-8" // macOS has no C.UTF-8
	}
	return "C.UTF-8"
}
