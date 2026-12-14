//go:build live

// Live tests hit music.youtube.com anonymously. Run with:
//
//	go test -tags live -run TestLive ./...
//
// They are excluded from the default (offline) test run.
package ytmusic

import (
	"context"
	"strings"
	"testing"
	"time"
)

func liveClient(t *testing.T) (*Client, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	c := NewClient(Config{})
	if err := c.Bootstrap(ctx); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Logf("clientVersion=%s visitor=%d chars", c.ClientVersion(), len(c.VisitorData()))
	return c, ctx
}

func TestLiveHomeExplore(t *testing.T) {
	c, ctx := liveClient(t)
	home, err := c.Home(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(home.Items) == 0 {
		t.Fatal("home: no items")
	}
	if len(home.Chips) == 0 {
		t.Error("home: no chips")
	}
	if home.Continuation != "" {
		next, err := c.BrowseContinuation(ctx, home.Continuation)
		if err != nil {
			t.Fatalf("home continuation: %v", err)
		}
		if len(next.Items) == 0 {
			t.Error("home continuation: no items")
		}
	}
	ex, err := c.Explore(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Items) == 0 {
		t.Error("explore: no items (nav tiles or carousels)")
	}
	nr, err := c.NewReleases(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(nr.Items) == 0 {
		t.Error("new releases: no items")
	}
}

func TestLiveChartsAndCountries(t *testing.T) {
	c, ctx := liveClient(t)
	cp, err := c.Charts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cp.Countries) < 20 {
		t.Fatalf("charts: only %d countries", len(cp.Countries))
	}
	if cp.SelectedCountry == "" {
		t.Error("charts: no selected country detected")
	}
	// Switch to Global (a non-selected option must carry params).
	var global *ChartOption
	for i := range cp.Countries {
		if strings.EqualFold(cp.Countries[i].Label, "Global") {
			global = &cp.Countries[i]
		}
	}
	if global == nil || global.Code != "ZZ" {
		t.Fatalf("charts: Global option/code missing: %+v", global)
	}
	gp, err := c.ChartsForCountry(ctx, global.Code)
	if err != nil {
		t.Fatal(err)
	}
	if len(gp.Page.Items) == 0 {
		t.Error("charts(Global): no items")
	}
	if gp.SelectedCountry != "Global" {
		t.Errorf("charts(Global): selected=%q want Global", gp.SelectedCountry)
	}
}

func TestLiveMoods(t *testing.T) {
	c, ctx := liveClient(t)
	p, err := c.MoodsAndGenres(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var chill *Item
	for i := range p.Items {
		if p.Items[i].Title == "Chill" {
			chill = &p.Items[i]
		}
	}
	if chill == nil {
		t.Fatal("moods: Chill tile not found")
	}
	cat, err := c.MoodCategory(ctx, chill.BrowseParams)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Items) == 0 {
		t.Error("mood category: no items")
	}
}

func TestLiveSearchAllFiltersAndPaging(t *testing.T) {
	c, ctx := liveClient(t)
	filters := map[string]string{
		"all": "", "songs": SearchParamSongs, "videos": SearchParamVideos,
		"albums": SearchParamAlbums, "artists": SearchParamArtists,
		"featured": SearchParamFeaturedPlaylists, "community": SearchParamCommunityPlaylists,
		"profiles": SearchParamProfiles, "episodes": SearchParamEpisodes, "podcasts": SearchParamPodcasts,
	}
	for name, params := range filters {
		sp, err := c.Search(ctx, "arijit singh", params)
		if err != nil {
			t.Errorf("search[%s]: %v", name, err)
			continue
		}
		if len(sp.Items) == 0 {
			t.Errorf("search[%s]: no items", name)
		}
		if len(sp.Filters) == 0 {
			t.Errorf("search[%s]: no filter chips", name)
		}
		t.Logf("search[%s]: %d items cont=%d top=%v", name, len(sp.Items), len(sp.Continuation), sp.TopResult != nil)
	}
	// Page 2 of Songs via query-style continuation.
	sp, err := c.Search(ctx, "arijit singh", SearchParamSongs)
	if err != nil {
		t.Fatal(err)
	}
	if sp.Continuation == "" {
		t.Fatal("songs: no continuation for paging")
	}
	p2, err := c.SearchContinuation(ctx, sp.Continuation, sp.ContinuationItct)
	if err != nil {
		t.Fatalf("songs page2: %v", err)
	}
	if len(p2.Items) == 0 {
		t.Error("songs page2: no items")
	}
	// Pager dedupe sanity.
	pager := c.NewSearchPagerParams("arijit singh", SearchParamSongs)
	pager.MaxPages = 2
	all, err := pager.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, it := range all {
		k := it.VideoID
		if k == "" {
			k = it.BrowseID
		}
		if k != "" && seen[k] {
			t.Errorf("pager returned duplicate %s", k)
		}
		seen[k] = true
	}
}

func TestLiveSuggestions(t *testing.T) {
	c, ctx := liveClient(t)
	ss, err := c.Suggestions(ctx, "arijit s")
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) == 0 {
		t.Fatal("suggestions: empty")
	}
}

