package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func newTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cfg", "macros.json")
	ts := httptest.NewServer(newServer(config{macrosPath: path}).handler())
	t.Cleanup(ts.Close)
	return ts, path
}

func status(t *testing.T, method, url, origin, body string) int {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestStaticRoutes(t *testing.T) {
	ts, _ := newTestServer(t)
	for path, want := range map[string]int{
		"/":                          200,
		"/app.js":                    200,
		"/app.css":                   200,
		"/input.js":                  200,
		"/store.js":                  200,
		"/fonts.js":                  200,
		"/lang.js":                   200,
		"/copy.js":                   200,
		"/schema.js":                 200,
		"/vendor/xterm.js":           200,
		"/vendor/xterm.css":          200,
		"/vendor/addon-fit.js":       200,
		"/vendor/addon-unicode11.js": 200,
		"/vendor/iosevka-charon-mono-latin-400-normal.woff2": 200,
		"/api/macros":          200,
		"/macros.default.json": 404,
		"/nope":                404,
		"/vendor/../server.go": 404,
	} {
		if got := status(t, "GET", ts.URL+path, "", ""); got != want {
			t.Errorf("GET %s = %d, want %d", path, got, want)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Errorf("missing CSP, got %q", csp)
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Error("missing X-Frame-Options")
	}
}

func TestMacrosAPI(t *testing.T) {
	ts, _ := newTestServer(t)
	url := ts.URL + "/api/macros"
	good := `{"rows":[[{"label":"^B","type":"keys","steps":[{"ctrl":true,"key":"b"}]}],[{"label":"Ctrl","type":"modifier","mod":"ctrl"}]]}`

	for _, c := range []struct {
		name, origin, body string
		want               int
	}{
		{"no origin", "", good, 403},
		{"foreign origin", "https://evil.example", good, 403},
		{"bad json", ts.URL, "{", 400},
		{"bad type", ts.URL, `{"rows":[[{"label":"x","type":"zzz"}]]}`, 400},
		{"empty keys", ts.URL, `{"rows":[[{"label":"x","type":"keys","steps":[]}]]}`, 400},
		{"no rows", ts.URL, `{"rows":[]}`, 400},
		{"four rows", ts.URL, `{"rows":[[],[],[],[]]}`, 400},
		{"flat list from an old page", ts.URL, `[{"label":"^B","type":"keys","steps":[{"ctrl":true,"key":"b"}]}]`, 400},
		{"good", ts.URL, good, 200},
	} {
		if got := status(t, "PUT", url, c.origin, c.body); got != c.want {
			t.Errorf("PUT %s = %d, want %d", c.name, got, c.want)
		}
	}

	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var l layout
	if err := json.NewDecoder(resp.Body).Decode(&l); err != nil {
		t.Fatal(err)
	}
	if len(l.Rows) != 2 || l.Rows[0][0].Label != "^B" || !l.Rows[0][0].Steps[0].Ctrl || l.Rows[1][0].Mod != "ctrl" {
		t.Errorf("unexpected layout after save: %+v", l)
	}
}

// A broken file is reported with the position of the bad button, and a save
// on top of it is refused instead of replacing it.
func TestMacrosAPIReportsBrokenFile(t *testing.T) {
	ts, path := newTestServer(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	broken := `{"rows":[[{"type":"modifier"}]]}`
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(ts.URL + "/api/macros")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusInternalServerError || !strings.Contains(string(body), "row 1, button 1") {
		t.Errorf("GET = %d %q, want 500 naming the button", resp.StatusCode, body)
	}
	if strings.Contains(string(body), path) {
		t.Errorf("the answer shows the file's path: %q", body)
	}
	hdr := map[string]string{"Origin": ts.URL, "If-Match": `"0"`}
	if resp := request(t, "PUT", ts.URL+"/api/macros", "", hdr, `{"rows":[[]]}`); resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("PUT on top of a broken file = %d, want 500", resp.StatusCode)
	}
	if got, _ := os.ReadFile(path); string(got) != broken {
		t.Errorf("broken file overwritten: %q", got)
	}
}

func TestWebSocketOrigin(t *testing.T) {
	ts, _ := newTestServer(t)
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	for _, origin := range []string{"", "https://evil.example"} {
		h := http.Header{}
		if origin != "" {
			h.Set("Origin", origin)
		}
		conn, resp, err := websocket.DefaultDialer.Dial(wsURL, h)
		if err == nil {
			conn.Close()
			t.Errorf("origin %q: upgrade should have been refused", origin)
			continue
		}
		if resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Errorf("origin %q: want 403, got %v", origin, resp)
		}
	}
}

// A page is this site only if scheme, name and port are all the same. The
// scheme matters behind an https proxy: anyone on the user's network can serve
// http://<this host>, and some browsers send the sign-in cookie from there.
func TestOriginMustMatchSchemeHostAndPort(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef0123456789a"
	srv := newServer(config{macrosPath: filepath.Join(t.TempDir(), "m.json"), token: token})
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	host := strings.TrimPrefix(ts.URL, "http://")
	name, _, _ := strings.Cut(host, ":")
	for _, c := range []struct {
		origin, forwardedProto string
		want                   bool
	}{
		{"http://" + host, "", true},
		{"http://" + host, "http", true},
		{"https://" + host, "https", true},
		{"https://" + host, "", true}, // an https proxy that does not say so
		{"http://" + host, "https", false},
		{"http://" + host, "HTTPS", false},
		{"http://" + host, "wss", false}, // Traefik, on a WebSocket upgrade
		{"http://" + host, "https, http", false},
		{"http://" + host, " https,https", false},
		{"http://" + host, "http, https", true}, // the first one is the browser's
		{"http://" + host, "ws", true},
		{"https://" + host, "wss", true},
		{"http://" + name + ":1", "", false},
		{"http://" + name, "", false},
		{"ftp://" + host, "", false},
		{"null", "", false},
		{"null", "https", false},
		{"", "", false},
	} {
		h := http.Header{"Cookie": {authCookie + "=" + token}}
		hdr := map[string]string{"Cookie": authCookie + "=" + token}
		if c.origin != "" {
			h.Set("Origin", c.origin)
			hdr["Origin"] = c.origin
		}
		if c.forwardedProto != "" {
			h.Set("X-Forwarded-Proto", c.forwardedProto)
			hdr["X-Forwarded-Proto"] = c.forwardedProto
		}
		conn, resp, err := websocket.DefaultDialer.Dial("ws://"+host+"/ws", h)
		if err == nil {
			conn.Close()
		} else if resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Errorf("origin %q, proto %q: upgrade: %v, %v", c.origin, c.forwardedProto, resp, err)
		}
		if (err == nil) != c.want {
			t.Errorf("origin %q, proto %q: WebSocket opened = %v, want %v", c.origin, c.forwardedProto, err == nil, c.want)
		}
		want := http.StatusForbidden
		if c.want {
			want = http.StatusOK
		}
		if got := request(t, "PUT", ts.URL+"/api/macros", "", hdr, `{"rows":[[]]}`).StatusCode; got != want {
			t.Errorf("origin %q, proto %q: PUT = %d, want %d", c.origin, c.forwardedProto, got, want)
		}
	}
}

