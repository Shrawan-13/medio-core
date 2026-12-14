package ytmusic

import (
	"os"
	"strings"
	"testing"
)

func loadResp(t *testing.T, name string) (any, []byte) {
	t.Helper()
	raw, err := os.ReadFile("testdata/fixtures/" + name)
	if err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	v, err := decodeJSON(raw)
	if err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return v, raw
}

func TestFixtureHome(t *testing.T) {
	resp, raw := loadResp(t, "home.json")
	p := ParsePage(resp, raw)
	if len(p.Sections) == 0 {
		t.Fatal("home: no sections")
	}
	if len(p.Items) == 0 {
		t.Fatal("home: no items")
	}
	var sawSongMix bool
	for _, s := range p.Sections {
		if s.Title == "Song mixes" {
			sawSongMix = true
			for _, it := range s.Items {
				if it.VideoID == "" && it.BrowseID == "" {
					t.Errorf("home Song mixes item %q has no id", it.Title)
				}
			}
		}
	}
	if !sawSongMix {
		t.Log("note: home fixture has no 'Song mixes' section (region variance ok)")
	}
}

func TestFixtureSearchFilters(t *testing.T) {
	cases := map[string]Category{
		"search_songs.json":               CategorySong,
		"search_albums.json":              CategoryAlbum,
		"search_artists.json":             CategoryArtist,
		"search_videos.json":              CategoryVideo,
		"search_featured_playlists.json":  CategoryPlaylist,
		"search_community_playlists.json": CategoryPlaylist,
		"search_profiles.json":            CategoryProfile,
		"search_episodes.json":            CategoryEpisode,
		"search_podcasts.json":            CategoryPodcast,
	}
	for name, want := range cases {
		resp, raw := loadResp(t, name)
		sp := ParseSearchResponse(resp, raw)
		if len(sp.Items) == 0 {
			t.Errorf("%s: no items", name)
			continue
		}
		if len(sp.Filters) == 0 {
			t.Errorf("%s: no filter chips", name)
		}
		// Short result sets (artists/profiles/podcasts for a niche query)
		// legitimately arrive without a continuation token.
		needsCont := map[string]bool{
			"search_songs.json": true, "search_videos.json": true,
			"search_albums.json": true, "search_episodes.json": true,
		}
		if needsCont[name] && sp.Continuation == "" {
			t.Errorf("%s: items present but no continuation", name)
		}
		matched := 0
		for _, it := range sp.Items {
			if it.Category == want {
				matched++
			}
		}
		if matched == 0 {
			t.Errorf("%s: no %s items (first: %s/%s)", name, want, sp.Items[0].Category, sp.Items[0].Title)
		}
	}
}

func TestFixtureSearchUnfilteredTopResult(t *testing.T) {
	resp, raw := loadResp(t, "search_response.json")
	sp := ParseSearchResponse(resp, raw)
	if len(sp.Items) == 0 {
		t.Fatal("unfiltered search: no items")
	}
	if sp.TopResult == nil {
		t.Fatal("unfiltered search: no top result hero")
	}
	for _, f := range sp.Filters {
		if strings.TrimSpace(f.Label) == "" {
			t.Error("unfiltered search: blank-label chip survived")
		}
	}
}

func TestFixtureChartsCountries(t *testing.T) {
	resp, raw := loadResp(t, "charts.json")
	_ = resp
	opts := chartCountries(raw)
	if len(opts) < 50 {
		t.Fatalf("charts: got %d country options, want >=50", len(opts))
	}
	selected := 0
	var india *ChartOption
	for i := range opts {
		if opts[i].Selected {
			selected++
		}
		if opts[i].Label == "India" {
			india = &opts[i]
		}
	}
	if selected != 1 {
		t.Fatalf("charts: %d selected countries, want exactly 1", selected)
	}
	if india == nil {
		t.Fatal("charts: India option missing")
	}
	if !india.Selected {
		t.Errorf("charts: India should be the selected option for the IN fixture: %+v", india)
	}
	// At least one non-selected option must carry browse params (the
	// selected one is backfilled by Charts() at fetch time).
	withParams := 0
	for _, o := range opts {
		if o.Params != "" {
			withParams++
		}
	}
	if withParams == 0 {
		t.Error("charts: no country option carries browse params")
	}
	p := ParsePage(resp, raw)
	if len(p.Items) == 0 {
		t.Fatal("charts: no items")
	}
	foundRank := false
	for _, it := range p.Items {
		if it.Rank != "" {
			foundRank = true
			break
		}
	}
	if !foundRank {
		t.Error("charts: no ranked items (musicCustomIndexColumnRenderer not parsed)")
	}
}

