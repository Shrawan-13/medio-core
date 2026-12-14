// Command webui serves the YT Music metadata explorer: a JSON API over
// the ytmusic library plus the built React frontend (embedded).
//
// Run (dev):   pnpm --prefix web install && pnpm --prefix web build && go run ./cmd/webui
// Run:         PORT=8080 YTM_COOKIE_FILE=cookies.txt go run ./cmd/webui   (login optional)
// Dev mode:    go run ./cmd/webui & pnpm --prefix web dev   (vite proxies /api → :8080)
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	ytmusic "github.com/TeamShryne/medio-core"
)

//go:embed all:dist
var distFS embed.FS

type server struct {
	mu     sync.RWMutex
	client *ytmusic.Client
	cfg    ytmusic.Config
}

func (s *server) get() *ytmusic.Client {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.client
}

func (s *server) set(c *ytmusic.Client) {
	s.mu.Lock()
	s.client = c
	s.mu.Unlock()
}

func stripRaw(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if k == "Raw" {
				continue
			}
			out[k] = stripRaw(val)
		}
		return out
	case []any:
		for i := range x {
			x[i] = stripRaw(x[i])
		}
		return x
	default:
		return v
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	b, err := json.Marshal(v)
	if err != nil {
		fmt.Fprint(w, `{"error":"encode failed"}`)
		return
	}
	// Drop Raw fields (huge nested JSON) then re-marshal.
	var decoded any
	if err := json.Unmarshal(b, &decoded); err == nil {
		b, _ = json.Marshal(stripRaw(decoded))
	}
	w.Write(b)
}

func writeErr(w http.ResponseWriter, err error) {
	status := 500
	kind := "error"
	var ye *ytmusic.Error
	if errors.As(err, &ye) {
		kind = ye.Kind.String()
		switch ye.Kind {
		case ytmusic.KindAuth:
			status = 401
		case ytmusic.KindInvalidArg:
			status = 400
		case ytmusic.KindMissing, ytmusic.KindMissingField:
			status = 404
		case ytmusic.KindAPI, ytmusic.KindHTTP:
			status = 502
		}
	}
	writeJSON(w, status, map[string]any{"error": err.Error(), "kind": kind})
}

func decodeBody(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func (s *server) ctx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 60*time.Second)
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	cfg := ytmusic.Config{}
	if f := os.Getenv("YTM_AUTH_FILE"); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			var saved struct {
				CookieHeader string `json:"cookieHeader"`
			}
			if json.Unmarshal(b, &saved) == nil && saved.CookieHeader != "" {
				cfg.Auth = &ytmusic.CookieAuth{CookieHeader: saved.CookieHeader}
			}
		}
	}
	if f := os.Getenv("YTM_COOKIE_FILE"); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			if a, err := ytmusic.ParseCookiesFile(string(b)); err == nil {
				cfg.Auth = a
			} else {
				cfg.Auth = &ytmusic.CookieAuth{CookieHeader: strings.TrimSpace(string(b))}
			}
		}
	} else if h := os.Getenv("YTM_COOKIE"); h != "" {
		cfg.Auth = &ytmusic.CookieAuth{CookieHeader: h}
	}
	s := &server{client: ytmusic.NewClient(cfg), cfg: cfg}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/", s.handleAPI)
	dist, _ := fs.Sub(distFS, "dist")
	mux.Handle("/", http.FileServerFS(dist))

	addr := ":" + port
	log.Printf("ytmusic webui on http://localhost%s (loggedIn=%v)", addr, s.get().LoggedIn())
	log.Fatal(http.ListenAndServe(addr, mux))
}