// Over https the browser is told never to open this host over http again, so
// nobody on the network can stand in for it. Every answer says so, refusals too.
func TestHSTSOnlyOverHTTPS(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, c := range []struct{ host, proto, want string }{
		{"", "", ""},
		{"", "http", ""},
		{"", "https", "max-age=31536000"},
		{"evil.example", "https", "max-age=31536000"},
	} {
		resp := request(t, "GET", ts.URL+"/", c.host, map[string]string{"X-Forwarded-Proto": c.proto}, "")
		if got := resp.Header.Get("Strict-Transport-Security"); got != c.want {
			t.Errorf("host %q, proto %q: Strict-Transport-Security = %q, want %q", c.host, c.proto, got, c.want)
		}
	}
}

// A save answers with the stored buttons, exactly as the next load gives them.
func TestSaveAnswersWithWhatIsStored(t *testing.T) {
	ts, _ := newTestServer(t)
	req, _ := http.NewRequest("PUT", ts.URL+"/api/macros",
		strings.NewReader(`{"rows":[[{"type":"text","text":"a","enter":false,"label":"a"}],null]}`))
	req.Header.Set("Origin", ts.URL)
	put, putBody := send(t, req)
	req, _ = http.NewRequest("GET", ts.URL+"/api/macros", nil)
	get, getBody := send(t, req)
	if put.StatusCode != 200 || putBody != getBody || !strings.Contains(putBody, `"label": "a"`) {
		t.Errorf("PUT = %d %q, then GET = %q", put.StatusCode, putBody, getBody)
	}
	if tag := put.Header.Get("X-Macros-ETag"); tag == "" || tag != get.Header.Get("X-Macros-ETag") {
		t.Errorf("tags: PUT %q, GET %q", tag, get.Header.Get("X-Macros-ETag"))
	}
}