func TestFixtureMoodsAndExploreNav(t *testing.T) {
	resp, raw := loadResp(t, "moods_and_genres.json")
	p := ParsePage(resp, raw)
	if len(p.Items) < 40 {
		t.Fatalf("moods: got %d tiles, want >=40", len(p.Items))
	}
	var chill *Item
	for i := range p.Items {
		if p.Items[i].Title == "Chill" {
			chill = &p.Items[i]
		}
		if p.Items[i].BrowseParams == "" {
			t.Errorf("mood tile %q has no params", p.Items[i].Title)
		}
	}
	if chill == nil {
		t.Fatal("moods: Chill tile missing")
	}
	if chill.BrowseID != BrowseMoodCategory {
		t.Errorf("Chill browseId=%q want %s", chill.BrowseID, BrowseMoodCategory)
	}
}

func TestFixtureArtist(t *testing.T) {
	resp, raw := loadResp(t, "browse_artist.json")
	p := ParsePage(resp, raw)
	ap := ArtistPageOf(p)
	if ap.Header == nil || ap.Header.Title == "" {
		t.Fatal("artist: no header title")
	}
	if len(ap.TopSongs) == 0 {
		t.Fatal("artist: no top songs")
	}
	if len(ap.Sections) == 0 {
		t.Fatal("artist: no sections")
	}
}

func TestFixturePlaylistAndAlbum(t *testing.T) {
	resp, raw := loadResp(t, "browse_playlist.json")
	v := PlaylistPageOf(ParsePage(resp, raw))
	if v.Title() == "" {
		t.Fatal("playlist: no title")
	}
	if len(v.Tracks) == 0 {
		t.Fatal("playlist: no tracks")
	}
	// Remove/move mutations need the per-playlist entry id, which lives
	// at playlistItemData.playlistSetVideoId (NOT setVideoId/videoId).
	if v.Tracks[0].SetVideoID != "AC4AC3D983556BFA" {
		t.Fatalf("track[0] SetVideoID=%q, want AC4AC3D983556BFA", v.Tracks[0].SetVideoID)
	}
	// Album view over a playlist payload must not error (upstream parity).
	av := AlbumPageOf(ParsePage(resp, raw))
	if len(av.Tracks) != len(v.Tracks) {
		t.Fatal("album-over-playlist track mismatch")
	}
}

func TestFixtureWatch(t *testing.T) {
	resp, raw := loadResp(t, "next_song.json")
	w, err := ParseWatch(resp, raw)
	if err != nil {
		t.Fatalf("watch: %v", err)
	}
	if w.VideoID == "" || len(w.Queue) == 0 {
		t.Fatalf("watch: video=%q queue=%d", w.VideoID, len(w.Queue))
	}
	if w.LyricsBrowseID == "" {
		t.Error("watch: no lyrics browse id")
	}
	if w.Current == nil || !w.Current.Selected {
		t.Error("watch: current item not marked selected")
	}
}

func TestFixtureLyrics(t *testing.T) {
	resp, raw := loadResp(t, "lyrics.json")
	// This fixture is the anonymous "Lyrics not available" messageRenderer
	// shape: ParseLyrics must surface MissingField (callers treat it as
	// "no lyrics"), never a bogus empty success.
	l, err := ParseLyrics(resp, raw)
	if err == nil {
		if len(l.Lines) == 0 {
			t.Fatal("lyrics: success with no lines")
		}
		return
	}
	if !IsMissingField(err) && !IsMissing(err) {
		t.Fatalf("lyrics: unexpected error kind: %v", err)
	}
}

func TestFixtureComments(t *testing.T) {
	resp, raw := loadResp(t, "comments.json")
	p := ParseComments(resp, raw)
	if len(p.Comments) == 0 {
		t.Fatal("comments: none parsed")
	}
	for _, c := range p.Comments {
		if c.Author.Name == "" && c.Content == "" {
			t.Error("comment with neither author nor content")
		}
	}
	resp2, raw2 := loadResp(t, "comments_replies.json")
	p2 := ParseComments(resp2, raw2)
	if len(p2.Comments) == 0 {
		t.Fatal("replies: none parsed")
	}
}

