package app

import (
	"errors"
	"log"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"
)

// admission decides whether a request may reach kameow-term at all. Every
// configuration has a credential checked by kameow-term itself, the way sshd
// checks a key even behind a bastion:
//
//   - With Cloudflare Access verification on, every request must carry a
//     valid Access JWT. Any Host is then accepted: a page on a domain
//     re-pointed at 127.0.0.1 (DNS rebinding) never carries the token, and a
//     local process cannot forge one.
//   - With it off, the Host header must be localhost, an IP literal or an
//     allowed host name (against DNS rebinding), and the browser must hold
//     the login token cookie (against other local users and processes).
//   - -no-auth drops the login token, for loopback-only testing. A request
//     that a proxy passed on is refused then: the proxy may serve anyone.
//
// Before any of that, if -allow-ip is set, the TCP peer address must be in
// the list. Only the peer counts: forwarded headers are set by the client
// and never let anyone in.
//
// The Origin check on state-changing requests (sameOrigin) is separate: it
// applies to admitted requests and stops cross-site use of a real session.
type admission struct {
	clients ipList          // allowed peer addresses; empty allows any
	access  *accessVerifier // nil when Access verification is off
	hosts   hostList
	token   string // login token; "" with Access verification or -no-auth
	denied  *rateLimitedLog
}

var (
	// errUnknownHost: the Host header names a host kameow-term does not accept.
	errUnknownHost = errors.New("unknown host (see -allowed-host)")
	// errLoginRequired: the browser has not presented the login token.
	errLoginRequired = errors.New("login required")
	// errProxied: a proxy passed the request on, and there is no login token.
	errProxied = errors.New("-no-auth does not accept requests through a proxy; leave it out and sign in (see -login-url)")
	// errClientAddress: the peer address is not in -allow-ip.
	errClientAddress = errors.New("client address not allowed (see -allow-ip)")
)

// check returns nil when the request is admitted, or the reason it is not.
func (a admission) check(r *http.Request) error {
	if len(a.clients) > 0 && !a.clients.containsPeer(r.RemoteAddr) {
		return errClientAddress
	}
	if a.access != nil {
		_, err := a.access.verify(accessToken(r))
		return err
	}
	if !a.hostAllowed(r.Host) {
		return errUnknownHost
	}
	if a.token == "" { // -no-auth
		if proxied(r) {
			return errProxied
		}
		return nil
	}
	c, err := r.Cookie(authCookie)
	if err != nil || !tokenMatches(c.Value, a.token) {
		return errLoginRequired
	}
	return nil
}

// proxied reports whether a proxy says that it passed the request on. A client
// behind it can add these headers but not take them away.
func proxied(r *http.Request) bool {
	for _, name := range []string{"X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host", "X-Real-Ip", "Forwarded", "Via", "Cf-Connecting-Ip"} {
		if r.Header.Get(name) != "" {
			return true
		}
	}
	return false
}

// loginPaths are reachable without the login token: the sign-in page and
// what it loads. They still need an accepted Host.
var loginPaths = map[string]bool{"/login": true, "/login.js": true, "/app.css": true}

func (a admission) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := a.check(r)
		switch {
		case err == nil:
			next.ServeHTTP(w, r)
		case errors.Is(err, errClientAddress):
			a.denied.printf("refused client %q: not in -allow-ip", r.RemoteAddr)
			http.Error(w, "forbidden: "+err.Error(), http.StatusForbidden)
		case errors.Is(err, errLoginRequired) && loginPaths[r.URL.Path]:
			next.ServeHTTP(w, r)
		case errors.Is(err, errLoginRequired) && r.Method == http.MethodGet && r.URL.Path == "/":
			http.Redirect(w, r, "/login", http.StatusSeeOther)
		case errors.Is(err, errLoginRequired):
			http.Error(w, "unauthorized: sign in at /login", http.StatusUnauthorized)
		case errors.Is(err, errUnknownHost), errors.Is(err, errProxied):
			http.Error(w, "forbidden: "+err.Error(), http.StatusForbidden)
		default:
			a.denied.printf("access denied for %s %q: %v", r.Method, r.URL.Path, err)
			http.Error(w, "forbidden: a valid Cloudflare Access token is required", http.StatusForbidden)
		}
	})
}

func (a admission) hostAllowed(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = normalizeHost(host)
	if host == "" {
		return false
	}
	if host == "localhost" || net.ParseIP(host) != nil {
		return true
	}
	return a.hosts[host]
}

// containsPeer reports whether the peer address of a request ("ip:port")
// is in the list.
func (l ipList) containsPeer(remoteAddr string) bool {
	ap, err := netip.ParseAddrPort(remoteAddr)
	if err != nil {
		return false
	}
	// A zone (fe80::1%en0) would make every Contains false; the list holds
	// no zones, so match the address alone.
	ip := ap.Addr().Unmap().WithZone("")
	for _, p := range l {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// accessToken reads the Access JWT from the header Access adds, or from the
// cookie it sets in the browser.
func accessToken(r *http.Request) string {
	if token := r.Header.Get(accessHeader); token != "" {
		return token
	}
	if c, err := r.Cookie(accessCookie); err == nil {
		return c.Value
	}
	return ""
}

// normalizeHost lower-cases a host name, strips IPv6 brackets and a trailing dot.
func normalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
}

// hostRE matches a host name or IP literal (IPv6 in brackets) with an optional port.
var hostRE = regexp.MustCompile(`^([A-Za-z0-9.-]+|\[[0-9A-Fa-f:.]+\])(:[0-9]{1,5})?$`)

// rateLimitedLog writes at most one line per interval and reports how many
// it dropped, so anyone who can reach the port cannot fill the disk with
// denied requests. A nil *rateLimitedLog drops nothing.
type rateLimitedLog struct {
	interval time.Duration
	mu       sync.Mutex
	last     time.Time
	dropped  int
}

func newRateLimitedLog(interval time.Duration) *rateLimitedLog {
	return &rateLimitedLog{interval: interval}
}

func (l *rateLimitedLog) printf(format string, args ...any) {
	if l == nil {
		log.Printf(format, args...)
		return
	}
	l.mu.Lock()
	now := time.Now()
	if now.Sub(l.last) < l.interval {
		l.dropped++
		l.mu.Unlock()
		return
	}
	dropped := l.dropped
	l.last, l.dropped = now, 0
	l.mu.Unlock()
	if dropped > 0 {
		log.Printf("(%d similar messages suppressed)", dropped)
	}
	log.Printf(format, args...)
}
