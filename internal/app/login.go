package app

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// The login token is kameow-term's own authentication when Cloudflare Access
// verification is off: a random secret kept in a file only the user can
// read. A browser presents it once (from the login URL or the login form)
// and then carries it in an HttpOnly cookie. It plays the part an SSH key
// plays for sshd: without it, a local user or process that can reach the
// port gets nothing.

const (
	authCookie     = "kameow_auth"
	tokenBytes     = 32          // 256 bits
	cookieLifetime = 400 * 86400 // the longest browsers keep a cookie
)

func defaultTokenPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "kameow-term", "token")
}

// loadOrCreateToken returns the login token stored at path, creating it on
// first use. The file must not be readable by group or others.
func loadOrCreateToken(path string) (token string, created bool, err error) {
	if path == "" {
		return "", false, errors.New("no config directory for the login token")
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return createToken(path)
	}
	if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() {
		return "", false, fmt.Errorf("login token %s is not a regular file", path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", false, fmt.Errorf("login token %s is readable by other users; run: chmod 600 %q", path, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	token = strings.TrimSpace(string(data))
	if len(token) < 32 {
		return "", false, fmt.Errorf("login token %s is too short; delete it to generate a new one", path)
	}
	return token, false, nil
}

func createToken(path string) (string, bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", false, err
	}
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", false, err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	// O_EXCL: never write through a file or symlink someone else put there.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", false, err
	}
	if _, err := f.WriteString(token + "\n"); err != nil {
		f.Close()
		return "", false, err
	}
	if err := f.Close(); err != nil {
		return "", false, err
	}
	return token, true, nil
}

// tokenMatches compares in constant time.
func tokenMatches(got, want string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// loginURLs lists the URLs that log a browser in: the listen address, and
// each allowed host name over https (as behind a tunnel).
func loginURLs(cfg config, token string) []string {
	host := cfg.addr
	if h, port, err := net.SplitHostPort(cfg.addr); err == nil && (h == "" || h == "0.0.0.0" || h == "::") {
		host = net.JoinHostPort("127.0.0.1", port)
	}
	urls := []string{"http://" + host + "/login?token=" + token}
	for name := range cfg.allowedHosts {
		urls = append(urls, "https://"+name+"/login?token="+token)
	}
	return urls
}

// setAuthCookie logs the browser in. Secure is set when the browser reached
// kameow-term over https, directly or through a proxy that says so.
func setAuthCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   cookieLifetime,
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteStrictMode,
	})
}

// handleLogin serves GET /login (the form, or ?token= from a login URL) and
// POST /login (the form). A correct token sets the cookie and goes to the
// terminal; a wrong one comes back to the form with ?failed.
func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	want := s.admission.token
	if want == "" { // Access verification or -no-auth: nothing to log in to
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	var got string
	switch r.Method {
	case http.MethodPost:
		if !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		got = r.PostForm.Get("token")
	default:
		got = r.URL.Query().Get("token")
		if got == "" {
			http.ServeFileFS(w, r, s.web, "login.html")
			return
		}
	}
	if !tokenMatches(strings.TrimSpace(got), want) {
		http.Redirect(w, r, "/login?failed", http.StatusSeeOther)
		return
	}
	setAuthCookie(w, r, want)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
