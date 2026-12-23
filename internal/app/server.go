package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/KameowLLC/kameow-term/web"
)

type server struct {
	macros    *macroStore
	web       fs.FS
	admission admission
}

// newServer builds the HTTP side of kameow-term from a validated config.
func newServer(cfg config) *server {
	defaults, err := fs.ReadFile(web.FS, "macros.default.json")
	if err != nil {
		panic(err)
	}
	return &server{
		macros:    &macroStore{path: cfg.macrosPath, defaults: defaults},
		web:       web.FS,
		admission: admission{clients: cfg.allowedClients, access: cfg.access, hosts: cfg.allowedHosts, token: cfg.token, denied: newRateLimitedLog(time.Second)},
	}
}

func (s *server) handler() http.Handler {
	static := http.FileServer(http.FS(s.web))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, s.web, "index.html")
	})
	mux.HandleFunc("GET /login", s.handleLogin)
	mux.HandleFunc("POST /login", s.handleLogin)
	// /api/session answers 204 to an admitted request; the page uses it to
	// tell a lost sign-in from a lost connection.
	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, f := range []string{"/app.js", "/app.css", "/input.js", "/store.js", "/fonts.js", "/lang.js", "/copy.js", "/login.js"} {
		mux.Handle("GET "+f, static)
	}
	mux.HandleFunc("GET /schema.js", serveSchema)
	mux.Handle("GET /vendor/", noDirListing(static))
	mux.HandleFunc("GET /api/macros", s.getMacros)
	mux.HandleFunc("PUT /api/macros", s.putMacros)
	mux.HandleFunc("GET /ws", s.handleWS)
	return secureHeaders(s.admission.wrap(mux))
}

// noDirListing answers 404 for directory paths instead of listing them.
func noDirListing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Older Safari versions do not match ws:/wss: against 'self', so the
		// request host is listed explicitly once it is known to be well-formed.
		connect := "'self'"
		if hostRE.MatchString(r.Host) {
			connect += " ws://" + r.Host + " wss://" + r.Host
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; connect-src "+connect+
			"; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		// Not "no-referrer": browsers then send the sign-in form with
		// "Origin: null", which sameOrigin refuses.
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		if overHTTPS(r) {
			// From now on the browser opens this host only over https, so
			// nobody on its network can answer for http://<this host>.
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// overHTTPS reports whether the browser reached kameow-term over https,
// directly or through a proxy that says so. A page cannot set this header on
// a WebSocket or a form, and a client that forges it only restricts itself.
// Some proxies (Traefik) name the scheme of a WebSocket wss, and each proxy in
// a chain may add its own; the first one is the browser's.
func overHTTPS(r *http.Request) bool {
	proto, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Proto"), ",")
	proto = strings.ToLower(strings.TrimSpace(proto))
	return r.TLS != nil || proto == "https" || proto == "wss"
}

// sameOrigin reports whether a state-changing request or WebSocket upgrade
// was issued by a page served from this very host. It stops other websites
// from riding on the user's authenticated session. Over https, an http page
// on the same host is another website: anyone on the user's network can serve
// it, and some browsers (Safari) send even a SameSite=Strict cookie from it.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http" && !overHTTPS(r)) &&
		u.Host != "" && strings.EqualFold(u.Host, r.Host)
}

// setTag sends the version of the stored buttons twice: as ETag, and as
// X-Macros-ETag, which proxies leave alone even when they drop or rewrite ETag.
func setTag(w http.ResponseWriter, tag string) {
	w.Header().Set("ETag", tag)
	w.Header().Set("X-Macros-ETag", tag)
}

func (s *server) getMacros(w http.ResponseWriter, _ *http.Request) {
	data, err := s.macros.load()
	if errors.Is(err, errBadMacros) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err != nil {
		http.Error(w, "cannot read macros", http.StatusInternalServerError)
		return
	}
	sendMacros(w, data)
}

// sendMacros answers with a stored configuration and its version.
func sendMacros(w http.ResponseWriter, data []byte) {
	setTag(w, etag(data))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(data)
}

func (s *server) putMacros(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var raw json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMacrosBytes)).Decode(&raw); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			http.Error(w, "key button configuration is too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	// A page loaded before rows existed sends a flat list.
	if len(raw) > 0 && raw[0] == '[' {
		http.Error(w, "the key button format has changed; reload the page", http.StatusBadRequest)
		return
	}
	var l layout
	if err := json.Unmarshal(raw, &l); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	if err := validateLayout(l); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// If-Match carries the ETag the client last loaded. A mismatch means
	// another device saved in between, and saving now would discard its edit.
	data, err := s.macros.save(l, r.Header.Get("If-Match"))
	if errors.Is(err, errMacrosChanged) {
		http.Error(w, "key buttons were changed elsewhere", http.StatusPreconditionFailed)
		return
	}
	if err != nil {
		http.Error(w, "cannot write macros", http.StatusInternalServerError)
		return
	}
	// The page goes on with the stored form, which leaves out empty fields.
	sendMacros(w, data)
}