func send(t *testing.T, req *http.Request) (*http.Response, string) {
	t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(body)
}

func TestTerminalRoundTrip(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	ts, _ := newTestServer(t)
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Origin": {ts.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	send := func(v any) {
		t.Helper()
		if err := conn.WriteJSON(v); err != nil {
			t.Fatal(err)
		}
	}
	send(clientMsg{T: "r", Cols: 80, Rows: 24})
	send(clientMsg{T: "i", D: "echo kameow-term_$((40+2))\r"})

	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	var out strings.Builder
	for !strings.Contains(out.String(), "kameow-term_42") {
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("did not see command output: %v\ngot: %q", err, out.String())
		}
		out.Write(data)
	}
}

// request sends a request with an explicit Host header and returns the response.
func request(t *testing.T, method, url, host string, hdr map[string]string, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

// A page on a domain re-pointed at 127.0.0.1 (DNS rebinding) is same-origin
// with itself, so only the Host check can refuse it.
func TestHostGuardBlocksDNSRebinding(t *testing.T) {
	srv := newServer(config{
		macrosPath:   filepath.Join(t.TempDir(), "macros.json"),
		allowedHosts: hostList{"term.example.com": true},
	})
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	port := ts.URL[strings.LastIndex(ts.URL, ":"):]
	body := `{"rows":[[]]}`

	for _, c := range []struct {
		host string
		want int
	}{
		{"evil.example" + port, 403},
		{"evil.example", 403},
		{"localhost.evil.example" + port, 403},
		{"term.example.com.evil.example", 403},
		{"localhost" + port, 200},
		{"LOCALHOST" + port, 200},
		{"127.0.0.1" + port, 200},
		{"[::1]" + port, 200},
		{"192.168.1.20" + port, 200},
		{"term.example.com", 200},
		{"Term.Example.com.", 200},
	} {
		origin := "http://" + c.host
		hdr := map[string]string{"Origin": origin}
		if got := request(t, "PUT", ts.URL+"/api/macros", c.host, hdr, body).StatusCode; got != c.want {
			t.Errorf("PUT with Host %q = %d, want %d", c.host, got, c.want)
		}
		if got := request(t, "GET", ts.URL+"/", c.host, nil, "").StatusCode; got != c.want {
			t.Errorf("GET / with Host %q = %d, want %d", c.host, got, c.want)
		}
	}

	// The WebSocket upgrade, which is what hands out the shell, is guarded too.
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	h := http.Header{"Origin": {"http://evil.example" + port}, "Host": {"evil.example" + port}}
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, h)
	if err == nil {
		conn.Close()
		t.Fatal("rebinding-style WebSocket upgrade should have been refused")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("rebinding-style upgrade: want 403, got %v", resp)
	}
}

func TestMacrosConcurrentEdits(t *testing.T) {
	ts, _ := newTestServer(t)
	url := ts.URL + "/api/macros"
	origin := map[string]string{"Origin": ts.URL}
	withTag := func(tag string) map[string]string {
		return map[string]string{"Origin": ts.URL, "If-Match": tag}
	}
	a := `{"rows":[[{"label":"a","type":"text","text":"a"}]]}`
	b := `{"rows":[[{"label":"b","type":"text","text":"b"}]]}`

	tag0 := request(t, "GET", url, "", nil, "").Header.Get("ETag")
	if tag0 == "" {
		t.Fatal("GET /api/macros sent no ETag")
	}

	// Device 1 saves on top of what it loaded.
	resp := request(t, "PUT", url, "", withTag(tag0), a)
	if resp.StatusCode != 200 {
		t.Fatalf("first save = %d, want 200", resp.StatusCode)
	}
	tag1 := resp.Header.Get("ETag")
	if tag1 == "" || tag1 == tag0 {
		t.Fatalf("save returned ETag %q, want a new one (was %q)", tag1, tag0)
	}
	if got := request(t, "GET", url, "", nil, "").Header.Get("ETag"); got != tag1 {
		t.Errorf("GET after save has ETag %q, PUT returned %q", got, tag1)
	}

	// Device 2 still holds the old list: its save must not clobber device 1.
	if got := request(t, "PUT", url, "", withTag(tag0), b).StatusCode; got != http.StatusPreconditionFailed {
		t.Errorf("stale save = %d, want 412", got)
	}
	// A proxy may have weakened the ETag; that still counts as a match.
	if got := request(t, "PUT", url, "", withTag("W/"+tag1), b).StatusCode; got != 200 {
		t.Errorf("save with weakened ETag = %d, want 200", got)
	}
	// Without If-Match the save is unconditional.
	if got := request(t, "PUT", url, "", origin, a).StatusCode; got != 200 {
		t.Errorf("unconditional save = %d, want 200", got)
	}
}

