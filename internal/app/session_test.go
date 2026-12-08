package app

import (
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestShellCommand(t *testing.T) {
	env := shellEnv{
		shell: "/bin/zsh", home: "/home/me", goos: "linux",
		environ: []string{"PATH=/bin", "TERM=dumb", "COLORTERM=no", "HOME=/home/me"},
	}

	cmd := shellCommand(env)
	if !reflect.DeepEqual(cmd.Args, []string{"/bin/zsh", "-l"}) {
		t.Errorf("args = %q, want the login shell", cmd.Args)
	}
	wantEnv := []string{"PATH=/bin", "HOME=/home/me", "TERM=xterm-256color", "COLORTERM=truecolor", "LANG=C.UTF-8"}
	if !reflect.DeepEqual(cmd.Env, wantEnv) {
		t.Errorf("env = %q\nwant %q", cmd.Env, wantEnv)
	}
	if cmd.Dir != "/home/me" {
		t.Errorf("dir = %q", cmd.Dir)
	}

	noShell := env
	noShell.shell = ""
	if got := shellCommand(noShell).Args; !reflect.DeepEqual(got, []string{"/bin/sh", "-l"}) {
		t.Errorf("without $SHELL: args = %q", got)
	}

	// The locale fallback is per OS and only applies when no locale is set.
	mac := env
	mac.goos = "darwin"
	if got := shellCommand(mac).Env; got[len(got)-1] != "LANG=en_US.UTF-8" {
		t.Errorf("darwin fallback: %q", got)
	}
	withLocale := env
	withLocale.environ = append([]string{"LC_CTYPE=ja_JP.UTF-8"}, env.environ...)
	for _, kv := range shellCommand(withLocale).Env {
		if strings.HasPrefix(kv, "LANG=") {
			t.Errorf("fallback added although LC_CTYPE is set: %q", kv)
		}
	}
	emptyLocale := env
	emptyLocale.environ = append([]string{"LANG="}, env.environ...)
	if got := shellCommand(emptyLocale).Env; got[len(got)-1] != "LANG=C.UTF-8" {
		t.Errorf("empty LANG should still get the fallback: %q", got)
	}
}

// sessionProbe collects a session's output and records when it ends.
type sessionProbe struct {
	mu    sync.Mutex
	out   strings.Builder
	ended chan struct{}
	once  sync.Once
}

func newProbe() *sessionProbe { return &sessionProbe{ended: make(chan struct{})} }

func (p *sessionProbe) output(b []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.out.Write(b)
	return nil
}

func (p *sessionProbe) text() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.out.String()
}

func (p *sessionProbe) end() { p.once.Do(func() { close(p.ended) }) }

func (p *sessionProbe) waitFor(t *testing.T, s string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(p.text(), s) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("did not see %q in output", s)
}

func shCmd(script string) func() *exec.Cmd {
	return func() *exec.Cmd { return exec.Command("/bin/sh", "-c", script) }
}

func TestSessionStartsOnFirstResize(t *testing.T) {
	p := newProbe()
	started := 0
	s := newTerminalSession(func() *exec.Cmd {
		started++
		return exec.Command("/bin/sh")
	}, p.output, p.end)
	defer s.Close()

	s.Write([]byte("echo dropped_before_start\r")) // no shell yet: dropped
	if started != 0 {
		t.Fatal("shell started before the first resize")
	}
	if err := s.Resize(100, 30); err != nil {
		t.Fatal(err)
	}
	if err := s.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	if started != 1 {
		t.Fatalf("shell started %d times, want 1", started)
	}
	s.Write([]byte("stty size; echo kameow_$((40+2))\r"))
	p.waitFor(t, "kameow_42")
	p.waitFor(t, "40 120")
	if strings.Contains(p.text(), "dropped_before_start") {
		t.Error("input written before the first resize reached the shell")
	}
}

func TestSessionEndsWhenShellExits(t *testing.T) {
	p := newProbe()
	s := newTerminalSession(shCmd("echo bye"), p.output, p.end)
	defer s.Close()
	if err := s.Resize(80, 24); err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.ended:
	case <-time.After(10 * time.Second):
		t.Fatal("ended was not called after the shell exited")
	}
}

func TestSessionStartFailure(t *testing.T) {
	p := newProbe()
	s := newTerminalSession(func() *exec.Cmd { return exec.Command("/nonexistent/shell") }, p.output, p.end)
	if err := s.Resize(80, 24); err == nil {
		t.Fatal("Resize should report that the shell cannot start")
	}
	if err := s.Resize(80, 24); err == nil {
		t.Error("a failed session must not retry")
	}
	s.Close() // must not panic
}

func TestSessionCloseKillsShellThatIgnoresHangup(t *testing.T) {
	p := newProbe()
	s := newTerminalSession(shCmd(`trap "" HUP; echo ready; while :; do sleep 1; done`), p.output, p.end)
	s.killAfter = 200 * time.Millisecond
	if err := s.Resize(80, 24); err != nil {
		t.Fatal(err)
	}
	p.waitFor(t, "ready")
	done := make(chan struct{})
	go func() { s.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return; the shell was not killed")
	}
	if s.cmd.ProcessState == nil {
		t.Error("shell was not reaped")
	}
	s.Close() // second Close is a no-op
	if err := s.Resize(80, 24); err != errSessionClosed {
		t.Errorf("Resize after Close = %v, want errSessionClosed", err)
	}
}

func TestClamp(t *testing.T) {
	for _, c := range []struct{ n, want int }{{0, 80}, {5, 10}, {9999, 500}, {-3, 10}, {120, 120}} {
		if got := clamp(c.n, 10, 500, 80); int(got) != c.want {
			t.Errorf("clamp(%d) = %d, want %d", c.n, got, c.want)
		}
	}
}

// B1: a program that never reads its input must not stall the connection,
// and closing the session must still hang up and reap the shell.
func TestSessionWriteNeverBlocks(t *testing.T) {
	p := newProbe()
	s := newTerminalSession(shCmd(`stty raw -echo; echo ready; sleep 30`), p.output, p.end)
	s.killAfter = 500 * time.Millisecond
	if err := s.Resize(80, 24); err != nil {
		t.Fatal(err)
	}
	p.waitFor(t, "ready")

	chunk := make([]byte, 64*1024)
	for i := range chunk {
		chunk[i] = 'x'
	}
	start := time.Now()
	for i := 0; i < 2*inputQueue; i++ { // far more than the PTY and the queue hold
		s.Write(chunk)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Write blocked for %v", d)
	}

	done := make(chan struct{})
	go func() { s.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return while input was pending")
	}
	if s.cmd.ProcessState == nil {
		t.Error("shell was not reaped")
	}
}

// B8: the shell exiting ends the session even if a background job keeps the
// PTY open (on Linux the output would then never end).
func TestSessionEndsWhenShellExitsWithBackgroundJob(t *testing.T) {
	p := newProbe()
	s := newTerminalSession(shCmd(`sleep 30 & echo bye`), p.output, p.end)
	defer s.Close()
	if err := s.Resize(80, 24); err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("ended was not called after the shell exited")
	}
	p.waitFor(t, "bye")
}
