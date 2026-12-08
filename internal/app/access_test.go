package app

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testTeam = "myteam"
	testAud  = "aud-tag-0123456789"
	testIss  = "https://myteam.cloudflareaccess.com"
)

var b64 = base64.RawURLEncoding

type testIdP struct {
	t       *testing.T
	keys    map[string]*rsa.PrivateKey
	fetches atomic.Int32
	srv     *httptest.Server
}

func newTestIdP(t *testing.T, kids ...string) *testIdP {
	t.Helper()
	idp := &testIdP{t: t, keys: map[string]*rsa.PrivateKey{}}
	for _, kid := range kids {
		idp.addKey(kid)
	}
	idp.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		idp.fetches.Add(1)
		var doc struct {
			Keys []jwk `json:"keys"`
		}
		for kid, k := range idp.keys {
			doc.Keys = append(doc.Keys, jwk{
				Kid: kid, Kty: "RSA",
				N: b64.EncodeToString(k.N.Bytes()),
				E: b64.EncodeToString(big.NewInt(int64(k.E)).Bytes()),
			})
		}
		_ = json.NewEncoder(w).Encode(doc)
	}))
	t.Cleanup(idp.srv.Close)
	return idp
}

func (idp *testIdP) addKey(kid string) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		idp.t.Fatal(err)
	}
	idp.keys[kid] = k
}

func (idp *testIdP) verifier() *accessVerifier {
	v, err := newAccessVerifier(testTeam, testAud)
	if err != nil {
		idp.t.Fatal(err)
	}
	v.certsURL = idp.srv.URL
	return v
}

func (idp *testIdP) sign(kid string, header, claims map[string]any) string {
	h, _ := json.Marshal(header)
	c, _ := json.Marshal(claims)
	signing := b64.EncodeToString(h) + "." + b64.EncodeToString(c)
	digest := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, idp.keys[kid], crypto.SHA256, digest[:])
	if err != nil {
		idp.t.Fatal(err)
	}
	return signing + "." + b64.EncodeToString(sig)
}

func goodClaims() map[string]any {
	now := time.Now()
	return map[string]any{
		"aud":   []string{testAud},
		"iss":   testIss,
		"exp":   now.Add(time.Hour).Unix(),
		"nbf":   now.Add(-time.Minute).Unix(),
		"email": "me@example.com",
	}
}

func rs256(kid string) map[string]any { return map[string]any{"alg": "RS256", "kid": kid} }