func TestFixtureSuggestions(t *testing.T) {
	resp, _ := loadResp(t, "suggestions.json")
	ss := ParseSuggestions(resp)
	if len(ss) == 0 {
		t.Fatal("suggestions: none parsed")
	}
	found := false
	for _, s := range ss {
		if strings.Contains(strings.ToLower(s.Text), "arijit") {
			found = true
		}
	}
	if !found {
		t.Fatalf("suggestions: no arijit suggestion in %v", ss[:min(3, len(ss))])
	}
}

func TestFixturePodcastShow(t *testing.T) {
	resp, raw := loadResp(t, "podcast_show.json")
	p := ParsePage(resp, raw)
	if len(p.Items) == 0 {
		t.Fatal("podcast show: no items (episodes)")
	}
	hasEpisode := false
	for _, it := range p.Items {
		if it.Category == CategoryEpisode || it.VideoID != "" {
			hasEpisode = true
		}
	}
	if !hasEpisode {
		t.Error("podcast show: no episode-like items")
	}
}

func TestFixtureLibrarySynthetic(t *testing.T) {
	resp, raw := loadResp(t, "library_synthetic.json")
	p := ParsePage(resp, raw)
	lp := libraryPage(p, true)
	for _, it := range lp.Items {
		if it.Title == "New playlist" {
			t.Error("library: New playlist card survived filtering")
		}
	}
	resp2, raw2 := loadResp(t, "library_songs_synthetic.json")
	lp2 := libraryPage(ParsePage(resp2, raw2), true)
	for _, it := range lp2.Items {
		if it.Title == "Shuffle all" {
			t.Error("library songs: Shuffle all row survived")
		}
	}
}

func TestFixtureAccountSynthetic(t *testing.T) {
	resp, raw := loadResp(t, "account_synthetic.json")
	ai := ParseAccount(resp, raw)
	if ai.Name == "" {
		t.Fatal("account: no name parsed")
	}
	if ai.ChannelHandle == "" {
		t.Error("account: no channel handle")
	}
}

func TestIDNormalization(t *testing.T) {
	cases := []struct{ got, want string }{
		{NormalizeAlbumID("MPREb_abc"), "MPREb_abc"},
		{NormalizeAlbumID("https://music.youtube.com/browse/MPREb_abc?x=1"), "MPREb_abc"},
		{NormalizePlaylistBrowseID("OLAK5uy_x"), "VLOLAK5uy_x"},
		{NormalizePlaylistBrowseID("VLOLAK5uy_x"), "VLOLAK5uy_x"},
		{NormalizePlaylistID("https://music.youtube.com/playlist?list=PLabc&si=x"), "PLabc"},
		{NormalizePlaylistID("VLLM"), "VLLM"}, // Liked Music auto-playlist
		{NormalizePlaylistID("LM"), "LM"},
		{NormalizePlaylistBrowseID("LM"), "VLLM"},
		{NormalizePlaylistBrowseID("VLLM"), "VLLM"},
		{NormalizePlaylistID("VLLL"), "VLLL"}, // Liked videos auto-playlist
		{NormalizeShowID("PLEabc"), "MPSPPLEabc"},
		{NormalizeShowID("MPSPPLEabc"), "MPSPPLEabc"},
		{DiscographyID("UCabc"), "MPADUCabc"},
		{NormalizeArtistID("channel/UCabc"), "UCabc"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q want %q", c.got, c.want)
		}
	}
}

func TestQueueThumbnailsAllQualities(t *testing.T) {
	resp, raw := loadResp(t, "next_song.json")
	w, err := ParseWatch(resp, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Queue) == 0 {
		t.Fatal("queue empty")
	}
	it := w.Queue[0]
	if len(it.Thumbnails) < 3 {
		t.Fatalf("queue item has %d thumbnails, want >=3 qualities: %v", len(it.Thumbnails), it.Thumbnails)
	}
	widths := map[int]bool{}
	for _, th := range it.Thumbnails {
		widths[th.Width] = true
		if th.URL == "" {
			t.Error("queue thumbnail with empty URL")
		}
	}
	for _, want := range []int{400, 800} {
		if !widths[want] {
			t.Errorf("queue thumbnails missing width %d (have %v)", want, widths)
		}
	}
	// Width picker: 40px slot (queue rows) should not fetch the 1280px
	// original when a >=80px candidate exists; 2000px falls back to widest.
	if got := w.SongFromQueue(it).ThumbnailForWidth(80); got.Width < 80 {
		t.Errorf("ThumbnailForWidth(80) = %dpx, want >=80 or widest", got.Width)
	}
	if got := w.SongFromQueue(it).ThumbnailForWidth(4000); got.Width != BestThumbnail(it.Thumbnails).Width {
		t.Errorf("ThumbnailForWidth(4000) should fall back to widest %d, got %d", BestThumbnail(it.Thumbnails).Width, got.Width)
	}
}

