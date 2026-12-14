// Package ytmusic is the gomobile-bindable Android surface of the
// ytmusic library (github.com/TeamShryne/medio-core).
//
// Every exported method survives `gomobile bind`: signatures use only
// string / bool / int64 / error, and results are JSON strings decoded
// from the exact types the Go library returns (lossless — including
// per-item Raw nodes; only the duplicated top-level Page.Raw is
// stripped to keep payloads sane). The Kotlin app parses the JSON
// (see README in this directory for data-class shapes).
//
// A Session is safe for concurrent use. Keep one per process:
// continuation tokens are bound to the visitor identity that minted
// them, so swapping sessions mid-scroll invalidates in-flight tokens.
package ytmusic

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	core "github.com/TeamShryne/medio-core"
)

const requestTimeout = 60 * time.Second

// Search filter params (untyped constants bind as Java fields; the
// authoritative source remains the chip cloud in any unfiltered
// search response — see SearchPage.Filters on the Go side).
const (
	SearchParamAll                = ""
	SearchParamSongs              = core.SearchParamSongs
	SearchParamVideos             = core.SearchParamVideos
	SearchParamAlbums             = core.SearchParamAlbums
	SearchParamArtists            = core.SearchParamArtists
	SearchParamFeaturedPlaylists  = core.SearchParamFeaturedPlaylists
	SearchParamCommunityPlaylists = core.SearchParamCommunityPlaylists
	SearchParamProfiles           = core.SearchParamProfiles
	SearchParamEpisodes           = core.SearchParamEpisodes
	SearchParamPodcasts           = core.SearchParamPodcasts
)

// Session wraps a core.Client for gomobile binding.
type Session struct {
	client *core.Client
	cfg    core.Config
}

// NewSession returns an anonymous session (catalog endpoints work;
// library/mutations need SetCookieHeader / SetCookiesText first).
func NewSession() *Session {
	cfg := core.Config{}
	return &Session{client: core.NewClient(cfg), cfg: cfg}
}

// NewSessionWithLocale returns an anonymous session pinned to hl/gl
// (interface language / content region, e.g. "en"/"IN").
func NewSessionWithLocale(hl, gl string) *Session {
	cfg := core.Config{Client: core.ClientConfig{HL: hl, GL: gl}}
	return &Session{client: core.NewClient(cfg), cfg: cfg}
}

func (s *Session) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), requestTimeout)
}

// --- identity / auth --------------------------------------------------------

// Bootstrap mints visitorData and refreshes the client version (also
// lazy on first request; call explicitly at app start).
func (s *Session) Bootstrap() error {
	ctx, cancel := s.ctx()
	defer cancel()
	return s.client.Bootstrap(ctx)
}

// VisitorData returns the current visitor token ("" before bootstrap).
func (s *Session) VisitorData() string { return s.client.VisitorData() }

// SetVisitorData installs a persisted visitor token.
func (s *Session) SetVisitorData(v string) { s.client.SetVisitorData(v) }

// ClientVersion returns the innertube client version in use.
func (s *Session) ClientVersion() string { return s.client.ClientVersion() }

// LoggedIn reports whether usable credentials are configured.
func (s *Session) LoggedIn() bool { return s.client.LoggedIn() }

// SetCookieHeader installs browser-cookie auth from a raw Cookie header
// value ("SAPISID=…; SID=…; …"). Derives SAPISIDHASH-family headers
// per request on the Go side.
func (s *Session) SetCookieHeader(cookieHeader string) error {
	auth := &core.CookieAuth{CookieHeader: strings.TrimSpace(cookieHeader)}
	if !auth.LoggedIn() {
		return core.AuthError("no SAPISID-family cookie in header")
	}
	s.cfg.Auth = auth
	s.client = core.NewClient(s.cfg)
	// Preserve identity pinned before login.
	return nil
}

// SetCookiesText installs auth from Netscape cookies.txt contents
// (falls back to treating the text as a raw Cookie header).
func (s *Session) SetCookiesText(text string) error {
	auth, err := core.ParseCookiesFile(text)
	if err != nil {
		auth = &core.CookieAuth{CookieHeader: strings.TrimSpace(text)}
	}
	if !auth.LoggedIn() {
		return core.AuthError("no SAPISID-family cookie in text")
	}
	s.cfg.Auth = auth
	s.client = core.NewClient(s.cfg)
	return nil
}

// Logout drops credentials and returns to anonymous access.
func (s *Session) Logout() {
	s.cfg.Auth = nil
	s.client = core.NewClient(s.cfg)
}

// --- JSON plumbing ----------------------------------------------------------

func toJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", core.JSON(err)
	}
	// Strip duplicated top-level Raw (Page.Raw duplicates every item's
	// Raw); item-level Raw nodes are kept for losslessness.
	var decoded any
	if err := json.Unmarshal(b, &decoded); err == nil {
		decoded = stripTopRaw(decoded, 0)
		b2, err := json.Marshal(decoded)
		if err == nil {
			b = b2
		}
	}
	return string(b), nil
}

func stripTopRaw(v any, depth int) any {
	if depth > 2 {
		return v
	}
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if k == "Raw" && depth <= 2 {
				continue
			}
			out[k] = stripTopRaw(val, depth+1)
		}
		return out
	case []any:
		for i := range x {
			x[i] = stripTopRaw(x[i], depth+1)
		}
		return x
	default:
		return v
	}
}

// --- catalog ----------------------------------------------------------------

// Home returns the homepage JSON (Page shape). Pass params="" for the
// default feed, or a chip's BrowseParams to open that chip's page.
func (s *Session) Home(params string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	p, err := s.client.HomeWithParams(ctx, params)
	if err != nil {
		return "", err
	}
	return toJSON(p)
}

// Explore returns the explore page. NewReleases and Charts are tabs.
func (s *Session) Explore() (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	p, err := s.client.Explore(ctx)
	if err != nil {
		return "", err
	}
	return toJSON(p)
}

// NewReleases returns the new-releases tab page.
func (s *Session) NewReleases() (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	p, err := s.client.NewReleases(ctx)
	if err != nil {
		return "", err
	}
	return toJSON(p)
}

// Charts returns the charts page (JSON ChartsPage incl. Countries with
// ISO codes). Pass countryCode="" for the region default, or a code
// like "IN"/"ZZ" (Global) to switch country.
func (s *Session) Charts(countryCode string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	var cp *core.ChartsPage
	var err error
	if countryCode == "" {
		cp, err = s.client.Charts(ctx)
	} else {
		cp, err = s.client.ChartsForCountry(ctx, countryCode)
	}
	if err != nil {
		return "", err
	}
	return toJSON(cp)
}

// Moods returns the moods & genres index (tiles carry BrowseParams).
func (s *Session) Moods() (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	p, err := s.client.MoodsAndGenres(ctx)
	if err != nil {
		return "", err
	}
	return toJSON(p)
}

// MoodCategory returns one mood/genre category page by tile params.
func (s *Session) MoodCategory(params string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	p, err := s.client.MoodCategory(ctx, params)
	if err != nil {
		return "", err
	}
	return toJSON(p)
}

// Podcasts returns the podcasts hub (popular shows + episodes).
func (s *Session) Podcasts() (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	p, err := s.client.Podcasts(ctx)
	if err != nil {
		return "", err
	}
	return toJSON(p)
}

// PodcastShow returns a podcast show page (episodes shelf).
// id may be MPSP…, PLE…, or a full URL.
func (s *Session) PodcastShow(id string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	p, err := s.client.PodcastShow(ctx, id)
	if err != nil {
		return "", err
	}
	return toJSON(p)
}

// Episode returns a podcast episode page (browse MPED<videoId>).
// id may be a bare videoId, MPED…, or a /podcast/<videoId> URL.
func (s *Session) Episode(id string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	ep, err := s.client.Episode(ctx, id)
	if err != nil {
		return "", err
	}
	return toJSON(ep)
}

// Browse fetches any browseId page generically (the escape hatch that
// makes the binding complete for future surfaces).
func (s *Session) Browse(browseId, params string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	p, err := s.client.Browse(ctx, browseId, params)
	if err != nil {
		return "", err
	}
	return toJSON(p)
}

// BrowseNext fetches the next page for a body-style continuation token.
func (s *Session) BrowseNext(token string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	p, err := s.client.BrowseContinuation(ctx, token)
	if err != nil {
		return "", err
	}
	return toJSON(p)
}

// --- search -----------------------------------------------------------------

// Search runs a search. filter is "" (All) or a SearchParam* constant
// (or a chip's Params from an earlier response).
func (s *Session) Search(query, filter string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	sp, err := s.client.Search(ctx, query, filter)
	if err != nil {
		return "", err
	}
	return toJSON(sp)
}

// SearchNext pages a search (query-style continuation + itct).
func (s *Session) SearchNext(token, itct string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	sp, err := s.client.SearchContinuation(ctx, token, itct)
	if err != nil {
		return "", err
	}
	return toJSON(sp)
}