func TestMacrosTooLarge(t *testing.T) {
	ts, _ := newTestServer(t)
	body := `{"rows":[[{"label":"x","type":"text","text":"` + strings.Repeat("x", maxMacrosBytes) + `"}]]}`
	if got := status(t, "PUT", ts.URL+"/api/macros", ts.URL, body); got != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized PUT = %d, want 413", got)
	}
}

// The largest layout validateLayout accepts must fit in the request limit.
func TestMacrosLimitFitsLargestValidList(t *testing.T) {
	text := strings.Repeat("\x01", maxTextRunes) // escaped as \u0001: the worst case
	label := strings.Repeat("\x01", maxLabelRunes)
	l := layout{Rows: make([][]macro, maxRows)}
	for i := 0; i < maxMacros; i++ {
		r := i % maxRows
		l.Rows[r] = append(l.Rows[r], macro{Label: label, Type: "text", Text: text, Enter: true})
	}
	if err := validateLayout(l); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > maxMacrosBytes {
		t.Errorf("largest valid list is %d bytes, over the %d byte request limit", len(data), maxMacrosBytes)
	}
}

func TestNoVendorDirectoryListing(t *testing.T) {
	ts, _ := newTestServer(t)
	if got := status(t, "GET", ts.URL+"/vendor/", "", ""); got != http.StatusNotFound {
		t.Errorf("GET /vendor/ = %d, want 404", got)
	}
}

func TestCSPListsWebSocketHostForIPv6(t *testing.T) {
	ts, _ := newTestServer(t)
	resp := request(t, "GET", ts.URL+"/", "[::1]:7681", nil, "")
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "wss://[::1]:7681") {
		t.Errorf("CSP for an IPv6 host lacks the WebSocket source: %q", csp)
	}
}

// Proxies may drop ETag; X-Macros-ETag carries the same value.
func TestMacrosVersionHeader(t *testing.T) {
	ts, _ := newTestServer(t)
	resp := request(t, "GET", ts.URL+"/api/macros", "", nil, "")
	tag := resp.Header.Get("X-Macros-ETag")
	if tag == "" || tag != resp.Header.Get("ETag") {
		t.Fatalf("X-Macros-ETag %q, ETag %q; want equal and set", tag, resp.Header.Get("ETag"))
	}
	hdr := map[string]string{"Origin": ts.URL, "If-Match": tag}
	resp = request(t, "PUT", ts.URL+"/api/macros", "", hdr, `{"rows":[[]]}`)
	if resp.StatusCode != 200 || resp.Header.Get("X-Macros-ETag") == "" {
		t.Errorf("PUT = %d with X-Macros-ETag %q", resp.StatusCode, resp.Header.Get("X-Macros-ETag"))
	}
}

func TestBinaryBytes(t *testing.T) {
	// An X10 wheel-up report at 1;1, plus a byte above 0x7f and a character
	// that cannot come from xterm.js.
	got := binaryBytes("\x1b[M`!!" + "ÿ" + "一")
	want := []byte{0x1b, '[', 'M', '`', '!', '!', 0xff}
	if string(got) != string(want) {
		t.Errorf("binaryBytes = %q, want %q", got, want)
	}
}

func TestSchemaScript(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, err := http.Get(ts.URL + "/schema.js")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("Content-Type = %q", ct)
	}
	body := new(strings.Builder)
	if _, err := io.Copy(body, resp.Body); err != nil {
		t.Fatal(err)
	}
	js := strings.TrimSpace(body.String())
	const prefix = "var kameowSchema = "
	if !strings.HasPrefix(js, prefix) || !strings.HasSuffix(js, ";") {
		t.Fatalf("unexpected script: %q", js)
	}
	var got buttonSchema
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(js, prefix), ";")), &got); err != nil {
		t.Fatal(err)
	}
	if got.MaxSteps != maxSteps || got.MaxLabel != maxLabelRunes || got.MaxText != maxTextRunes ||
		got.MaxButtons != maxMacros || len(got.KeyNames) != len(keyNames) ||
		got.MaxRows != maxRows || len(got.Modifiers) != len(modifierNames) {
		t.Errorf("schema.js does not match the server limits: %+v", got)
	}
}
