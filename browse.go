package ytmusic

import (
	"context"
	"encoding/base64"
	"regexp"
	"strings"

	"github.com/TeamShryne/medio-core/parser"
)

// BrowsePageIDs for the fixed surfaces. These ids are stable wire
// identifiers (from live traffic); everything dynamic (chips, country
// params, mood params, section ViewAlls) is read from responses instead.
const (
	BrowseHome           = "FEmusic_home"
	BrowseExplore        = "FEmusic_explore"
	BrowseNewReleases    = "FEmusic_new_releases"
	BrowseCharts         = "FEmusic_charts"
	BrowseMoodsAndGenres = "FEmusic_moods_and_genres"
	BrowseMoodCategory   = "FEmusic_moods_and_genres_category"
	BrowsePodcastsHub    = "FEmusic_non_music_audio"
	BrowseLibraryLanding = "FEmusic_library_landing"
	BrowseLikedPlaylists = "FEmusic_liked_playlists"
	BrowseLikedSongs     = "FEmusic_liked_videos"
	BrowseLikedAlbums    = "FEmusic_liked_albums"
	BrowseLikedVideos    = "FEmusic_liked_videos_recent" // best-known; library tabs vary by account
	BrowseLibraryArtists = "FEmusic_library_corpus_track_artists"
	BrowseSubscriptions  = "FEmusic_library_corpus_artists"
	BrowseHistory        = "FEmusic_history"
	BrowseUploadsSongs   = "FEmusic_library_upload_songs"
	BrowseUploadsAlbums  = "FEmusic_library_upload_albums"
	BrowseDownloads      = "FEmusic_downloads"
)

// Browse fetches any browseId page and parses it generically. This is the
// escape hatch that makes the library complete: every surface of the web
// client (including ones added upstream after this code was written) is a
// browseId + optional params, and ParsePage handles the response shape.
func (c *Client) Browse(ctx context.Context, browseID string, params string) (*Page, error) {
	body := map[string]any{"browseId": browseID}
	if params != "" {
		body["params"] = params
	}
	tok, err := c.do(ctx, "browse", body, requestOptions{})
	if err != nil {
		return nil, err
	}
	return ParsePage(tok.JSON, tok.Raw), nil
}

// BrowseRaw fetches a browseId and returns the decoded JSON unparsed
// (for surfaces whose shape the generic walker does not model yet).
func (c *Client) BrowseRaw(ctx context.Context, browseID string, params string) (any, []byte, error) {
	body := map[string]any{"browseId": browseID}
	if params != "" {
		body["params"] = params
	}
	tok, err := c.do(ctx, "browse", body, requestOptions{})
	if err != nil {
		return nil, nil, err
	}
	return tok.JSON, tok.Raw, nil
}