// Suggestions returns search-box autocomplete as a JSON array of
// strings (richer runs are available via the Go API).
func (s *Session) Suggestions(input string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	ss, err := s.client.Suggestions(ctx, input)
	if err != nil {
		return "", err
	}
	texts := make([]string, len(ss))
	for i, x := range ss {
		texts[i] = x.Text
	}
	return toJSON(texts)
}

// --- detail pages -----------------------------------------------------------

// Artist returns an artist page (top songs + sections with ViewAlls).
func (s *Session) Artist(id string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	ap, err := s.client.Artist(ctx, id)
	if err != nil {
		return "", err
	}
	return toJSON(ap)
}

// ArtistSection fetches an artist sub-page (discography etc.) by the
// browseId+params of a section's ViewAll.
func (s *Session) ArtistSection(browseId, params string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	p, err := s.client.ArtistSection(ctx, browseId, params)
	if err != nil {
		return "", err
	}
	return toJSON(p)
}

// Album returns an album page (header, tracks, related shelves).
func (s *Session) Album(id string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	v, err := s.client.Album(ctx, id)
	if err != nil {
		return "", err
	}
	return toJSON(v)
}

// Playlist returns a playlist page (any VL…/OLAK…/PL…/RD…/LM id).
func (s *Session) Playlist(id string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	v, err := s.client.Playlist(ctx, id)
	if err != nil {
		return "", err
	}
	return toJSON(v)
}

// Channel returns a user-channel page (UC… + optional params).
func (s *Session) Channel(id, params string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	p, err := s.client.Channel(ctx, id, params)
	if err != nil {
		return "", err
	}
	return toJSON(p)
}

// --- watch (metadata only; no stream resolution) ----------------------------

// Watch returns the watch queue for a video (current song = Queue[selected]).
func (s *Session) Watch(videoId, playlistId string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	w, err := s.client.Next(ctx, videoId, core.NextOptions{PlaylistID: playlistId})
	if err != nil {
		return "", err
	}
	return toJSON(w)
}

// WatchNext extends a watch queue (or fetches a player-tab continuation).
func (s *Session) WatchNext(token string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	w, err := s.client.NextContinuation(ctx, token)
	if err != nil {
		return "", err
	}
	return toJSON(w)
}

// Lyrics returns lyrics JSON for a lyrics browse id (from Watch).
// Anonymous calls usually fail with a missing-field error — treat as
// "no lyrics".
func (s *Session) Lyrics(browseId string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	l, err := s.client.Lyrics(ctx, browseId)
	if err != nil {
		return "", err
	}
	return toJSON(l)
}

// Comments returns a comments page (initial, continuation, or replies
// — all use the same token flow).
func (s *Session) Comments(token string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	cp, err := s.client.Comments(ctx, token)
	if err != nil {
		return "", err
	}
	return toJSON(cp)
}

// --- library / account ------------------------------------------------------

// Library returns a library section as JSON. section is one of:
// landing, playlists, songs, albums, artists, subscriptions, history,
// uploads-songs, uploads-albums, downloads — or any browseId.
func (s *Session) Library(section string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	var lp *core.LibraryPage
	var err error
	switch section {
	case "playlists":
		lp, err = s.client.LibraryPlaylists(ctx)
	case "songs":
		lp, err = s.client.LikedSongs(ctx)
	case "albums":
		lp, err = s.client.LikedAlbums(ctx)
	case "artists":
		lp, err = s.client.LibraryArtists(ctx)
	case "subscriptions":
		lp, err = s.client.Subscriptions(ctx)
	case "history":
		lp, err = s.client.History(ctx)
	case "landing":
		lp, err = s.client.LibraryLanding(ctx)
	case "uploads-songs":
		lp, err = s.client.UploadsSongs(ctx)
	case "uploads-albums":
		lp, err = s.client.UploadsAlbums(ctx)
	case "downloads":
		lp, err = s.client.Downloads(ctx)
	default:
		lp, err = s.client.LibraryBrowse(ctx, section)
	}
	if err != nil {
		return "", err
	}
	return toJSON(lp)
}

// Account returns signed-in account info (name/handle/avatar…).
func (s *Session) Account() (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	ai, err := s.client.Account(ctx)
	if err != nil {
		return "", err
	}
	return toJSON(ai)
}

// --- mutations (login required) ---------------------------------------------
// List arguments are newline-joined strings (gomobile-friendly).