func TestLiveArtistAlbumPlaylist(t *testing.T) {
	c, ctx := liveClient(t)
	ap, err := c.Artist(ctx, "UCDxKh1gFWeYsqePvgVzmPoQ") // Arijit Singh
	if err != nil {
		t.Fatal(err)
	}
	if ap.Header == nil || ap.Header.Title != "Arijit Singh" {
		t.Fatalf("artist header: %+v", ap.Header)
	}
	if len(ap.TopSongs) == 0 {
		t.Error("artist: no top songs")
	}
	foundAlbums := false
	for _, s := range ap.Sections {
		if s.Title == "Albums" {
			foundAlbums = true
			if s.ViewAll == nil || s.ViewAll.BrowseID == "" {
				t.Error("artist Albums section: no ViewAll target")
			} else {
				sub, err := c.ArtistSection(ctx, s.ViewAll.BrowseID, s.ViewAll.Params)
				if err != nil {
					t.Fatalf("artist albums subpage: %v", err)
				}
				if len(sub.Items) == 0 {
					t.Error("artist albums subpage: no items")
				}
			}
		}
	}
	if !foundAlbums {
		t.Error("artist: Albums section missing")
	}
	// Discography combined list.
	disc, err := c.ArtistSection(ctx, DiscographyID("UCDxKh1gFWeYsqePvgVzmPoQ"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(disc.Items) == 0 {
		t.Error("discography: no items")
	}

	al, err := c.Album(ctx, "MPREb_LRyvIPGcPKM")
	if err != nil {
		t.Fatal(err)
	}
	if len(al.Tracks) == 0 {
		t.Error("album: no tracks")
	}
	if al.Header != nil && al.Header.PlayPlaylistID == "" && al.Header.PlayVideoID == "" {
		t.Error("album: header has no play context")
	}

	pl, err := c.Playlist(ctx, "OLAK5uy_l_q9LVl-TkmwQpfTrYyV57O_Fq796nD7c")
	if err != nil {
		t.Fatal(err)
	}
	if len(pl.Tracks) == 0 {
		t.Error("playlist: no tracks")
	}
	if pl.Continuation != "" {
		p2, err := c.BrowseContinuation(ctx, pl.Continuation)
		if err != nil {
			t.Fatalf("playlist continuation: %v", err)
		}
		if len(p2.Items) == 0 {
			t.Error("playlist page2: no items")
		}
	}
}

func TestLivePodcasts(t *testing.T) {
	c, ctx := liveClient(t)
	hub, err := c.Podcasts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hub.Items) == 0 {
		t.Fatal("podcasts hub: no items")
	}
	show, err := c.PodcastShow(ctx, "PLE0Jo6NF_JYO5-phess8GKafKMtPv3tfZ")
	if err != nil {
		t.Fatal(err)
	}
	if len(show.Items) == 0 {
		t.Error("podcast show: no episodes")
	}
}

func TestLiveWatchQueueLyricsComments(t *testing.T) {
	c, ctx := liveClient(t)
	w, err := c.Next(ctx, "i1o1p_DD6TU", NextOptions{PlaylistID: "RDAMVMi1o1p_DD6TU"})
	if err != nil {
		t.Fatal(err)
	}
	if w.VideoID != "i1o1p_DD6TU" {
		t.Errorf("watch video=%q", w.VideoID)
	}
	if len(w.Queue) == 0 || w.Current == nil {
		t.Fatal("watch: empty queue / no current")
	}
	if w.QueueContinuation != "" {
		q2, err := c.NextContinuation(ctx, w.QueueContinuation)
		if err != nil {
			t.Fatalf("queue continuation: %v", err)
		}
		if len(q2.Queue) == 0 {
			t.Error("queue page2: empty")
		}
	}
	if w.RelatedBrowseID != "" {
		rel, err := c.Browse(ctx, w.RelatedBrowseID, "")
		if err != nil {
			t.Fatalf("related tab: %v", err)
		}
		if len(rel.Items) == 0 {
			t.Error("related tab: no items")
		}
	}
	// Lyrics: anonymous usually unavailable — accept a clean Missing error,
	// but a success must have lines.
	if w.LyricsBrowseID != "" {
		l, err := c.Lyrics(ctx, w.LyricsBrowseID)
		if err == nil && len(l.Lines) == 0 {
			t.Error("lyrics: success with no lines")
		}
	}
	if w.CommentsContinuation == "" {
		t.Fatal("watch: no comments continuation")
	}
	cp, err := c.Comments(ctx, w.CommentsContinuation)
	if err != nil {
		t.Fatal(err)
	}
	if len(cp.Comments) == 0 {
		t.Fatal("comments: none")
	}
	if len(cp.SortFilters) == 0 {
		t.Error("comments: no sort filters")
	}
	// Replies of the first comment that has them.
	for _, cm := range cp.Comments {
		if cm.RepliesContinuation != "" {
			rp, err := c.CommentReplies(ctx, cm.RepliesContinuation)
			if err != nil {
				t.Fatalf("replies: %v", err)
			}
			if len(rp.Comments) == 0 {
				t.Error("replies: none returned")
			}
			break
		}
	}
	// Comments page 2.
	if cp.Continuation != "" {
		p2, err := c.Comments(ctx, cp.Continuation)
		if err != nil {
			t.Fatalf("comments page2: %v", err)
		}
		if len(p2.Comments) == 0 {
			t.Error("comments page2: empty")
		}
	}
}

func TestLiveAnonymousLibraryRejected(t *testing.T) {
	c, ctx := liveClient(t)
	if _, err := c.LikedSongs(ctx); !IsAuth(err) {
		t.Errorf("anonymous LikedSongs: want auth error, got %v", err)
	}
	if _, err := c.Account(ctx); !IsAuth(err) {
		t.Errorf("anonymous Account: want auth error, got %v", err)
	}
}

func TestLiveHomeChipsAndSectionMore(t *testing.T) {
	c, ctx := liveClient(t)
	home, err := c.Home(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Every home chip must open a page (Podcasts + first mood).
	checked := 0
	for _, ch := range home.Chips {
		if ch.BrowseParams == "" {
			t.Errorf("home chip %q: no browse params", ch.Label)
			continue
		}
		p, err := c.HomeWithParams(ctx, ch.BrowseParams)
		if err != nil {
			t.Errorf("home chip %q: %v", ch.Label, err)
			continue
		}
		if len(p.Items) == 0 {
			t.Errorf("home chip %q: no items", ch.Label)
		}
		checked++
		if checked >= 2 {
			break
		}
	}
	if checked == 0 {
		t.Fatal("home: no chip page verified")
	}
	// Explore "New albums & singles" More target must open.
	ex, err := c.Explore(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range ex.Sections {
		if s.ViewAll != nil && s.ViewAll.BrowseID != "" {
			p, err := c.Browse(ctx, s.ViewAll.BrowseID, s.ViewAll.Params)
			if err != nil {
				t.Errorf("explore More %q: %v", s.Title, err)
				continue
			}
			if len(p.Items) == 0 {
				t.Errorf("explore More %q (%s): no items", s.Title, s.ViewAll.BrowseID)
			}
			found = true
		}
	}
	if !found {
		t.Error("explore: no section ViewAll verified")
	}
}

func TestLiveEpisodePage(t *testing.T) {
	c, ctx := liveClient(t)
	ep, err := c.Episode(ctx, "8N4W9qb-IMw")
	if err != nil {
		t.Fatal(err)
	}
	if ep.VideoID != "8N4W9qb-IMw" || ep.Header.Title == "" {
		t.Fatalf("episode: vid=%q title=%q", ep.VideoID, ep.Header.Title)
	}
	if ep.ShowBrowseID == "" {
		t.Error("episode: no show browse id")
	}
	if len(ep.Chapters) == 0 {
		t.Error("episode: no chapters parsed")
	}
	// Watch context from the show playlist must resolve a queue.
	if ep.ShowPlaylistID != "" {
		w, err := c.Next(ctx, ep.VideoID, NextOptions{PlaylistID: ep.ShowPlaylistID})
		if err != nil {
			t.Fatalf("episode watch context: %v", err)
		}
		if len(w.Queue) == 0 {
			t.Error("episode watch: empty queue")
		}
	}
}
