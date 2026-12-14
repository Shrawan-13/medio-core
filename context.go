package ytmusic

import "net/http"

// Innertube client identity. WEB_REMIX is the YouTube Music web client
// (X-Youtube-Client-Name: 67). The version string rotates upstream roughly
// weekly; Client.Bootstrap refreshes it from music.youtube.com, and the
// constant below is only the fallback when bootstrap is disabled/offline.
const (
	DefaultClientName    = "WEB_REMIX"
	DefaultClientHeader  = "67"
	DefaultClientVersion = "1.20261213.16.00-canary_experiment_1.20261208.11.00"
	DefaultHL            = "en"
	// DefaultGL is an empty region hint: the server derives region from IP
	// when gl is omitted, which matches what a cold browser sends before it
	// learns its locale. Pass Config.GL to pin a region (charts, home feed).
	DefaultGL       = ""
	defaultUserData = "Mozilla/5.0 (X11; Linux x86_64; rv:153.0) Gecko/20100101 Firefox/153.0"
	originYTM       = "https://music.youtube.com"
	baseURLYTM      = "https://music.youtube.com/youtubei/v1"
)

// ClientConfig is the innertube `client` descriptor sent with every request.
type ClientConfig struct {
	Name    string // default WEB_REMIX
	Version string // default DefaultClientVersion (or bootstrapped)
	HL      string // interface language, default "en"
	GL      string // content region, e.g. "IN"; empty = server-derived
	// VisitorData is the per-visitor token. Empty triggers bootstrap on
	// first use (unless Config.DisableBootstrap). Continuation tokens are
	// bound to the identity that minted them: rotating visitorData
	// invalidates outstanding continuations.
	VisitorData string
	// PageID is sent as X-Goog-PageId when set (delegated sessions).
	PageID string
	// UserAgent overrides the default browser UA.
	UserAgent string
	// Platform, when set, is sent as the client "platform" field
	// (e.g. "DESKTOP"). Empty by default; the server accepts the minimal
	// descriptor (verified against live traffic 2026-12).
	Platform string
}

func (c *ClientConfig) normalized() ClientConfig {
	out := ClientConfig{
		Name:    DefaultClientName,
		Version: DefaultClientVersion,
		HL:      DefaultHL,
	}
	if c == nil {
		return out
	}
	out = *c
	if out.Name == "" {
		out.Name = DefaultClientName
	}
	if out.Version == "" {
		out.Version = DefaultClientVersion
	}
	if out.HL == "" {
		out.HL = DefaultHL
	}
	return out
}

func (c ClientConfig) payload() map[string]any {
	p := map[string]any{
		"clientName":    c.Name,
		"clientVersion": c.Version,
		"hl":            c.HL,
	}
	if c.GL != "" {
		p["gl"] = c.GL
	}
	if c.VisitorData != "" {
		p["visitorData"] = c.VisitorData
	}
	if c.PageID != "" {
		p["pageId"] = c.PageID
	}
	if c.Platform != "" {
		p["platform"] = c.Platform
	}
	return p
}

// Config configures a Client.
type Config struct {
	Client ClientConfig
	// Auth, when nil, means anonymous access.
	Auth Authenticator
	// HTTPClient overrides the default (30s timeout). Supply a client with
	// a cookie jar / proxy / custom transport here.
	HTTPClient HTTPDoer
	// BaseURL overrides the innertube host (tests use httptest servers).
	BaseURL string
	// DisableBootstrap skips the visitorData/clientVersion refresh. With it
	// set, Client works fully offline against fixtures/proxies.
	DisableBootstrap bool
	// MaxRetries bounds retries on 429/5xx (default 2, 0 disables... use
	// negative to disable; zero means default). Backoff is exponential
	// with jitter-free 200ms base and honours ctx cancellation.
	MaxRetries int
	// OnVisitorData, when set, is called after bootstrap mints/loads a
	// visitorData so the host app can persist it across restarts.
	OnVisitorData func(string)
}

// HTTPDoer is the subset of *http.Client the transport needs.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}
