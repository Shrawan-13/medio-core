package ytmusic

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Authenticator supplies credentials for innertube requests and applies them
// to an outgoing HTTP request. Implementations must be safe for concurrent
// use. The zero value (no authenticator on a Client) is anonymous access:
// most catalog endpoints work, every library/mutation endpoint requires login.
//
// Three implementations ship with the package:
//
//   - CookieAuth: a browser cookie header (or cookies map / Netscape
//     cookies.txt). Derives the SAPISIDHASH family the 2026 web client sends.
//   - HeaderAuth: a verbatim Authorization header copied from devtools.
//     Survives upstream auth-format changes because the caller controls it.
//   - TokenAuth: an OAuth2 bearer token with a refresh hook, for apps that
//     run their own OAuth flow (Android, desktop companion, ...).
//
// The package deliberately does NOT implement Google password login: there is
// no supported username/password flow for InnerTube, and embedding one would
// be both brittle and unsafe. The supported login flows are: (1) sign in in a
// browser, copy the cookie header / cookies.txt, hand it to CookieAuth;
// (2) run an OAuth flow in the host app and hand the access token to
// TokenAuth. See README "Login".
type Authenticator interface {
	// Apply sets credential headers on req. origin is the request origin
	// ("https://music.youtube.com") used for SAPISIDHASH derivation.
	Apply(req *http.Request, origin string) error
	// LoggedIn reports whether usable credentials are present.
	LoggedIn() bool
}

// CookieAuth authenticates with browser cookies.
//
// It reproduces what the current web client sends: the full Cookie header
// plus an Authorization header carrying up to three hashes, space-joined:
//
//	SAPISIDHASH <ts>_<sha1(ts + " " + SAPISID + " " + origin)>
//	SAPISID1PHASH <ts>_<sha1(ts + " " + __Secure-1PAPISID + " " + origin)>
//	SAPISID3PHASH <ts>_<sha1(ts + " " + __Secure-3PAPISID + " " + origin)>
//
// Each entry is omitted when its cookie is absent, so a header carrying only
// SAPISID still works. Hashes are computed per request (the timestamp must
// be fresh).
type CookieAuth struct {
	// CookieHeader is the raw Cookie header value, e.g. "SID=..; SAPISID=..".
	CookieHeader string
	// AuthUser is sent as X-Goog-AuthUser. The web client defaults it from
	// the account index; "0" is correct for a single-account cookie jar.
	AuthUser string
	// Now overrides the clock (tests). Zero means time.Now.
	Now func() time.Time
}

// cookies parses CookieHeader into a name->value map (last value wins).
func (a *CookieAuth) cookies() map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(a.CookieHeader, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 && kv[0] != "" {
			out[kv[0]] = kv[1]
		}
	}
	return out
}

func sapisidHash(ts int64, value, origin string) string {
	sum := sha1.Sum([]byte(fmt.Sprintf("%d %s %s", ts, value, origin)))
	return fmt.Sprintf("%d_%s", ts, hex.EncodeToString(sum[:]))
}

// Authorization computes the Authorization header value for origin at ts.
func (a *CookieAuth) Authorization(origin string, ts int64) (string, bool) {
	c := a.cookies()
	var parts []string
	if v, ok := c["SAPISID"]; ok && v != "" {
		parts = append(parts, "SAPISIDHASH "+sapisidHash(ts, v, origin))
	}
	if v, ok := c["__Secure-1PAPISID"]; ok && v != "" {
		parts = append(parts, "SAPISID1PHASH "+sapisidHash(ts, v, origin))
	}
	if v, ok := c["__Secure-3PAPISID"]; ok && v != "" {
		parts = append(parts, "SAPISID3PHASH "+sapisidHash(ts, v, origin))
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, " "), true
}

func (a *CookieAuth) Apply(req *http.Request, origin string) error {
	if strings.TrimSpace(a.CookieHeader) == "" {
		return AuthError("empty cookie header")
	}
	now := a.Now
	if now == nil {
		now = time.Now
	}
	ts := now().Unix()
	if ts < 0 {
		return AuthError("system clock before unix epoch")
	}
	req.Header.Set("Cookie", a.CookieHeader)
	req.Header.Set("X-Youtube-Bootstrap-Logged-In", "true")
	au := a.AuthUser
	if au == "" {
		au = "0"
	}
	req.Header.Set("X-Goog-AuthUser", au)
	if h, ok := a.Authorization(origin, ts); ok {
		req.Header.Set("Authorization", h)
	}
	return nil
}

