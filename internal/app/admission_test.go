package app

import (
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// admission is where the DNS-rebinding defence lives; the cases pin down
// how the Host check and Access verification combine.
func TestAdmission(t *testing.T) {
	idp := newTestIdP(t, "k1")
	token := idp.sign("k1", rs256("k1"), goodClaims())
	open := admission{hosts: hostList{"term.example.com": true}}
	guarded := admission{access: idp.verifier()}
	const loginToken = "0123456789abcdef0123456789abcdef0123456789a"
	withLogin := admission{token: loginToken}

	cases := []struct {
		name  string
		a     admission
		host  string
		token string
		want  bool
	}{
		{"off: localhost", open, "localhost:7681", "", true},
		{"off: loopback IP", open, "127.0.0.1:7681", "", true},
		{"off: IPv6", open, "[::1]:7681", "", true},
		{"off: LAN IP", open, "192.168.1.20", "", true},
		{"off: allowed name", open, "Term.Example.COM.", "", true},
		{"off: rebinding domain", open, "evil.example:7681", "", false},
		{"off: suffix trick", open, "term.example.com.evil.example", "", false},
		{"off: empty host", open, "", "", false},
		{"on: any host with token", guarded, "evil.example", token, true},
		{"on: localhost without token", guarded, "localhost:7681", "", false},
		{"on: bad token", guarded, "term.example.com", "a.b.c", false},
		{"login: no cookie", withLogin, "localhost:7681", "", false},
		{"login: right cookie", withLogin, "localhost:7681", "cookie:" + loginToken, true},
		{"login: wrong cookie", withLogin, "localhost:7681", "cookie:x" + loginToken, false},
		{"login: rebinding host with cookie", withLogin, "evil.example", "cookie:" + loginToken, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.Host = c.host
			if v, ok := strings.CutPrefix(c.token, "cookie:"); ok {
				r.AddCookie(&http.Cookie{Name: authCookie, Value: v})
			} else if c.token != "" {
				r.Header.Set(accessHeader, c.token)
			}
			if got := c.a.check(r) == nil; got != c.want {
				t.Errorf("admitted = %v, want %v", got, c.want)
			}
		})
	}
}

// Without the login token a proxy would hand the shell to everyone who
// reaches it, whatever Host it sends on.
func TestNoAuthRefusesProxiedRequests(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef0123456789a"
	for _, name := range []string{"X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host", "X-Real-Ip", "Forwarded", "Via", "Cf-Connecting-Ip"} {
		r := httptest.NewRequest("GET", "/ws", nil)
		r.Host = "localhost:7681"
		r.Header.Set(name, "203.0.113.9")
		if err := (admission{}).check(r); !errors.Is(err, errProxied) {
			t.Errorf("-no-auth, %s: err = %v, want %v", name, err, errProxied)
		}
		r.AddCookie(&http.Cookie{Name: authCookie, Value: token})
		if err := (admission{token: token}).check(r); err != nil {
			t.Errorf("signed in, %s: %v", name, err)
		}
	}
	ts, _ := newTestServer(t)
	if got := request(t, "GET", ts.URL+"/", "", map[string]string{"X-Forwarded-For": "203.0.113.9"}, "").StatusCode; got != http.StatusForbidden {
		t.Errorf("GET / through a proxy = %d, want 403", got)
	}
}

func TestAdmissionReadsAccessCookie(t *testing.T) {
	idp := newTestIdP(t, "k1")
	a := admission{access: idp.verifier()}
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: accessCookie, Value: idp.sign("k1", rs256("k1"), goodClaims())})
	if err := a.check(r); err != nil {
		t.Errorf("token in cookie refused: %v", err)
	}
}

func TestDeniedLogIsRateLimitedAndQuoted(t *testing.T) {
	var buf strings.Builder
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	l := newRateLimitedLog(time.Hour)
	for i := 0; i < 50; i++ {
		l.printf("access denied for %s %q: %v", "GET", "/x\n2026/12/08 00:00:00 admitted user@example.com", "no token")
	}
	out := buf.String()
	if n := strings.Count(out, "access denied"); n != 1 {
		t.Errorf("%d lines logged in one interval, want 1:\n%s", n, out)
	}
	if strings.Count(out, "\n") != 1 {
		t.Errorf("a newline in the path forged a log line:\n%s", out)
	}
	l.last = time.Time{} // next interval
	l.printf("again")
	if !strings.Contains(buf.String(), "(49 similar messages suppressed)") {
		t.Errorf("suppressed count not reported:\n%s", buf.String())
	}
}