func splitIDs(s string) []string {
	var out []string
	for _, f := range strings.Split(s, "\n") {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

func statusOf(s string) core.LikeStatus {
	switch s {
	case "dislike":
		return core.Dislike
	case "indifferent":
		return core.Indifferent
	default: // "like" and anything unrecognised
		return core.Like
	}
}

// RateSong likes/dislikes/unlikes a song. status: "like"|"dislike"|"indifferent".
func (s *Session) RateSong(videoId, status string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	mr, err := s.client.RateSong(ctx, videoId, statusOf(status))
	if err != nil {
		return "", err
	}
	return toJSON(mr)
}

// RatePlaylist saves/removes a playlist/album/podcast.
// playlistId: OLAK… for albums, PLE…/MPSP-stripped for podcasts, bare
// (VL-stripped) for playlists. status as RateSong.
func (s *Session) RatePlaylist(playlistId, status string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	mr, err := s.client.RatePlaylist(ctx, playlistId, statusOf(status))
	if err != nil {
		return "", err
	}
	return toJSON(mr)
}

// Subscribe subscribes to channels (newline-joined UC ids).
func (s *Session) Subscribe(channelIds string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	mr, err := s.client.Subscribe(ctx, splitIDs(channelIds)...)
	if err != nil {
		return "", err
	}
	return toJSON(mr)
}

// Unsubscribe removes subscriptions (newline-joined UC ids).
func (s *Session) Unsubscribe(channelIds string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	mr, err := s.client.Unsubscribe(ctx, splitIDs(channelIds)...)
	if err != nil {
		return "", err
	}
	return toJSON(mr)
}

// CreatePlaylist returns JSON {"playlistId": "...", "result": {...}}.
func (s *Session) CreatePlaylist(title, description, privacy string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	id, mr, err := s.client.CreatePlaylist(ctx, title, description, privacy)
	if err != nil {
		return "", err
	}
	return toJSON(map[string]any{"playlistId": id, "result": mr})
}

// EditPlaylist renames/re-describes an owned playlist.
func (s *Session) EditPlaylist(playlistId, title, description string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	mr, err := s.client.EditPlaylist(ctx, playlistId, title, description)
	if err != nil {
		return "", err
	}
	return toJSON(mr)
}

// DeletePlaylist deletes an owned playlist.
func (s *Session) DeletePlaylist(playlistId string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	mr, err := s.client.DeletePlaylist(ctx, playlistId)
	if err != nil {
		return "", err
	}
	return toJSON(mr)
}

// AddToPlaylist adds one or more videos (newline-joined ids) at once.
func (s *Session) AddToPlaylist(playlistId, videoIds string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	mr, err := s.client.AddManyToPlaylist(ctx, playlistId, splitIDs(videoIds))
	if err != nil {
		return "", err
	}
	return toJSON(mr)
}

// RemoveFromPlaylist removes a video (setVideoId from Item.SetVideoID).
func (s *Session) RemoveFromPlaylist(playlistId, setVideoId, videoId string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	mr, err := s.client.RemoveFromPlaylist(ctx, playlistId, setVideoId, videoId)
	if err != nil {
		return "", err
	}
	return toJSON(mr)
}

// MoveInPlaylist reorders an item before/after another (best-known shape).
func (s *Session) MoveInPlaylist(playlistId, setVideoId, targetSetVideoId string, before bool) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	mr, err := s.client.MoveInPlaylist(ctx, playlistId, setVideoId, targetSetVideoId, before)
	if err != nil {
		return "", err
	}
	return toJSON(mr)
}

// --- free helpers (bound as static methods) ---------------------------------

// NormalizeAlbumID strips an album reference to its MPREb_… browse id.
func NormalizeAlbumID(s string) string { return core.NormalizeAlbumID(s) }

// NormalizePlaylistID strips a playlist reference to a bare id.
func NormalizePlaylistID(s string) string { return core.NormalizePlaylistID(s) }

// NormalizeShowID strips a podcast reference to its MPSP… browse id.
func NormalizeShowID(s string) string { return core.NormalizeShowID(s) }

// NormalizeArtistID strips an artist/channel reference to its UC… id.
func NormalizeArtistID(s string) string { return core.NormalizeArtistID(s) }

// NormalizeEpisodeID strips an episode reference to its MPED… browse id.
func NormalizeEpisodeID(s string) string { return core.NormalizeEpisodeID(s) }

// DiscographyID returns the combined-discography browse id for an artist.
func DiscographyID(artistId string) string { return core.DiscographyID(artistId) }

// newSessionForTest builds a Session against a stub base URL (tests only;
// unexported, so gomobile does not bind it).
func newSessionForTest(baseURL string) *Session {
	cfg := core.Config{BaseURL: baseURL, DisableBootstrap: true}
	return &Session{client: core.NewClient(cfg), cfg: cfg}
}
