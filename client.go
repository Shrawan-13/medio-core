package ytmusic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Client is a YouTube Music InnerTube client (metadata + library mutations;
// it never resolves playable stream URLs). A Client is safe for concurrent
// use. Construct with NewClient.
type Client struct {
	cfg     Config
	cc      ClientConfig
	baseURL string
	http    HTTPDoer

	mu            sync.Mutex
	bootstrapped  bool
	bootstrapErr  error
	visitorData   string
	clientVersion string
}

// NewClient returns a Client for cfg (zero Config = anonymous defaults).
func NewClient(cfg Config) *Client {
	c := &Client{cfg: cfg, cc: cfg.Client.normalized(), baseURL: baseURLYTM}
	if cfg.BaseURL != "" {
		c.baseURL = strings.TrimRight(cfg.BaseURL, "/")
	}
	if cfg.HTTPClient != nil {
		c.http = cfg.HTTPClient
	} else {
		c.http = &http.Client{Timeout: 30 * time.Second}
	}
	c.visitorData = c.cc.VisitorData
	c.clientVersion = c.cc.Version
	return c
}

// LoggedIn reports whether credentials are configured and look usable.
func (c *Client) LoggedIn() bool {
	return c.cfg.Auth != nil && c.cfg.Auth.LoggedIn()
}

// RequireAuth returns a KindAuth error when anonymous. Library and mutation
// endpoints call this so failures are explicit instead of opaque API errors.
func (c *Client) RequireAuth() error {
	if !c.LoggedIn() {
		return AuthError("login required: configure Config.Auth (CookieAuth, HeaderAuth or TokenAuth)")
	}
	return nil
}

// VisitorData returns the current visitorData token ("" before bootstrap).
func (c *Client) VisitorData() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.visitorData
}

// SetVisitorData installs a persisted visitorData token. Note: continuations
// minted under a different visitorData may fail; reset pagers after calling.
func (c *Client) SetVisitorData(v string) {
	c.mu.Lock()
	c.visitorData = v
	c.cc.VisitorData = v
	c.mu.Unlock()
	if c.cfg.OnVisitorData != nil && v != "" {
		c.cfg.OnVisitorData(v)
	}
}

// ClientVersion returns the innertube client version in use.
func (c *Client) ClientVersion() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.clientVersion
}

func (c *Client) userAgent() string {
	if c.cc.UserAgent != "" {
		return c.cc.UserAgent
	}
	return defaultUserData
}

func (c *Client) retries() int {
	if c.cfg.MaxRetries < 0 {
		return 0
	}
	if c.cfg.MaxRetries == 0 {
		return 2
	}
	return c.cfg.MaxRetries
}

// requestOptions carries per-call transport variations.
type requestOptions struct {
	// queryContinuation, when set, switches the call to the search-style
	// continuation wire format: the token travels in the URL query
	// (?ctoken=&continuation=&type=next&itct=) and the body carries only
	// the context. Continuation tokens are opaque; never parse them.
	queryContinuation string
	itct              string
	// rawBody, when non-nil, replaces the merged body entirely (the caller
	// already included context). Used by player-adjacent calls.
	rawBody bool
}

// doToken is the result of one endpoint call: decoded JSON plus raw bytes.
type doToken struct {
	JSON any
	Raw  []byte
}

func (c *Client) endpointURL(endpoint string, opts requestOptions) string {
	u := c.baseURL + "/" + endpoint + "?prettyPrint=false"
	if opts.queryContinuation != "" {
		q := url.Values{}
		q.Set("ctoken", opts.queryContinuation)
		q.Set("continuation", opts.queryContinuation)
		q.Set("type", "next")
		if opts.itct != "" {
			q.Set("itct", opts.itct)
		}
		u += "&" + q.Encode()
	}
	return u
}

func (c *Client) contextPayload() map[string]any {
	c.mu.Lock()
	vd := c.visitorData
	ver := c.clientVersion
	c.mu.Unlock()
	cc := c.cc
	cc.VisitorData = vd
	if ver != "" {
		cc.Version = ver
	}
	inner := map[string]any{"client": cc.payload()}
	if c.LoggedIn() {
		inner["user"] = map[string]any{"lockedSafetyMode": false}
	}
	return inner
}