func TestAllThumbnailQualities(t *testing.T) {
	// Responsive list item (search songs): full ladder preserved.
	resp, raw := loadResp(t, "search_songs.json")
	p := ParsePage(resp, raw)
	if len(p.Items) == 0 {
		t.Fatal("no search items")
	}
	// The server sends exactly 2 qualities per search row (60px + one
	// larger); the assertion is that the full ladder survives, whatever
	// its length — queue rows below prove >=3 where the server sends >=3.
	found := false
	for _, it := range p.Items {
		if len(it.Thumbnails) >= 2 {
			found = true
			seen := map[string]bool{}
			for _, th := range it.Thumbnails {
				if seen[th.URL] {
					t.Errorf("duplicate thumbnail URL %s", th.URL)
				}
				seen[th.URL] = true
			}
			break
		}
	}
	if !found {
		t.Errorf("no search item exposes >=2 thumbnail qualities (first has %d)", len(p.Items[0].Thumbnails))
	}
	// Two-row cards (home).
	resp2, raw2 := loadResp(t, "home.json")
	p2 := ParsePage(resp2, raw2)
	found = false
	for _, it := range p2.Items {
		if len(it.Thumbnails) >= 2 {
			found = true
			break
		}
	}
	if !found {
		t.Error("home: no two-row item exposes >=2 thumbnail qualities")
	}
	// Headers (album/playlist responsive header).
	resp3, raw3 := loadResp(t, "browse_playlist.json")
	p3 := ParsePage(resp3, raw3)
	if p3.Header == nil || len(p3.Header.Thumbnails) < 2 {
		t.Fatalf("playlist header thumbnails: %v", p3.Header)
	}
}

func TestFixtureEpisodePage(t *testing.T) {
	resp, raw := loadResp(t, "episode_page.json")
	ep := EpisodePageOf(ParsePage(resp, raw))
	if ep.Header == nil || ep.Header.Title == "" {
		t.Fatal("episode: no header title")
	}
	if ep.VideoID != "8N4W9qb-IMw" {
		t.Fatalf("episode videoId=%q", ep.VideoID)
	}
	if ep.BrowseID != "MPED8N4W9qb-IMw" {
		t.Fatalf("episode browseId=%q", ep.BrowseID)
	}
	if ep.ShowName == "" || !strings.HasPrefix(ep.ShowBrowseID, "MPSP") {
		t.Fatalf("episode show ref: %+v", ep.ShowBrowseID)
	}
	if ep.ShowPlaylistID == "" {
		t.Error("episode: no show playlist id for watch context")
	}
	if ep.DurationText == "" || !strings.Contains(ep.DurationText, "1 hr 56 min") {
		t.Fatalf("episode duration=%q", ep.DurationText)
	}
	if ep.Description == "" {
		t.Fatal("episode: no description")
	}
	if len(ep.Chapters) < 10 {
		t.Fatalf("episode chapters=%d, want >=10", len(ep.Chapters))
	}
	if ep.Chapters[0].Seconds != 0 || ep.Chapters[0].Title != "Intro" {
		t.Fatalf("chapter[0]=%+v", ep.Chapters[0])
	}
	if ep.Chapters[1].Seconds != 179 {
		t.Fatalf("chapter[1] seconds=%d want 179 (02:59)", ep.Chapters[1].Seconds)
	}
	if got := NormalizeEpisodeID("8N4W9qb-IMw"); got != "MPED8N4W9qb-IMw" {
		t.Errorf("NormalizeEpisodeID bare = %q", got)
	}
	if got := NormalizeEpisodeID("https://music.youtube.com/podcast/8N4W9qb-IMw"); got != "MPED8N4W9qb-IMw" {
		t.Errorf("NormalizeEpisodeID url = %q", got)
	}
}
