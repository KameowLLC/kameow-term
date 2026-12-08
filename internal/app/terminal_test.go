package app

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestEndReason(t *testing.T) {
	cases := []struct {
		err   error
		shell bool
		want  string
	}{
		{&websocket.CloseError{Code: 1001, Text: "x\nforged log line"}, false, "the browser closed the connection (code 1001)"},
		{os.ErrDeadlineExceeded, false, "no reply from the browser"},
		{errors.New("read: connection reset"), false, "the connection was lost"},
		{&websocket.CloseError{Code: 1006}, true, "the shell exited"},
	}
	for _, c := range cases {
		got := endReason(c.err, c.shell)
		if !strings.Contains(got, c.want) || strings.Contains(got, "forged") {
			t.Errorf("endReason(%v, %v) = %q, want %q", c.err, c.shell, got, c.want)
		}
	}
}