// BrowseContinuation fetches the next page for a body-style continuation
// token (browse/search-filtered/watch/library shelves).
func (c *Client) BrowseContinuation(ctx context.Context, token string) (*Page, error) {
	if token == "" {
		return nil, InvalidArg("empty continuation token")
	}
	tok, err := c.do(ctx, "browse", map[string]any{"continuation": token}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return ParsePage(tok.JSON, tok.Raw), nil
}

// Home fetches the homepage (FEmusic_home) first page: mood chips carry
// per-chip browse params in Page.Chips; Page.Continuation pages more
// carousels (fetch with BrowseContinuation).
func (c *Client) Home(ctx context.Context) (*Page, error) {
	return c.Browse(ctx, BrowseHome, "")
}

// HomeWithParams fetches a home chip page (params from a Chip returned by
// Home — e.g. the "Podcasts" or mood chips).
func (c *Client) HomeWithParams(ctx context.Context, params string) (*Page, error) {
	return c.Browse(ctx, BrowseHome, params)
}

// Explore fetches the explore page (tabs + nav buttons in the response).
func (c *Client) Explore(ctx context.Context) (*Page, error) {
	return c.Browse(ctx, BrowseExplore, "")
}

// NewReleases fetches FEmusic_new_releases (Explore → New releases tab).
func (c *Client) NewReleases(ctx context.Context) (*Page, error) {
	return c.Browse(ctx, BrowseNewReleases, "")
}

// Charts fetches the charts page for the client's region and also parses
// the country selector (every country + its browse params) from the
// response — see ChartsWithParams to switch country.
func (c *Client) Charts(ctx context.Context) (*ChartsPage, error) {
	return c.charts(ctx, "sgYPRkVtdXNpY19leHBsb3Jl")
}

// ChartsWithParams fetches charts with params taken from a ChartOption.
func (c *Client) ChartsWithParams(ctx context.Context, params string) (*ChartsPage, error) {
	return c.charts(ctx, params)
}

func (c *Client) charts(ctx context.Context, params string) (*ChartsPage, error) {
	page, err := c.Browse(ctx, BrowseCharts, params)
	if err != nil {
		return nil, err
	}
	cp := &ChartsPage{Page: page}
	cp.Countries = chartCountries(page.Raw)
	// The selected option carries no selectedCommand (hence no params);
	// backfill it with the params that produced this page so every option
	// is openable via ChartsWithParams.
	for i := range cp.Countries {
		if cp.Countries[i].Selected && cp.Countries[i].Params == "" {
			cp.Countries[i].Params = params
			cp.Countries[i].BrowseID = BrowseCharts
		}
	}
	for _, o := range cp.Countries {
		if o.Selected {
			cp.SelectedCountry = o.Label
		}
	}
	return cp, nil
}

// chartCountries extracts the country multi-select options from a charts
// response (musicSortFilterButtonRenderer → musicMultiSelectMenuRenderer).
func chartCountries(raw []byte) []ChartOption {
	resp, err := decodeJSON(raw)
	if err != nil {
		return nil
	}
	var out []ChartOption
	var walk func(v any)
	walk = func(v any) {
		if m, ok := parser.Get(v, "musicMultiSelectMenuRenderer"); ok {
			if arr, ok := parser.ArrAt(m, "options"); ok {
				for _, o := range arr {
					p, ok := parser.Get(o, "musicMultiSelectMenuItemRenderer")
					if !ok {
						continue
					}
					opt := ChartOption{Label: parser.TextAt(p, "title")}
					opt.Code = chartCodeFromEntityKey(parser.StringAt(p, "formItemEntityKey"))
					opt.FormEntityKey, _ = parser.StrAt(p, "formItemEntityKey")
					// The selected country is the one option WITHOUT a
					// selectedCommand (every other option carries the
					// command that would select it); selectedIcon is
					// present on all options. Verified live 2026-12.
					if _, hasCmd := parser.Get(p, "selectedCommand"); !hasCmd {
						opt.Selected = true
					}
					// The browse command lives inside selectedCommand's
					// commandExecutorCommand.commands[].
					if arr2, ok := parser.ArrAt(p, "/selectedCommand/commandExecutorCommand/commands"); ok {
						for _, cmd := range arr2 {
							if b, ok := parser.Ptr(cmd, "/musicBrowseFormBinderCommand/browseEndpoint"); ok {
								opt.BrowseID, _ = parser.StrAt(b, "browseId")
								opt.Params, _ = parser.StrAt(b, "params")
							}
						}
					}
					if opt.Label != "" {
						// The menu repeats the selected country at the
						// top of the list — dedupe by label.
						dup := false
						for _, prev := range out {
							if prev.Label == opt.Label {
								dup = true
								break
							}
						}
						if !dup {
							out = append(out, opt)
						}
					}
				}
			}
			return
		}
		switch node := v.(type) {
		case map[string]any:
			for _, x := range node {
				walk(x)
			}
		case []any:
			for _, x := range node {
				walk(x)
			}
		}
	}
	walk(resp)
	return out
}

// MoodsAndGenres fetches the moods & genres index. Category tiles are
// Items whose BrowseParams open MoodCategory.
func (c *Client) MoodsAndGenres(ctx context.Context) (*Page, error) {
	return c.Browse(ctx, BrowseMoodsAndGenres, "")
}

// MoodCategory fetches one mood/genre category page (params from a tile).
func (c *Client) MoodCategory(ctx context.Context, params string) (*Page, error) {
	if params == "" {
		return nil, InvalidArg("empty mood category params")
	}
	return c.Browse(ctx, BrowseMoodCategory, params)
}

// Podcasts fetches the podcasts hub (Explore → Podcasts / FEmusic_non_music_audio).
func (c *Client) Podcasts(ctx context.Context) (*Page, error) {
	return c.Browse(ctx, BrowsePodcastsHub, "")
}

// --- id normalization -------------------------------------------------------

// NormalizeAlbumID strips URL/bare-id variations to the MPREb_… browse id.
// Accepts "MPREb_…", "browse/MPREb_…", full music.youtube.com URLs, and
// "album/MPREb_…". Returns "" for unrecognised shapes.
func NormalizeAlbumID(s string) string {
	s = trimID(s)
	switch {
	case strings.HasPrefix(s, "MPREb_"):
		return s
	case strings.HasPrefix(s, "MPRE"):
		return s
	}
	return ""
}

// NormalizePlaylistID strips to a bare playlist id (VL/OLAK…/PL…/RD… kept
// as-is; the VL prefix is added at browse time by NormalizePlaylistBrowseID).
func NormalizePlaylistID(s string) string {
	s = trimID(s)
	if strings.HasPrefix(s, "OLAK5uy_") {
		return s
	}
	// Any VL… browse id is a playlist (VLPL… user playlists, VLLM liked
	// music, VLLL liked videos, VLOLAK… album-as-playlist, …).
	if strings.HasPrefix(s, "VL") {
		return s
	}
	// Bare ids: LM (liked music mix), LL (liked videos), PL…, RD… (radio/
	// mixes), OLAK… (album playlists), UU… (uploads).
	for _, p := range []string{"PL", "RD", "OLAK", "UU", "LM", "LL"} {
		if strings.HasPrefix(s, p) {
			return s
		}
	}
	return ""
}

// NormalizePlaylistBrowseID converts any playlist-shaped id to the browseId
// the browse endpoint expects (VL prefix for PL/RD/OL…, unchanged otherwise).
func NormalizePlaylistBrowseID(id string) string {
	switch {
	case strings.HasPrefix(id, "VL"):
		return id
	case strings.HasPrefix(id, "PL"), strings.HasPrefix(id, "RD"), strings.HasPrefix(id, "OL"), strings.HasPrefix(id, "LM"), strings.HasPrefix(id, "LL"):
		return "VL" + id
	default:
		return id
	}
}

// NormalizeShowID strips to the MPSP… podcast-show browse id.
func NormalizeShowID(s string) string {
	s = trimID(s)
	switch {
	case strings.HasPrefix(s, "MPSP"):
		return s
	case strings.HasPrefix(s, "PLE"), strings.HasPrefix(s, "PL"):
		return "MPSP" + s
	}
	return ""
}

// NormalizeArtistID strips to a UC… channel/artist id.
func NormalizeArtistID(s string) string {
	s = trimID(s)
	if strings.HasPrefix(s, "UC") {
		return s
	}
	return ""
}

// DiscographyID returns the combined discography browse id for an artist
// (MPAD<UC…>): every release in one list with type chips + sort. Open with
// ArtistSection(id, "").
func DiscographyID(artistID string) string {
	id := NormalizeArtistID(artistID)
	if id == "" {
		return ""
	}
	return "MPAD" + id
}

func trimID(s string) string {
	s = strings.TrimSpace(s)
	for _, pref := range []string{"https://music.youtube.com/", "https://www.youtube.com/", "http://music.youtube.com/"} {
		s = strings.TrimPrefix(s, pref)
	}
	for _, pref := range []string{"browse/", "playlist?list=", "album/", "channel/", "podcast/", "watch?v="} {
		if strings.HasPrefix(s, pref) {
			s = s[len(pref):]
			break
		}
	}
	// Drop query/anchor tails and path tails.
	if i := strings.IndexAny(s, "?&#/"); i >= 0 {
		s = s[:i]
	}
	return s
}

// --- typed detail pages -----------------------------------------------------

// Album fetches an album page (MPREb_… or OLAK… album-as-playlist).
func (c *Client) Album(ctx context.Context, id string) (*DiscographyView, error) {
	bid := NormalizeAlbumID(id)
	if bid == "" {
		// Album-as-playlist ids (OLAK5uy_…) open through the playlist path.
		if pid := NormalizePlaylistID(id); pid != "" {
			return c.Playlist(ctx, pid)
		}
		return nil, InvalidArg("unrecognised album id: " + id)
	}
	page, err := c.Browse(ctx, bid, "")
	if err != nil {
		return nil, err
	}
	return AlbumPageOf(page), nil
}

// Playlist fetches a playlist page (any of VL…, OLAK…, PL…, RD…, UU…).
func (c *Client) Playlist(ctx context.Context, id string) (*DiscographyView, error) {
	pid := NormalizePlaylistID(id)
	if pid == "" {
		return nil, InvalidArg("unrecognised playlist id: " + id)
	}
	page, err := c.Browse(ctx, NormalizePlaylistBrowseID(pid), "")
	if err != nil {
		return nil, err
	}
	return PlaylistPageOf(page), nil
}

// PodcastShow fetches a podcast show page (MPSP… browse id, or a PLE…/PL…
// playlist id which is normalised to MPSP…).
func (c *Client) PodcastShow(ctx context.Context, id string) (*Page, error) {
	bid := NormalizeShowID(id)
	if bid == "" {
		return nil, InvalidArg("unrecognised podcast show id: " + id)
	}
	return c.Browse(ctx, bid, "")
}

// Artist fetches an artist page (UC…).
func (c *Client) Artist(ctx context.Context, id string) (*ArtistPage, error) {
	aid := NormalizeArtistID(id)
	if aid == "" {
		return nil, InvalidArg("unrecognised artist id: " + id)
	}
	page, err := c.Browse(ctx, aid, "")
	if err != nil {
		return nil, err
	}
	return ArtistPageOf(page), nil
}

// ArtistSection fetches an artist sub-page (discography albums/singles/
// videos/related/playlists…) using the browseId+params from a section's
// ViewAll (or DiscographyID with empty params).
func (c *Client) ArtistSection(ctx context.Context, browseID, params string) (*Page, error) {
	if browseID == "" {
		return nil, InvalidArg("empty artist section browseId")
	}
	return c.Browse(ctx, browseID, params)
}

// Channel fetches a user-channel page (UC… with optional params from a
// search Profile result).
func (c *Client) Channel(ctx context.Context, id, params string) (*Page, error) {
	cid := NormalizeArtistID(id)
	if cid == "" {
		return nil, InvalidArg("unrecognised channel id: " + id)
	}
	return c.Browse(ctx, cid, params)
}

var reChartCode = regexp.MustCompile(`([A-Z]{2})FEmusic`)

// chartCodeFromEntityKey extracts the ISO code embedded in a charts
// formItemEntityKey ("...316766567INFEmusic_explore…" -> "IN", Global="ZZ").
func chartCodeFromEntityKey(key string) string {
	key = strings.TrimSpace(key)
	if un, err := strings.ReplaceAll(key, "%3D", "="), error(nil); err == nil {
		key = un
	}
	pad := ""
	switch len(key) % 4 {
	case 2:
		pad = "=="
	case 3:
		pad = "="
	}
	raw, err := base64.URLEncoding.DecodeString(key + pad)
	if err != nil {
		raw, err = base64.StdEncoding.DecodeString(key + pad)
		if err != nil {
			return ""
		}
	}
	if m := reChartCode.FindSubmatch(raw); m != nil {
		return string(m[1])
	}
	return ""
}

// BrowseForm fetches a browse page with form state (the charts country
// selector submits formData.selectedValues). This is the generic shape
// for server-driven filter forms.
func (c *Client) BrowseForm(ctx context.Context, browseID, params string, selectedValues []string) (*Page, error) {
	body := map[string]any{"browseId": browseID}
	if params != "" {
		body["params"] = params
	}
	sel := make([]any, len(selectedValues))
	for i, v := range selectedValues {
		sel[i] = v
	}
	body["formData"] = map[string]any{"selectedValues": sel}
	body["navigationType"] = "BROWSE_NAVIGATION_TYPE_LOAD_IN_PLACE"
	tok, err := c.do(ctx, "browse", body, requestOptions{})
	if err != nil {
		return nil, err
	}
	return ParsePage(tok.JSON, tok.Raw), nil
}

// ChartsForCountry fetches charts for an ISO country code ("IN", "ZZ" for
// Global, …) — codes come from ChartOption.Code. Verified against the web
// client's form submission (browseId + formData.selectedValues).
func (c *Client) ChartsForCountry(ctx context.Context, code string) (*ChartsPage, error) {
	if code == "" {
		return nil, InvalidArg("empty charts country code")
	}
	page, err := c.BrowseForm(ctx, BrowseCharts, "sgYPRkVtdXNpY19leHBsb3Jl", []string{code})
	if err != nil {
		return nil, err
	}
	cp := &ChartsPage{Page: page}
	cp.Countries = chartCountries(page.Raw)
	for i := range cp.Countries {
		if cp.Countries[i].Code == code {
			cp.Countries[i].Selected = true
			if cp.Countries[i].Params == "" {
				cp.Countries[i].Params = "sgYPRkVtdXNpY19leHBsb3Jl"
				cp.Countries[i].BrowseID = BrowseCharts
			}
			cp.SelectedCountry = cp.Countries[i].Label
		} else if cp.Countries[i].Code != code {
			// Server echoes the form state; trust the requested code.
			cp.Countries[i].Selected = false
		}
	}
	return cp, nil
}
