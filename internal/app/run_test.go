package app

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestHTTPServerHasTimeouts(t *testing.T) {
	srv := newHTTPServer(config{macrosPath: filepath.Join(t.TempDir(), "m.json")})
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.IdleTimeout <= 0 {
		t.Errorf("timeouts: header %v, read %v, idle %v; all must be set",
			srv.ReadHeaderTimeout, srv.ReadTimeout, srv.IdleTimeout)
	}
}

// serveReal runs newHTTPServer on a loopback port with a short ReadTimeout
// and returns its address.
func serveReal(t *testing.T, cfg config, readTimeout time.Duration) string {
	t.Helper()
	cfg.macrosPath = filepath.Join(t.TempDir(), "m.json")
	srv := newHTTPServer(cfg)
	srv.ReadTimeout = readTimeout
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().String()
}

// A client that is not signed in must not be able to hold a connection open
// by sending its request body slowly.
func TestSlowRequestBodyIsCutOff(t *testing.T) {
	addr := serveReal(t, config{token: strings.Repeat("t", 43)}, 300*time.Millisecond)
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprintf(c, "POST /login HTTP/1.1\r\nHost: %s\r\nOrigin: http://%s\r\n"+
		"Content-Type: application/x-www-form-urlencoded\r\nContent-Length: 100\r\n\r\ntoken=", addr, addr)
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, err = io.ReadAll(c) // returns once the server closes the connection
	if errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("the server kept a half-sent request open")
	}
}

// The ReadTimeout must not end a WebSocket terminal session.
func TestWebSocketOutlivesReadTimeout(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	addr := serveReal(t, config{}, 300*time.Millisecond)
	conn, _, err := websocket.DefaultDialer.Dial("ws://"+addr+"/ws", http.Header{"Origin": {"http://" + addr}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	time.Sleep(time.Second)
	if err := conn.WriteJSON(clientMsg{T: "r", Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	if err := conn.WriteJSON(clientMsg{T: "i", D: "echo still_$((40+2))\r"}); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	var out strings.Builder
	for !strings.Contains(out.String(), "still_42") {
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("connection ended after the ReadTimeout: %v\ngot: %q", err, out.String())
		}
		out.Write(data)
	}
}