func (s *server) handleAPI(w http.ResponseWriter, r *http.Request) {
	c := s.get()
	ctx, cancel := s.ctx(r)
	defer cancel()
	q := r.URL.Query()
	path := strings.TrimPrefix(r.URL.Path, "/api")

	switch {
	// --- auth ---
	case path == "/auth/status":
		writeJSON(w, 200, map[string]any{"loggedIn": c.LoggedIn()})
	case path == "/auth" && r.Method == http.MethodPost:
		var body struct {
			CookieHeader string `json:"cookieHeader"`
			CookiesText  string `json:"cookiesText"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		var auth ytmusic.Authenticator
		if body.CookiesText != "" {
			a, err := ytmusic.ParseCookiesFile(body.CookiesText)
			if err != nil {
				auth = &ytmusic.CookieAuth{CookieHeader: strings.TrimSpace(body.CookiesText)}
			} else {
				auth = a
			}
		} else {
			auth = &ytmusic.CookieAuth{CookieHeader: strings.TrimSpace(body.CookieHeader)}
		}
		if !auth.LoggedIn() {
			writeJSON(w, 400, map[string]any{"error": "no SAPISID-family cookie found in supplied credentials", "kind": "auth"})
			return
		}
		cfg := s.cfg
		cfg.Auth = auth
		nc := ytmusic.NewClient(cfg)
		s.set(nc)
		// Opt-in persistence so server restarts keep the login.
		if f := os.Getenv("YTM_AUTH_FILE"); f != "" {
			if ca, ok := auth.(*ytmusic.CookieAuth); ok {
				b, _ := json.Marshal(map[string]string{"cookieHeader": ca.CookieHeader})
				_ = os.WriteFile(f, b, 0o600)
			}
		}
		writeJSON(w, 200, map[string]any{"loggedIn": true})

	// --- catalog pages ---
	case path == "/home":
		p, err := c.HomeWithParams(ctx, q.Get("params"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)
	case path == "/explore":
		p, err := c.Explore(ctx)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)
	case path == "/new-releases":
		p, err := c.NewReleases(ctx)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)
	case path == "/charts":
		if code := q.Get("country"); code != "" {
			cp, err := c.ChartsForCountry(ctx, code)
			if err != nil {
				writeErr(w, err)
				return
			}
			writeJSON(w, 200, cp)
			return
		}
		cp, err := c.Charts(ctx)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, cp)
	case path == "/moods":
		p, err := c.MoodsAndGenres(ctx)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)
	case path == "/mood":
		p, err := c.MoodCategory(ctx, q.Get("params"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)
	case path == "/podcasts":
		p, err := c.Podcasts(ctx)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)
	case path == "/episode":
		ep, err := c.Episode(ctx, q.Get("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, ep)
	case path == "/podcast":
		p, err := c.PodcastShow(ctx, q.Get("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)
	case path == "/browse":
		p, err := c.Browse(ctx, q.Get("browseId"), q.Get("params"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)
	case path == "/browse/next":
		p, err := c.BrowseContinuation(ctx, q.Get("token"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)

	// --- search ---
	case path == "/search":
		sp, err := c.Search(ctx, q.Get("q"), searchFilterParam(q.Get("filter")))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, sp)
	case path == "/search/next":
		sp, err := c.SearchContinuation(ctx, q.Get("token"), q.Get("itct"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, sp)
	case path == "/suggestions":
		ss, err := c.Suggestions(ctx, q.Get("q"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"suggestions": ss})

	// --- detail pages ---
	case path == "/artist":
		ap, err := c.Artist(ctx, q.Get("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, ap)
	case path == "/artist/section":
		p, err := c.ArtistSection(ctx, q.Get("browseId"), q.Get("params"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)
	case path == "/album":
		v, err := c.Album(ctx, q.Get("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, v)
	case path == "/playlist":
		v, err := c.Playlist(ctx, q.Get("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, v)
	case path == "/channel":
		p, err := c.Channel(ctx, q.Get("id"), q.Get("params"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)

	// --- watch ---
	case path == "/watch":
		wp, err := c.Next(ctx, q.Get("videoId"), ytmusic.NextOptions{PlaylistID: q.Get("playlistId")})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, wp)
	case path == "/watch/next":
		wp, err := c.NextContinuation(ctx, q.Get("token"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, wp)
	case path == "/lyrics":
		l, err := c.Lyrics(ctx, q.Get("browseId"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, l)
	case path == "/comments":
		cp, err := c.Comments(ctx, q.Get("token"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, cp)

	// --- library / account ---
	case path == "/library":
		var lp *ytmusic.LibraryPage
		var err error
		switch q.Get("section") {
		case "playlists":
			lp, err = c.LibraryPlaylists(ctx)
		case "songs":
			lp, err = c.LikedSongs(ctx)
		case "albums":
			lp, err = c.LikedAlbums(ctx)
		case "artists":
			lp, err = c.LibraryArtists(ctx)
		case "subscriptions":
			lp, err = c.Subscriptions(ctx)
		case "history":
			lp, err = c.History(ctx)
		case "landing":
			lp, err = c.LibraryLanding(ctx)
		case "uploads-songs":
			lp, err = c.UploadsSongs(ctx)
		case "uploads-albums":
			lp, err = c.UploadsAlbums(ctx)
		case "downloads":
			lp, err = c.Downloads(ctx)
		default:
			lp, err = c.LibraryBrowse(ctx, q.Get("section"))
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, lp)
	case path == "/account":
		ai, err := c.Account(ctx)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, ai)

	// --- mutations ---
	case path == "/rate" && r.Method == http.MethodPost:
		var body struct {
			VideoID    string `json:"videoId"`
			PlaylistID string `json:"playlistId"`
			Status     string `json:"status"` // like|dislike|indifferent
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		st := map[string]ytmusic.LikeStatus{"like": ytmusic.Like, "dislike": ytmusic.Dislike, "indifferent": ytmusic.Indifferent}[body.Status]
		var mr *ytmusic.MutationResult
		var err error
		if body.VideoID != "" {
			mr, err = c.RateSong(ctx, body.VideoID, st)
		} else {
			mr, err = c.RatePlaylist(ctx, body.PlaylistID, st)
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, mr)
	case path == "/subscribe" && r.Method == http.MethodPost:
		var body struct {
			ChannelIDs []string `json:"channelIds"`
			Subscribe  bool     `json:"subscribe"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		var mr *ytmusic.MutationResult
		var err error
		if body.Subscribe {
			mr, err = c.Subscribe(ctx, body.ChannelIDs...)
		} else {
			mr, err = c.Unsubscribe(ctx, body.ChannelIDs...)
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, mr)
	case path == "/playlists/create" && r.Method == http.MethodPost:
		var body struct {
			Title       string `json:"title"`
			Description string `json:"description"`
			Privacy     string `json:"privacy"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		id, mr, err := c.CreatePlaylist(ctx, body.Title, body.Description, body.Privacy)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"playlistId": id, "result": mr})
	case path == "/playlists/edit" && r.Method == http.MethodPost:
		var body struct {
			PlaylistID  string `json:"playlistId"`
			Title       string `json:"title"`
			Description string `json:"description"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		mr, err := c.EditPlaylist(ctx, body.PlaylistID, body.Title, body.Description)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, mr)
	case path == "/playlists/delete" && r.Method == http.MethodPost:
		var body struct {
			PlaylistID string `json:"playlistId"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		mr, err := c.DeletePlaylist(ctx, body.PlaylistID)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, mr)
	case path == "/playlists/add" && r.Method == http.MethodPost:
		var body struct {
			PlaylistID string   `json:"playlistId"`
			VideoIDs   []string `json:"videoIds"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		mr, err := c.AddManyToPlaylist(ctx, body.PlaylistID, body.VideoIDs)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, mr)
	case path == "/playlists/remove" && r.Method == http.MethodPost:
		var body struct {
			PlaylistID string `json:"playlistId"`
			SetVideoID string `json:"setVideoId"`
			VideoID    string `json:"videoId"`
		}
		if err := decodeBody(r, &body); err != nil {
			writeErr(w, err)
			return
		}
		mr, err := c.RemoveFromPlaylist(ctx, body.PlaylistID, body.SetVideoID, body.VideoID)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, mr)

	default:
		writeJSON(w, 404, map[string]any{"error": "unknown endpoint " + path})
	}
}

func searchFilterParam(key string) string {
	switch key {
	case "songs":
		return ytmusic.SearchParamSongs
	case "videos":
		return ytmusic.SearchParamVideos
	case "albums":
		return ytmusic.SearchParamAlbums
	case "artists":
		return ytmusic.SearchParamArtists
	case "featured":
		return ytmusic.SearchParamFeaturedPlaylists
	case "community":
		return ytmusic.SearchParamCommunityPlaylists
	case "profiles":
		return ytmusic.SearchParamProfiles
	case "episodes":
		return ytmusic.SearchParamEpisodes
	case "podcasts":
		return ytmusic.SearchParamPodcasts
	default:
		return ""
	}
}
