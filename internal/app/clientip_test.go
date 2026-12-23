package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The client address allowlist is checked against the TCP peer only; a
// forwarded header must never widen it.
func TestAdmissionClientAllowlist(t *testing.T) {
	var ips ipList
	if err := ips.Set("192.168.1.0/24, 10.0.0.5,::1,fe80::/10"); err != nil {
		t.Fatal(err)
	}
	const token = "0123456789abcdef0123456789abcdef0123456789a"
	a := admission{clients: ips, token: token} // signed in below, so that only the address counts
	cases := []struct {
		remote string
		want   bool
	}{
		{"192.168.1.20:5000", true},
		{"10.0.0.5:5000", true},
		{"[::1]:5000", true},
		{"[fe80::1%en0]:5000", true}, // link-local peers carry a zone
		{"[fe81::1%en0]:5000", true},
		{"[fec0::1%en0]:5000", false},
		{"[::ffff:192.168.1.7]:5000", true},
		{"10.0.0.6:5000", false},
		{"192.168.2.1:5000", false},
		{"127.0.0.1:5000", false},
		{"garbage", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		r.Host = "localhost"
		r.Header.Set("X-Forwarded-For", "192.168.1.20")
		r.Header.Set("CF-Connecting-IP", "192.168.1.20")
		r.AddCookie(&http.Cookie{Name: authCookie, Value: token})
		if got := a.check(r) == nil; got != c.want {
			t.Errorf("%s: admitted = %v, want %v", c.remote, got, c.want)
		}
	}

	// No allowlist: every peer passes this check.
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr, r.Host = "203.0.113.9:1", "localhost"
	if err := (admission{}).check(r); err != nil {
		t.Errorf("no allowlist: %v", err)
	}
}

// The allowlist comes before every credential: even a valid login cookie or
// Access JWT from a refused address gets 403, and the sign-in page too.
func TestClientAllowlistBeforeCredentials(t *testing.T) {
	idp := newTestIdP(t, "k1")
	var ips ipList
	_ = ips.Set("192.168.1.0/24")
	const loginToken = "0123456789abcdef0123456789abcdef0123456789a"
	for name, a := range map[string]admission{
		"login":  {clients: ips, token: loginToken},
		"access": {clients: ips, access: idp.verifier()},
	} {
		h := a.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "in") }))
		for _, path := range []string{"/", "/login", "/ws"} {
			r := httptest.NewRequest("GET", path, nil)
			r.RemoteAddr, r.Host = "203.0.113.9:1", "localhost"
			r.AddCookie(&http.Cookie{Name: authCookie, Value: loginToken})
			r.Header.Set(accessHeader, idp.sign("k1", rs256("k1"), goodClaims()))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden {
				t.Errorf("%s %s: %d %q, want 403", name, path, w.Code, w.Body.String())
			}
		}
	}
}

func TestIPListRejectsBadValues(t *testing.T) {
	for _, v := range []string{"example.com", "192.168.1.0/33", "1.2.3.4:80", "http://1.2.3.4", "1.2.3"} {
		var ips ipList
		if err := ips.Set(v); err == nil {
			t.Errorf("%q accepted", v)
		}
	}
}

func TestParseConfigAllowIP(t *testing.T) {
	cfg, err := parseConfig(flagsFrom(t, "-allow-ip 192.168.1.0/24\n"), []string{"-addr", "0.0.0.0:7681", "-allow-remote", "-allow-ip", "10.0.0.5"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.allowedClients) != 2 {
		t.Errorf("allowedClients = %v", cfg.allowedClients)
	}
	// On a loopback address every peer is local: the list lets everyone in or no one.
	cfg, err = parseConfig(nil, []string{"-allow-ip", "192.168.1.0/24"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range cfg.warnings {
		found = found || strings.Contains(w, "-allow-ip") && strings.Contains(w, "refused unless the list has 127.0.0.1")
	}
	if !found {
		t.Errorf("no -allow-ip warning on loopback: %q", cfg.warnings)
	}
	if _, err := parseConfig(nil, []string{"-allow-ip", "nope"}, io.Discard); err == nil {
		t.Error("bad -allow-ip accepted")
	}
}
