// Command probe exercises the ytmusic library against the live InnerTube
// API (anonymous unless YTM_COOKIE / YTM_COOKIE_FILE is set).
//
// Usage:
//
//	go run ./cmd/probe home [-json]
//	go run ./cmd/probe search "arijit singh" [songs|albums|artists|videos|playlists|community|profiles|episodes|podcasts]
//	go run ./cmd/probe artist UC…
//	go run ./cmd/probe album MPREb_…
//	go run ./cmd/probe playlist VL…|OLAK…|PL…
//	go run ./cmd/probe charts [countryLabel]
//	go run ./cmd/probe moods | newreleases | explore | podcasts
//	go run ./cmd/probe watch <videoId> [playlistId]
//	go run ./cmd/probe lyrics <lyricsBrowseId> | comments <token>
//	go run ./cmd/probe suggestions "arijit"
//	go run ./cmd/probe library <playlists|songs|albums|artists|subscriptions|history|landing>
//	go run ./cmd/probe account
//	go run ./cmd/probe mood <params>
//
// Flags: -gl IN -hl en -timeout 30s
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	ytmusic "github.com/TeamShryne/medio-core"
)

var gl = flag.String("gl", "", "content region (e.g. IN)")
var hl = flag.String("hl", "en", "interface language")
var timeout = flag.Duration("timeout", 30*time.Second, "per-command timeout")
var jsonOut = flag.Bool("json", false, "dump raw JSON where available")