func TestAccessVerify(t *testing.T) {
	idp := newTestIdP(t, "k1")
	v := idp.verifier()

	with := func(mut func(map[string]any)) map[string]any {
		c := goodClaims()
		mut(c)
		return c
	}
	valid := idp.sign("k1", rs256("k1"), goodClaims())
	parts := strings.Split(valid, ".")

	// HS256 token "signed" with the public modulus: the classic algorithm-confusion attack.
	hsHeader, _ := json.Marshal(map[string]any{"alg": "HS256", "kid": "k1"})
	hsSigning := b64.EncodeToString(hsHeader) + "." + parts[1]
	mac := hmac.New(sha256.New, idp.keys["k1"].N.Bytes())
	mac.Write([]byte(hsSigning))
	hsToken := hsSigning + "." + b64.EncodeToString(mac.Sum(nil))

	noneHeader, _ := json.Marshal(map[string]any{"alg": "none"})

	// A payload swapped under somebody else's valid signature.
	otherPayload, _ := json.Marshal(with(func(c map[string]any) { c["email"] = "attacker@example.com" }))

	cases := []struct {
		name  string
		token string
		ok    bool
	}{
		{"valid", valid, true},
		{"aud as string", idp.sign("k1", rs256("k1"), with(func(c map[string]any) { c["aud"] = testAud })), true},
		{"aud among several", idp.sign("k1", rs256("k1"), with(func(c map[string]any) { c["aud"] = []string{"other", testAud} })), true},
		{"empty", "", false},
		{"garbage", "not-a-token", false},
		{"expired", idp.sign("k1", rs256("k1"), with(func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() })), false},
		{"no exp", idp.sign("k1", rs256("k1"), with(func(c map[string]any) { delete(c, "exp") })), false},
		{"not yet valid", idp.sign("k1", rs256("k1"), with(func(c map[string]any) { c["nbf"] = time.Now().Add(time.Hour).Unix() })), false},
		{"wrong aud", idp.sign("k1", rs256("k1"), with(func(c map[string]any) { c["aud"] = []string{"someone-else"} })), false},
		{"missing aud", idp.sign("k1", rs256("k1"), with(func(c map[string]any) { delete(c, "aud") })), false},
		{"wrong issuer", idp.sign("k1", rs256("k1"), with(func(c map[string]any) { c["iss"] = "https://evil.cloudflareaccess.com" })), false},
		{"alg none", b64.EncodeToString(noneHeader) + "." + parts[1] + ".", false},
		{"alg HS256 confusion", hsToken, false},
		{"unknown kid", idp.sign("k1", rs256("nope"), goodClaims()), false},
		{"tampered payload", parts[0] + "." + b64.EncodeToString(otherPayload) + "." + parts[2], false},
		{"truncated signature", parts[0] + "." + parts[1] + "." + parts[2][:20], false},
		{"oversized", valid + strings.Repeat("A", maxTokenBytes), false},
	}
	for _, c := range cases {
		claims, err := v.verify(c.token)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok = %v", c.name, err, c.ok)
		}
		if c.ok && err == nil && claims.Email != "me@example.com" {
			t.Errorf("%s: email = %q", c.name, claims.Email)
		}
	}
}

func TestAccessKeyRotationAndCaching(t *testing.T) {
	idp := newTestIdP(t, "k1")
	v := idp.verifier()
	clock := time.Now()
	v.now = func() time.Time { return clock }

	for i := 0; i < 5; i++ {
		if _, err := v.verify(idp.sign("k1", rs256("k1"), goodClaims())); err != nil {
			t.Fatal(err)
		}
	}
	if n := idp.fetches.Load(); n != 1 {
		t.Errorf("keys fetched %d times for 5 verifications, want 1", n)
	}

	// Unknown key ids must not let a client hammer the certs endpoint.
	for i := 0; i < 5; i++ {
		_, _ = v.verify(idp.sign("k1", rs256("bogus"), goodClaims()))
	}
	if n := idp.fetches.Load(); n != 1 {
		t.Errorf("unknown kid caused %d fetches inside the refetch window, want 1", n)
	}

	// Access rotates in a new key: it is picked up once the window has passed.
	idp.addKey("k2")
	clock = clock.Add(accessRefetch + time.Second)
	if _, err := v.verify(idp.sign("k2", rs256("k2"), goodClaims())); err != nil {
		t.Errorf("token signed with rotated key rejected: %v", err)
	}

	// With the certs endpoint down, cached keys keep working.
	idp.srv.Close()
	clock = clock.Add(accessKeyMaxAge + time.Minute)
	claims := goodClaims()
	claims["exp"] = clock.Add(time.Hour).Unix()
	if _, err := v.verify(idp.sign("k1", rs256("k1"), claims)); err != nil {
		t.Errorf("cached key should survive a certs outage: %v", err)
	}
}

