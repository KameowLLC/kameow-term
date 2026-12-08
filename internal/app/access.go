package app

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Cloudflare Access puts a signed JWT on every request it forwards. Checking
// it here means a request that reaches the port without passing through
// Access (another local user, a misrouted tunnel) is refused.
// https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/authorization-cookie/validating-json/

const (
	accessHeader    = "Cf-Access-Jwt-Assertion"
	accessCookie    = "CF_Authorization"
	accessLeeway    = 60 * time.Second
	accessKeyMaxAge = time.Hour
	accessRefetch   = time.Minute     // floor between fetches triggered by unknown key ids
	accessRetry     = 5 * time.Second // floor between attempts while no key has ever been fetched
	maxTokenBytes   = 16 * 1024
)

var teamRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

type accessVerifier struct {
	issuer   string
	aud      string
	certsURL string
	client   *http.Client
	now      func() time.Time

	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	fetched   time.Time     // last successful fetch
	attempted time.Time     // last fetch attempt, successful or not
	inflight  chan struct{} // closed when the fetch in progress ends; nil when none
}

// newAccessVerifier accepts the team as "myteam", "myteam.cloudflareaccess.com"
// or "https://myteam.cloudflareaccess.com".
func newAccessVerifier(team, aud string) (*accessVerifier, error) {
	team = strings.ToLower(strings.TrimSpace(team))
	team = strings.TrimPrefix(team, "https://")
	team = strings.TrimSuffix(team, "/")
	team = strings.TrimSuffix(team, ".cloudflareaccess.com")
	if !teamRE.MatchString(team) {
		return nil, fmt.Errorf("invalid Access team name %q", team)
	}
	aud = strings.TrimSpace(aud)
	if aud == "" {
		return nil, errors.New("the Access application AUD tag must not be empty")
	}
	issuer := "https://" + team + ".cloudflareaccess.com"
	return &accessVerifier{
		issuer:   issuer,
		aud:      aud,
		certsURL: issuer + "/cdn-cgi/access/certs",
		client:   &http.Client{Timeout: 10 * time.Second},
		now:      time.Now,
	}, nil
}

type jwk struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func (v *accessVerifier) fetchKeys() (map[string]*rsa.PublicKey, error) {
	resp, err := v.client.Get(v.certsURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("certs endpoint returned %s", resp.Status)
	}
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return nil, err
	}
	keys := make(map[string]*rsa.PublicKey)
	for _, k := range doc.Keys {
		if k.Kty != "RSA" || k.Kid == "" {
			continue
		}
		nb, err1 := base64.RawURLEncoding.DecodeString(k.N)
		eb, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(eb) == 0 || len(eb) > 4 {
			continue
		}
		e := 0
		for _, b := range eb {
			e = e<<8 | int(b)
		}
		n := new(big.Int).SetBytes(nb)
		if n.BitLen() < 2048 || e < 3 || e%2 == 0 {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: n, E: e}
	}
	if len(keys) == 0 {
		return nil, errors.New("certs endpoint returned no usable keys")
	}
	return keys, nil
}

// key returns the public key for kid. Keys are cached; an unknown kid (Access
// rotates keys) triggers a refetch. Fetch attempts are rate limited whether
// or not they succeed, so neither unknown key ids nor an unreachable certs
// endpoint can make every request wait on the network. The network call runs
// without holding the lock: while it is in progress, requests whose key is
// cached carry on, and only requests that need the new keys wait for it.
func (v *accessVerifier) key(kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	now := v.now()
	k, ok := v.keys[kid]
	if ok && now.Sub(v.fetched) < accessKeyMaxAge {
		v.mu.Unlock()
		return k, nil
	}
	if ch := v.inflight; ch != nil {
		if ok {
			v.mu.Unlock()
			return k, nil // stale but still valid while the refresh runs
		}
		v.mu.Unlock()
		<-ch
		v.mu.Lock()
		k, ok = v.keys[kid]
		v.mu.Unlock()
		if !ok {
			return nil, errors.New("unknown signing key")
		}
		return k, nil
	}
	floor := accessRefetch
	if v.keys == nil {
		floor = accessRetry
	}
	if !v.attempted.IsZero() && now.Sub(v.attempted) < floor {
		defer v.mu.Unlock()
		if ok {
			return k, nil
		}
		if v.keys == nil {
			return nil, errors.New("no Access signing keys available yet")
		}
		return nil, errors.New("unknown signing key")
	}
	v.attempted = now
	ch := make(chan struct{})
	v.inflight = ch
	v.mu.Unlock()

	keys, err := v.fetchKeys()

	v.mu.Lock()
	if err == nil {
		v.keys, v.fetched = keys, now
	}
	v.inflight = nil
	close(ch)
	fresh, found := v.keys[kid]
	v.mu.Unlock()
	if err != nil {
		if ok {
			return k, nil // keep serving with the cached key while the endpoint is down
		}
		return nil, fmt.Errorf("cannot fetch Access signing keys: %w", err)
	}
	if !found {
		return nil, errors.New("unknown signing key")
	}
	return fresh, nil
}

// audience accepts both forms the JWT spec allows: a string or a list.
type audience []string

func (a *audience) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*a = audience{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*a = many
	return nil
}

type accessClaims struct {
	Aud   audience `json:"aud"`
	Iss   string   `json:"iss"`
	Exp   int64    `json:"exp"`
	Nbf   int64    `json:"nbf"`
	Email string   `json:"email"`
	Sub   string   `json:"sub"`
}

// verify checks signature, algorithm, issuer, audience and validity period.
func (v *accessVerifier) verify(token string) (*accessClaims, error) {
	if token == "" {
		return nil, errors.New("no Access token")
	}
	if len(token) > maxTokenBytes {
		return nil, errors.New("token too large")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed token")
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("malformed token header")
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if json.Unmarshal(headerJSON, &header) != nil {
		return nil, errors.New("malformed token header")
	}
	// Only RS256 is ever accepted; "none" and HMAC variants must not get through.
	if header.Alg != "RS256" {
		return nil, fmt.Errorf("unexpected signing algorithm %q", header.Alg)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("malformed token signature")
	}
	key, err := v.key(header.Kid)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return nil, errors.New("bad signature")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("malformed token payload")
	}
	var c accessClaims
	if json.Unmarshal(payload, &c) != nil {
		return nil, errors.New("malformed token payload")
	}
	if c.Iss != v.issuer {
		return nil, errors.New("wrong issuer")
	}
	audOK := false
	for _, a := range c.Aud {
		if a == v.aud {
			audOK = true
		}
	}
	if !audOK {
		return nil, errors.New("wrong audience")
	}
	now := v.now()
	if c.Exp == 0 || now.After(time.Unix(c.Exp, 0).Add(accessLeeway)) {
		return nil, errors.New("token expired")
	}
	if c.Nbf != 0 && now.Before(time.Unix(c.Nbf, 0).Add(-accessLeeway)) {
		return nil, errors.New("token not valid yet")
	}
	return &c, nil
}