func main() {
	flag.Parse()
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func client() *ytmusic.Client {
	cfg := ytmusic.Config{Client: ytmusic.ClientConfig{GL: *gl, HL: *hl}}
	if f := os.Getenv("YTM_COOKIE_FILE"); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			fatal(err)
		}
		auth, err := ytmusic.ParseCookiesFile(string(b))
		if err != nil {
			// Fall back to a raw header file.
			cfg.Auth = &ytmusic.CookieAuth{CookieHeader: strings.TrimSpace(string(b))}
		} else {
			cfg.Auth = auth
		}
	} else if h := os.Getenv("YTM_COOKIE"); h != "" {
		cfg.Auth = &ytmusic.CookieAuth{CookieHeader: h}
	} else if h := os.Getenv("YTM_AUTHORIZATION"); h != "" {
		cfg.Auth = &ytmusic.HeaderAuth{Authorization: h, CookieHeader: os.Getenv("YTM_COOKIE")}
	}
	return ytmusic.NewClient(cfg)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func run() error {
	args := flag.Args()
	if len(args) == 0 {
		fmt.Println("usage: probe <command> [args]  (see cmd/probe/main.go)")
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	c := client()
	cmd, rest := args[0], args[1:]
	need := func(n int) {
		if len(rest) < n {
			fatal(fmt.Errorf("%s requires %d arg(s)", cmd, n))
		}
	}
	switch cmd {
	case "home":
		p, err := c.Home(ctx)
		if err != nil {
			return err
		}
		dumpPage(p)
	case "explore":
		p, err := c.Explore(ctx)
		if err != nil {
			return err
		}
		dumpPage(p)
	case "newreleases":
		p, err := c.NewReleases(ctx)
		if err != nil {
			return err
		}
		dumpPage(p)
	case "podcasts":
		p, err := c.Podcasts(ctx)
		if err != nil {
			return err
		}
		dumpPage(p)
	case "moods":
		p, err := c.MoodsAndGenres(ctx)
		if err != nil {
			return err
		}
		dumpPage(p)
	case "mood":
		need(1)
		p, err := c.MoodCategory(ctx, rest[0])
		if err != nil {
			return err
		}
		dumpPage(p)
	case "charts":
		cp, err := c.Charts(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("country=%q options=%d\n", cp.SelectedCountry, len(cp.Countries))
		if len(rest) > 0 {
			for _, o := range cp.Countries {
				if strings.EqualFold(o.Label, rest[0]) {
					cp, err = c.ChartsForCountry(ctx, o.Code)
					if err != nil {
						return err
					}
					break
				}
			}
		}
		dumpPage(cp.Page)
	case "search":
		need(1)
		filter := ""
		if len(rest) > 1 {
			switch rest[1] {
			case "songs":
				filter = ytmusic.SearchParamSongs
			case "albums":
				filter = ytmusic.SearchParamAlbums
			case "artists":
				filter = ytmusic.SearchParamArtists
			case "videos":
				filter = ytmusic.SearchParamVideos
			case "playlists":
				filter = ytmusic.SearchParamFeaturedPlaylists
			case "community":
				filter = ytmusic.SearchParamCommunityPlaylists
			case "profiles":
				filter = ytmusic.SearchParamProfiles
			case "episodes":
				filter = ytmusic.SearchParamEpisodes
			case "podcasts":
				filter = ytmusic.SearchParamPodcasts
			}
		}
		sp, err := c.Search(ctx, rest[0], filter)
		if err != nil {
			return err
		}
		fmt.Printf("filters: ")
		for _, f := range sp.Filters {
			fmt.Printf("[%s] ", f.Label)
		}
		fmt.Printf("\ncontinuation: %d chars\n", len(sp.Continuation))
		if sp.TopResult != nil {
			fmt.Printf("TOP: %s — %s (%s)\n", sp.TopResult.Title, sp.TopResult.VideoID, sp.TopResult.Category)
		}
		for _, it := range sp.Items {
			dumpItem(it)
		}
	case "suggestions":
		need(1)
		ss, err := c.Suggestions(ctx, rest[0])
		if err != nil {
			return err
		}
		for _, s := range ss {
			fmt.Println(" ", s.Text)
		}
	case "artist":
		need(1)
		ap, err := c.Artist(ctx, rest[0])
		if err != nil {
			return err
		}
		if ap.Header != nil {
			fmt.Printf("ARTIST %s subs=%q monthly=%q channel=%s\n", ap.Header.Title, ap.Header.SubscriberCount, ap.Header.MonthlyAudience, ap.Header.ChannelID)
		}
		fmt.Printf("top songs: %d, sections: %d\n", len(ap.TopSongs), len(ap.Sections))
		for _, it := range ap.TopSongs {
			dumpItem(it)
		}
		for _, s := range ap.Sections {
			va := ""
			if s.ViewAll != nil {
				va = fmt.Sprintf(" viewAll=%s params=%q", s.ViewAll.BrowseID, s.ViewAll.Params)
			}
			fmt.Printf("SECTION %q (%s, %d items)%s cont=%d\n", s.Title, s.Renderer, len(s.Items), va, len(s.Continuation))
		}
	case "album":
		need(1)
		v, err := c.Album(ctx, rest[0])
		if err != nil {
			return err
		}
		dumpView(v)
	case "playlist":
		need(1)
		v, err := c.Playlist(ctx, rest[0])
		if err != nil {
			return err
		}
		dumpView(v)
	case "podcast":
		need(1)
		p, err := c.PodcastShow(ctx, rest[0])
		if err != nil {
			return err
		}
		dumpPage(p)
	case "watch":
		need(1)
		opts := ytmusic.NextOptions{}
		if len(rest) > 1 {
			opts.PlaylistID = rest[1]
		}
		w, err := c.Next(ctx, rest[0], opts)
		if err != nil {
			return err
		}
		fmt.Printf("watch: %s — %s playlist=%s queue=%d cont=%d lyrics=%s related=%s commentsTok=%d\n",
			w.Title, w.VideoID, w.PlaylistID, len(w.Queue), len(w.QueueContinuation), w.LyricsBrowseID, w.RelatedBrowseID, len(w.CommentsContinuation))
		for _, q := range w.Queue {
			sel := ""
			if q.Selected {
				sel = " *"
			}
			fmt.Printf("  %s [%s] %s (%s)%s\n", q.VideoID, q.Duration, q.Title, strings.Join(names(q.Artists), ", "), sel)
		}
	case "lyrics":
		need(1)
		l, err := c.Lyrics(ctx, rest[0])
		if err != nil {
			return err
		}
		for _, line := range l.Lines {
			fmt.Println(line)
		}
	case "comments":
		need(1)
		cp, err := c.Comments(ctx, rest[0])
		if err != nil {
			return err
		}
		fmt.Printf("count=%q comments=%d cont=%d sorts=%d\n", cp.Count, len(cp.Comments), len(cp.Continuation), len(cp.SortFilters))
		for _, cm := range cp.Comments {
			fmt.Printf("  @%s (%s) ♥%s: %.80s repliesTok=%d\n", cm.Author.Name, cm.PublishedTime, cm.LikeCount, cm.Content, len(cm.RepliesContinuation))
		}
	case "library":
		need(1)
		var lp *ytmusic.LibraryPage
		var err error
		switch rest[0] {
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
		default:
			return fmt.Errorf("unknown library section %q", rest[0])
		}
		if err != nil {
			return err
		}
		fmt.Printf("library items=%d cont=%d loggedIn=%v\n", len(lp.Items), len(lp.Continuation), lp.Page.LoggedIn)
		for _, it := range lp.Items {
			dumpItem(it)
		}
	case "account":
		ai, err := c.Account(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("account: %+v\n", *ai)
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
	return nil
}

func names(refs []ytmusic.Ref) []string {
	out := []string{}
	for _, r := range refs {
		out = append(out, r.Name)
	}
	return out
}

func dumpItem(it ytmusic.Item) {
	fmt.Printf("  [%s] %s | vid=%s browse=%s pl=%s | artists=%v album=%q year=%q info=%q dur=%q rank=%s\n",
		it.Category, it.Title, it.VideoID, it.BrowseID, it.PlaylistID,
		names(it.Artists), it.AlbumName(), it.Year, it.Info, it.Duration, it.Rank)
	if *jsonOut {
		b, _ := json.Marshal(it)
		fmt.Println(string(b))
	}
}

func dumpPage(p *ytmusic.Page) {
	if p.Header != nil && p.Header.Title != "" {
		fmt.Printf("HEADER %q subs=%q monthly=%q\n", p.Header.Title, p.Header.SubscriberCount, p.Header.MonthlyAudience)
	}
	if len(p.Chips) > 0 {
		fmt.Printf("chips: ")
		for _, ch := range p.Chips {
			fmt.Printf("[%s params=%d] ", ch.Label, len(ch.BrowseParams)+len(ch.Params))
		}
		fmt.Println()
	}
	fmt.Printf("sections=%d items=%d continuation=%d\n", len(p.Sections), len(p.Items), len(p.Continuation))
	for _, s := range p.Sections {
		va := ""
		if s.ViewAll != nil {
			va = fmt.Sprintf(" viewAll=%s", s.ViewAll.BrowseID)
		}
		fmt.Printf("SECTION %q (%s, %d items, cont=%d)%s\n", s.Title, s.Renderer, len(s.Items), len(s.Continuation), va)
		for _, it := range s.Items {
			dumpItem(it)
		}
	}
}

func dumpView(v *ytmusic.DiscographyView) {
	fmt.Printf("title=%q tracks=%d related=%d cont=%d\n", v.Title(), len(v.Tracks), len(v.Sections), len(v.Continuation))
	if v.Header != nil {
		fmt.Printf("  artists=%v year=%q stats=%q play=%s/%s\n", names(v.Header.Artists), v.Header.Year, v.Header.Stats, v.Header.PlayVideoID, v.Header.PlayPlaylistID)
	}
	for _, it := range v.Tracks {
		dumpItem(it)
	}
	for _, s := range v.Sections {
		fmt.Printf("RELATED %q (%d items)\n", s.Title, len(s.Items))
	}
}