// do performs one (retried) endpoint call and decodes the JSON response.
func (c *Client) do(ctx context.Context, endpoint string, body map[string]any, opts requestOptions) (doToken, error) {
	if err := c.ensureBootstrap(ctx); err != nil {
		// Bootstrap failure is soft: anonymous catalog calls usually still
		// work with the fallback version and no visitorData. Only surface
		// it when the caller cancelled.
		if ctx.Err() != nil {
			return doToken{}, Transport(ctx.Err())
		}
	}
	payload := map[string]any{}
	for k, v := range body {
		payload[k] = v
	}
	if !opts.rawBody {
		payload["context"] = c.contextPayload()
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return doToken{}, JSON(err)
	}

	maxRetries := c.retries()
	refreshed := false
	for attempt := 0; ; attempt++ {
		respRaw, status, herr := c.roundTrip(ctx, endpoint, raw, opts)
		if herr != nil {
			if attempt < maxRetries && ctx.Err() == nil {
				if !sleepBackoff(ctx, attempt) {
					return doToken{}, Transport(ctx.Err())
				}
				continue
			}
			return doToken{}, herr
		}
		if status >= 400 {
			e := apiError(status, respRaw)
			// One token-refresh retry for OAuth clients.
			if e.Kind == KindAuth && !refreshed {
				if ta, ok := c.cfg.Auth.(*TokenAuth); ok {
					if _, hasHook, rerr := ta.refreshToken(ctx); hasHook && rerr == nil {
						refreshed = true
						continue
					}
				}
			}
			if (status == 429 || status >= 500) && attempt < maxRetries && ctx.Err() == nil {
				if !sleepBackoff(ctx, attempt) {
					return doToken{}, Transport(ctx.Err())
				}
				continue
			}
			return doToken{}, e
		}
		v, derr := decodeJSON(respRaw)
		if derr != nil {
			return doToken{}, derr
		}
		return doToken{JSON: v, Raw: respRaw}, nil
	}
}

func sleepBackoff(ctx context.Context, attempt int) bool {
	d := 200 * time.Millisecond << attempt
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (c *Client) roundTrip(ctx context.Context, endpoint string, raw []byte, opts requestOptions) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpointURL(endpoint, opts), bytes.NewReader(raw))
	if err != nil {
		return nil, 0, Transport(err)
	}
	req.Header.Set("User-Agent", c.userAgent())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", originYTM)
	req.Header.Set("Referer", originYTM+"/")
	req.Header.Set("X-Youtube-Client-Name", DefaultClientHeader)
	req.Header.Set("X-Youtube-Client-Version", c.ClientVersion())
	if vd := c.VisitorData(); vd != "" {
		// The response header carries the canonical (possibly re-minted)
		// id; requests use the token from the context payload as well.
		req.Header.Set("X-Goog-Visitor-Id", vd)
	}
	if c.cc.PageID != "" {
		req.Header.Set("X-Goog-PageId", c.cc.PageID)
	}
	if c.cfg.Auth != nil {
		if ta, ok := c.cfg.Auth.(*TokenAuth); ok && ta.AccessToken == "" {
			if _, _, rerr := ta.refreshToken(ctx); rerr != nil {
				return nil, 0, rerr
			}
		}
		if err := c.cfg.Auth.Apply(req, originYTM); err != nil {
			return nil, 0, err
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, Transport(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, IO(err)
	}
	// Adopt a re-minted visitor id from the response header when present.
	if hv := resp.Header.Get("X-Goog-Visitor-Id"); hv != "" && hv != c.VisitorData() {
		c.SetVisitorData(hv)
	}
	return body, resp.StatusCode, nil
}

func apiError(status int, body []byte) *Error {
	msg := ""
	reason := ""
	if v, err := decodeJSON(body); err == nil {
		if m, ok := v.(map[string]any); ok {
			if eo, ok := m["error"].(map[string]any); ok {
				msg, _ = eo["message"].(string)
				reason, _ = eo["status"].(string)
			}
		}
	}
	if msg == "" {
		msg = fmt.Sprintf("HTTP %d", status)
	}
	if status == 401 || status == 403 || strings.Contains(reason, "LOGIN_REQUIRED") || strings.Contains(msg, "Login required") {
		return &Error{Kind: KindAuth, Status: status, Msg: msg}
	}
	if reason != "" {
		msg = reason + ": " + msg
	}
	return &Error{Kind: KindAPI, Status: status, Msg: msg}
}

func decodeJSON(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, JSON(err)
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return nil, JSON(fmt.Errorf("unexpected trailing data"))
		}
		return nil, JSON(err)
	}
	return v, nil
}

