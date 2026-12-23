package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestLoginTokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cfg", "token")
	tok, created, err := loadOrCreateToken(path)
	if err != nil || !created || len(tok) < 40 {
		t.Fatalf("create: %q %v %v", tok, created, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("token file mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}
	again, created, err := loadOrCreateToken(path)
	if err != nil || created || again != tok {
		t.Errorf("reload = %q %v %v; want the same token", again, created, err)
	}
	other, _, _ := loadOrCreateToken(filepath.Join(t.TempDir(), "token"))
	if other == tok {
		t.Error("two token files got the same token")
	}

	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadOrCreateToken(path); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Errorf("world-readable token: err = %v", err)
	}
	short := filepath.Join(t.TempDir(), "short")
	if err := os.WriteFile(short, []byte("abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadOrCreateToken(short); err == nil {
		t.Error("a short token should be refused")
	}
	// A symlink planted at the path is not followed when creating.
	dir := t.TempDir()
	target := filepath.Join(dir, "victim")
	link := filepath.Join(dir, "token")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadOrCreateToken(link); err == nil {
		t.Error("a dangling symlink at the token path should be refused")
	}
	if _, err := os.Stat(target); err == nil {
		t.Error("createToken wrote through a symlink")
	}
}

func TestLoginURLs(t *testing.T) {
	cfg := config{addr: "0.0.0.0:7681", allowedHosts: hostList{"term.example.com": true}}
	got := loginURLs(cfg, "TOK")
	want := []string{"http://127.0.0.1:7681/login?token=TOK", "https://term.example.com/login?token=TOK"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("loginURLs = %q", got)
	}
	if got := loginURLs(config{addr: "[::1]:7681"}, "T")[0]; got != "http://[::1]:7681/login?token=T" {
		t.Errorf("IPv6: %q", got)
	}
}

// noRedirect returns redirects instead of following them.
var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func TestLoginFlow(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef0123456789a"
	srv := newServer(config{macrosPath: filepath.Join(t.TempDir(), "m.json"), token: token})
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	do := func(method, path string, hdr map[string]string, body string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := noRedirect.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	expect := func(resp *http.Response, code int, location string) {
		t.Helper()
		if resp.StatusCode != code || resp.Header.Get("Location") != location {
			t.Errorf("%s %s = %d %q, want %d %q", resp.Request.Method, resp.Request.URL.Path,
				resp.StatusCode, resp.Header.Get("Location"), code, location)
		}
	}

	// With "no-referrer" a browser sends the sign-in form with "Origin: null",
	// which the Origin check refuses.
	if got := do("GET", "/login", nil, "").Header.Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy = %q, want same-origin", got)
	}

	// Without the cookie: the page sends you to sign in, everything else is closed.
	expect(do("GET", "/", nil, ""), 303, "/login")
	expect(do("GET", "/login", nil, ""), 200, "")
	expect(do("GET", "/login.js", nil, ""), 200, "")
	expect(do("GET", "/app.css", nil, ""), 200, "")
	for _, p := range []string{"/app.js", "/schema.js", "/api/macros", "/api/session", "/vendor/xterm.js"} {
		expect(do("GET", p, nil, ""), 401, "")
	}
	expect(do("PUT", "/api/macros", map[string]string{"Origin": ts.URL}, `{"rows":[[]]}`), 401, "")

	// Wrong token, by link or by form.
	expect(do("GET", "/login?token=nope", nil, ""), 303, "/login?failed")
	form := map[string]string{"Origin": ts.URL, "Content-Type": "application/x-www-form-urlencoded"}
	expect(do("POST", "/login", form, "token=nope"), 303, "/login?failed")
	// The form must come from this site.
	foreign := map[string]string{"Origin": "https://evil.example", "Content-Type": "application/x-www-form-urlencoded"}
	expect(do("POST", "/login", foreign, "token="+token), 403, "")

	// Right token: a cookie, then the terminal.
	resp := do("GET", "/login?token="+token, nil, "")
	expect(resp, 303, "/")
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == authCookie {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Value != token {
		t.Fatalf("auth cookie = %+v", cookie)
	}
	resp = do("POST", "/login", form, "token="+url.QueryEscape(token))
	expect(resp, 303, "/")

	withCookie := map[string]string{"Cookie": authCookie + "=" + token}
	expect(do("GET", "/", withCookie, ""), 200, "")
	expect(do("GET", "/api/session", withCookie, ""), 204, "")
	expect(do("GET", "/api/macros", withCookie, ""), 200, "")
	expect(do("GET", "/", map[string]string{"Cookie": authCookie + "=wrong"}, ""), 303, "/login")

	// Secure is set when the browser came over https through a proxy.
	resp = do("GET", "/login?token="+token, map[string]string{"X-Forwarded-Proto": "https"}, "")
	if c := resp.Cookies(); len(c) == 0 || !c[0].Secure {
		t.Errorf("cookie over https should be Secure: %+v", c)
	}
}

// The S1 scenario: a local program that is not a browser sends whatever
// Host and Origin it likes. Without the token it gets no shell.
func TestLocalProcessWithoutTokenGetsNoShell(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef0123456789a"
	srv := newServer(config{macrosPath: filepath.Join(t.TempDir(), "m.json"), token: token})
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"

	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Origin": {ts.URL}})
	if err == nil {
		conn.Close()
		t.Fatal("WebSocket opened without the login token")
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("want 401, got %v", resp)
	}

	conn, _, err = websocket.DefaultDialer.Dial(wsURL, http.Header{"Origin": {ts.URL}, "Cookie": {authCookie + "=" + token}})
	if err != nil {
		t.Fatalf("with the token: %v", err)
	}
	conn.Close()
}

func TestLoginPageWithoutTokenConfigured(t *testing.T) {
	ts := httptest.NewServer(newServer(config{macrosPath: filepath.Join(t.TempDir(), "m.json")}).handler())
	t.Cleanup(ts.Close)
	resp, err := noRedirect.Get(ts.URL + "/login")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/" {
		t.Errorf("/login without a token configured = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}