func TestAccessMiddleware(t *testing.T) {
	idp := newTestIdP(t, "k1")
	srv := newServer(config{macrosPath: filepath.Join(t.TempDir(), "macros.json"), access: idp.verifier()})
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	token := idp.sign("k1", rs256("k1"), goodClaims())

	get := func(path string, set func(*http.Request)) int {
		req, _ := http.NewRequest("GET", ts.URL+path, nil)
		if set != nil {
			set(req)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	header := func(tok string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set(accessHeader, tok) }
	}

	for _, path := range []string{"/", "/app.js", "/vendor/xterm.js", "/api/macros", "/ws"} {
		if got := get(path, nil); got != http.StatusForbidden {
			t.Errorf("GET %s without token = %d, want 403", path, got)
		}
		if got := get(path, header("bad.token.here")); got != http.StatusForbidden {
			t.Errorf("GET %s with bad token = %d, want 403", path, got)
		}
	}
	if got := get("/", header(token)); got != http.StatusOK {
		t.Errorf("GET / with header token = %d, want 200", got)
	}
	cookie := func(r *http.Request) { r.AddCookie(&http.Cookie{Name: accessCookie, Value: token}) }
	if got := get("/api/macros", cookie); got != http.StatusOK {
		t.Errorf("GET /api/macros with cookie token = %d, want 200", got)
	}
}

func TestNewAccessVerifier(t *testing.T) {
	for _, team := range []string{"myteam", "MyTeam", "myteam.cloudflareaccess.com", "https://myteam.cloudflareaccess.com/"} {
		v, err := newAccessVerifier(team, testAud)
		if err != nil || v.issuer != testIss || v.certsURL != testIss+"/cdn-cgi/access/certs" {
			t.Errorf("team %q: issuer = %v, err = %v", team, v, err)
		}
	}
	for _, team := range []string{"", "evil.example.com", "a/b", "team.cloudflareaccess.com.evil.io", "-x"} {
		if _, err := newAccessVerifier(team, testAud); err == nil {
			t.Errorf("team %q should be rejected", team)
		}
	}
	if _, err := newAccessVerifier("myteam", " "); err == nil {
		t.Error("empty AUD should be rejected")
	}
}

// While the certs endpoint is unreachable and no key was ever fetched, a
// burst of requests must not each wait on a fresh fetch.
func TestAccessFetchBackoff(t *testing.T) {
	idp := newTestIdP(t, "k1")
	v := idp.verifier()
	clock := time.Now()
	v.now = func() time.Time { return clock }
	token := idp.sign("k1", rs256("k1"), goodClaims())

	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		idp.fetches.Add(1)
		http.Error(w, "down", http.StatusBadGateway)
	}))
	t.Cleanup(down.Close)
	v.certsURL = down.URL
	for i := 0; i < 5; i++ {
		if _, err := v.verify(token); err == nil {
			t.Fatal("verify should fail while no keys are available")
		}
	}
	if n := idp.fetches.Load(); n != 1 {
		t.Errorf("certs endpoint hit %d times inside the retry window, want 1", n)
	}

	// After the retry window the endpoint is tried again and recovers.
	v.certsURL = idp.srv.URL
	clock = clock.Add(accessRetry + time.Second)
	if _, err := v.verify(token); err != nil {
		t.Errorf("verify after the endpoint recovered: %v", err)
	}
}

// A slow certs endpoint must not stall requests whose key is cached.
func TestAccessFetchDoesNotBlockCachedKeys(t *testing.T) {
	idp := newTestIdP(t, "k1")
	gate := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-gate
		resp, err := http.Get(idp.srv.URL)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(w, resp.Body)
	}))
	t.Cleanup(slow.Close)
	t.Cleanup(func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
	})

	v := idp.verifier()
	var mu sync.Mutex
	clock := time.Now()
	v.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	good := idp.sign("k1", rs256("k1"), goodClaims())
	if _, err := v.verify(good); err != nil { // first fetch, fast
		t.Fatal(err)
	}

	v.certsURL = slow.URL
	mu.Lock()
	clock = clock.Add(accessRefetch + time.Second)
	mu.Unlock()
	go func() { _, _ = v.verify(idp.sign("k1", rs256("rotated"), goodClaims())) }() // starts a slow fetch
	time.Sleep(100 * time.Millisecond)

	done := make(chan error, 1)
	go func() { _, err := v.verify(good); done <- err }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("cached key: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a request with a cached key waited for the slow fetch")
	}
	close(gate)
}