// --- bootstrap -------------------------------------------------------------

var (
	reClientVersion = regexp.MustCompile(`"(?:INNERTUBE_CLIENT_VERSION)"\s*[:=]\s*"([^"]+)"`)
	reVisitorData   = regexp.MustCompile(`"VISITOR_DATA"\s*[:=]\s*"([^"]+)"`)
)

// ensureBootstrap lazily mints visitorData and refreshes the client version
// once per Client. Failures are cached only for the version scrape; a failed
// visitor mint is retried on the next call.
func (c *Client) ensureBootstrap(ctx context.Context) error {
	c.mu.Lock()
	if c.bootstrapped || c.cfg.DisableBootstrap {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	if c.visitorData == "" {
		vd, err := c.fetchVisitorData(ctx)
		if err == nil && vd != "" {
			c.SetVisitorData(vd)
		}
	}
	ver, _ := c.fetchClientVersion(ctx)
	c.mu.Lock()
	if ver != "" {
		c.clientVersion = ver
	}
	c.bootstrapped = true
	c.mu.Unlock()
	return nil
}

// Bootstrap forces the one-time visitor/version refresh now. It is safe to
// call explicitly at app start; otherwise the first request does it.
func (c *Client) Bootstrap(ctx context.Context) error { return c.ensureBootstrap(ctx) }

// fetchVisitorData POSTs youtubei/v1/visitor_id with a minimal WEB context.
func (c *Client) fetchVisitorData(ctx context.Context) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"context": map[string]any{"client": map[string]any{
			"clientName": "WEB", "clientVersion": "2.20240101.00.00", "hl": c.cc.HL,
		}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/visitor_id?prettyPrint=false", bytes.NewReader(body))
	if err != nil {
		return "", Transport(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", c.userAgent())
	resp, err := c.http.Do(req)
	if err != nil {
		return "", Transport(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", IO(err)
	}
	if v, err := decodeJSON(raw); err == nil {
		if m, ok := v.(map[string]any); ok {
			if rc, ok := m["responseContext"].(map[string]any); ok {
				if s, ok := rc["visitorData"].(string); ok && s != "" {
					return s, nil
				}
			}
		}
	}
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return "", MissingField("visitorData")
	}
	return s, nil
}

// fetchClientVersion scrapes INNERTUBE_CLIENT_VERSION from the web page.
func (c *Client) fetchClientVersion(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, originYTM+"/", nil)
	if err != nil {
		return "", Transport(err)
	}
	req.Header.Set("User-Agent", c.userAgent())
	resp, err := c.http.Do(req)
	if err != nil {
		return "", Transport(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", IO(err)
	}
	// The page embeds several version strings (player config vs the
	// ytcfg browse identity); the live browse identity is the longest.
	best := ""
	for _, m := range reClientVersion.FindAllSubmatch(raw, -1) {
		if len(m) > 1 && len(string(m[1])) > len(best) {
			best = string(m[1])
		}
	}
	if best != "" {
		return best, nil
	}
	return "", MissingField("INNERTUBE_CLIENT_VERSION")
}

// Get performs a plain HTTP GET (HTML pages / assets). Non-2xx is not an
// error; the body is returned as-is, matching browser behaviour.
func (c *Client) Get(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", Transport(err)
	}
	req.Header.Set("User-Agent", c.userAgent())
	resp, err := c.http.Do(req)
	if err != nil {
		return "", Transport(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", IO(err)
	}
	return string(body), nil
}
