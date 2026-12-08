package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// The WebSocket adapter in front of a terminalSession: it decodes browser
// messages, keeps the connection alive and carries shell output back.

const (
	pingEvery = 30 * time.Second
	pongWait  = 70 * time.Second
	writeWait = 10 * time.Second
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 32 * 1024,
	CheckOrigin:     sameOrigin,
}

// clientMsg is what the browser sends: {"t":"i","d":"..."} for input,
// {"t":"b","d":"..."} for binary input (each character is one byte, U+0000 to
// U+00FF; xterm.js uses it for X10 mouse reports) and
// {"t":"r","cols":80,"rows":24} for a resize. The first resize starts the shell.
type clientMsg struct {
	T    string `json:"t"`
	D    string `json:"d"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

func (s *server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // Upgrade already replied (403 on a foreign origin).
	}
	defer conn.Close()
	started := time.Now()
	var shellEnded atomic.Bool

	var wmu sync.Mutex
	write := func(messageType int, p []byte) error {
		wmu.Lock()
		defer wmu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
		return conn.WriteMessage(messageType, p)
	}

	// Output goes out as binary frames: a read may end in the middle of a
	// UTF-8 sequence, which a text frame would not allow. When the shell's
	// output ends, closing the connection ends the read loop below.
	sess := newTerminalSession(func() *exec.Cmd { return shellCommand(currentShellEnv()) },
		func(p []byte) error { return write(websocket.BinaryMessage, p) },
		func() { shellEnded.Store(true); _ = conn.Close() })
	defer sess.Close()

	done := make(chan struct{})
	defer close(done)
	// Pings keep idle connections alive through proxies and detect dead peers.
	go func() {
		t := time.NewTicker(pingEvery)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait)) != nil {
					_ = conn.Close()
					return
				}
			}
		}
	}()

	conn.SetReadLimit(1 << 20)
	// This replaces the HTTP server's ReadTimeout, which would otherwise end
	// the connection shortly after the upgrade.
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			log.Printf("terminal session ended after %s: %s", time.Since(started).Round(time.Second), endReason(err, shellEnded.Load()))
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(pongWait))
		var m clientMsg
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		switch m.T {
		case "r":
			if err := sess.Resize(m.Cols, m.Rows); err != nil {
				_ = write(websocket.TextMessage, []byte("\r\nkameow-term: cannot start shell: "+err.Error()+"\r\n"))
				return
			}
		case "i":
			sess.Write([]byte(m.D))
		case "b":
			sess.Write(binaryBytes(m.D))
		}
	}
}

// binaryBytes turns a binary-string message back into bytes; characters
// above U+00FF cannot come from xterm.js and are dropped.
func binaryBytes(s string) []byte {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		if r <= 0xff {
			b = append(b, byte(r))
		}
	}
	return b
}

// endReason says in a few words why a terminal session's connection ended,
// for the log. It never includes text from the client.
func endReason(err error, shellEnded bool) string {
	var ce *websocket.CloseError
	var ne net.Error
	switch {
	case shellEnded:
		return "the shell exited"
	case errors.As(err, &ce):
		return fmt.Sprintf("the browser closed the connection (code %d)", ce.Code)
	case errors.As(err, &ne) && ne.Timeout():
		return "no reply from the browser for " + pongWait.String()
	default:
		return "the connection was lost"
	}
}