// LoggedIn reports whether the cookie header carries any SAPISID-family
// cookie (without one, Google rejects library/mutation calls).
func (a *CookieAuth) LoggedIn() bool {
	if a == nil {
		return false
	}
	c := a.cookies()
	for _, k := range []string{"SAPISID", "__Secure-1PAPISID", "__Secure-3PAPISID"} {
		if c[k] != "" {
			return true
		}
	}
	return false
}

// CookieAuthFromMap builds CookieAuth from a name->value cookie map.
func CookieAuthFromMap(m map[string]string) *CookieAuth {
	parts := make([]string, 0, len(m))
	// Deterministic order is not required by the server; sort for stable logs.
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		parts = append(parts, k+"="+m[k])
	}
	return &CookieAuth{CookieHeader: strings.Join(parts, "; ")}
}

// ParseCookiesFile parses a Netscape cookies.txt document (as exported by
// browser extensions: columns domain, tailmatch, path, secure, expiry,
// name, value) into CookieAuth. Lines starting with '#' are comments except
// the "#HttpOnly_" prefix, whose cookie is still accepted.
func ParseCookiesFile(text string) (*CookieAuth, error) {
	m := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		httponly := strings.HasPrefix(line, "#HttpOnly_")
		if httponly {
			line = strings.TrimPrefix(line, "#HttpOnly_")
		} else if strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 7 {
			continue
		}
		// Fields split on any whitespace; values never contain spaces.
		name, val := f[5], f[6]
		if name != "" {
			m[name] = val
		}
	}
	if len(m) == 0 {
		return nil, AuthError("no cookies found in cookies file")
	}
	return CookieAuthFromMap(m), nil
}

// HeaderAuth sends a verbatim Authorization header (copied from browser
// devtools, captured by a proxy, or minted by the host app). CookieHeader is
// sent alongside when non-empty.
type HeaderAuth struct {
	Authorization string
	CookieHeader  string
	AuthUser      string
}

// Apply implements Authenticator.
func (a *HeaderAuth) Apply(req *http.Request, origin string) error {
	if strings.TrimSpace(a.Authorization) == "" && strings.TrimSpace(a.CookieHeader) == "" {
		return AuthError("empty Authorization header")
	}
	if a.Authorization != "" {
		req.Header.Set("Authorization", a.Authorization)
	}
	if a.CookieHeader != "" {
		req.Header.Set("Cookie", a.CookieHeader)
		req.Header.Set("X-Youtube-Bootstrap-Logged-In", "true")
	}
	if a.AuthUser != "" {
		req.Header.Set("X-Goog-AuthUser", a.AuthUser)
	}
	return nil
}

// LoggedIn implements Authenticator.
func (a *HeaderAuth) LoggedIn() bool {
	return a != nil && (a.Authorization != "" || a.CookieHeader != "")
}

// TokenAuth sends an OAuth2 bearer token. Refresh, when set, is called to
// obtain a fresh token; the Client calls it on demand (before a request when
// the cached token is empty, and once more after a 401). Implementations
// typically persist tokens themselves.
type TokenAuth struct {
	// AccessToken is the current bearer token (may be empty if Refresh set).
	AccessToken string
	// Refresh returns a fresh access token. Called with the request context.
	Refresh func(ctx context.Context) (string, error)
}

// Apply implements Authenticator.
func (a *TokenAuth) Apply(req *http.Request, origin string) error {
	if a.AccessToken == "" {
		return AuthError("empty access token")
	}
	req.Header.Set("Authorization", "Bearer "+a.AccessToken)
	return nil
}

// LoggedIn implements Authenticator.
func (a *TokenAuth) LoggedIn() bool { return a != nil && a.AccessToken != "" }

// refreshToken is used by Client; returns false when no hook is configured.
func (a *TokenAuth) refreshToken(ctx context.Context) (string, bool, error) {
	if a.Refresh == nil {
		return "", false, nil
	}
	tok, err := a.Refresh(ctx)
	if err != nil {
		return "", true, AuthError("token refresh failed: " + err.Error())
	}
	a.AccessToken = tok
	return tok, true, nil
}
