package ytmusic

import (
	"encoding/json"
	"fmt"

	"github.com/TeamShryne/medio-core/parser"
)

// Category is the classification of an Item. Classification is structural
// first (page type / music video type / browse-id prefix) and falls back to
// the leading subtitle word, which is localized — see classifyItem.
type Category int

const (
	// CategoryUnknown is an unclassifiable item.
	CategoryUnknown Category = iota
	// CategorySong is an audio track (MUSIC_VIDEO_TYPE_ATV).
	CategorySong
	// CategoryVideo is a music video (MUSIC_VIDEO_TYPE_OMV).
	CategoryVideo
	// CategoryAlbum is an album, single or EP.
	CategoryAlbum
	// CategoryArtist is an artist page.
	CategoryArtist
	// CategoryPlaylist is a (featured or community) playlist.
	CategoryPlaylist
	// CategoryEpisode is a podcast episode.
	CategoryEpisode
	// CategoryPodcast is a podcast show.
	CategoryPodcast
	// CategoryProfile is a user channel (MUSIC_PAGE_TYPE_USER_CHANNEL).
	CategoryProfile
	// CategoryChapter is a chapter/timestamp entry (rare).
	CategoryChapter
)

func (c Category) String() string {
	switch c {
	case CategorySong:
		return "Song"
	case CategoryVideo:
		return "Video"
	case CategoryAlbum:
		return "Album"
	case CategoryArtist:
		return "Artist"
	case CategoryPlaylist:
		return "Playlist"
	case CategoryEpisode:
		return "Episode"
	case CategoryPodcast:
		return "Podcast"
	case CategoryProfile:
		return "Profile"
	case CategoryChapter:
		return "Chapter"
	default:
		return "Unknown"
	}
}

// Ref is a linked name inside a subtitle/byline (artist, album, channel).
type Ref struct {
	Name     string
	ID       string // browseId (UC…, MPREb_…, VL…); "" for display-only runs
	PageType string // MUSIC_PAGE_TYPE_* when the endpoint carries it
	Params   string
}

// Run is one text run with its decoded navigation endpoint (if linked).
type Run struct {
	Text         string
	BrowseID     string
	BrowseParams string
	PageType     string
	VideoID      string
	PlaylistID   string
	Params       string // watch or search params
}

// RunsText concatenates run texts.
func RunsText(runs []Run) string {
	s := ""
	for _, r := range runs {
		s += r.Text
	}
	return s
}

// MenuItem is one entry of an item's overflow ("action") menu. Fields that
// only exist in the menu upstream (album id on some rows, "View song
// credits", the radio/mix watchPlaylist endpoint) are reachable here.
type MenuItem struct {
	Label    string
	IconType string
	// Kind is the renderer family: "service", "toggle", "download",
	// "navigation", or the raw renderer name when unrecognised.
	Kind string
	// ToggleState is "STATE_ON"/"STATE_OFF" for toggle items.
	ToggleState string
	// Target video/playlist/browse ids decoded from the service endpoint.
	VideoID      string
	PlaylistID   string
	BrowseID     string
	BrowseParams string
	PageType     string
	Params       string
	// WatchPlaylist is set when the action opens a radio/mix playlist.
	WatchPlaylistID string
	WatchVideoID    string
	WatchParams     string
	RunText         string // concatenated text runs of the label, when present
	TrackingParams  string
	// Raw is the full menu-item JSON node.
	Raw json.RawMessage
}

// Thumbnail is one artwork ladder entry.
type Thumbnail struct {
	URL    string
	Width  int
	Height int
}

// BestThumbnail returns the widest thumbnail in the ladder.
func BestThumbnail(t []Thumbnail) Thumbnail {
	if len(t) == 0 {
		return Thumbnail{}
	}
	b := t[0]
	for _, x := range t[1:] {
		if x.Width > b.Width {
			b = x
		}
	}
	return b
}

func toThumbs(in []parser.Thumbnail) []Thumbnail {
	out := make([]Thumbnail, 0, len(in))
	for _, t := range in {
		out = append(out, Thumbnail{URL: t.URL, Width: int(t.Width), Height: int(t.Height)})
	}
	return out
}

// Item is one parsed result: a song, video, album, artist, playlist,
// episode, podcast, profile, or a chart row. Nothing is dropped: Columns
// holds every flex column as runs, Menu holds every overflow action, and
// Raw holds the complete original JSON node.
type Item struct {
	Category  Category
	Title     string
	TitleRuns []Run
	// Subtitle is the full subtitle runs (artists • album • year • …).
	SubtitleRuns []Run
	Subtitle     string
	// Columns is every flex column's runs (list items). Two-row items fill
	// the first column with the subtitle.
	Columns [][]Run
	// BylineColumns for responsive items: the runs of the long byline column.
	Artists []Ref
	Album   *Ref
	// Channel is the uploader channel behind a user-uploaded video. Kept
	// separate from Artists: a UC id opens a channel page, not an artist
	// page. Official music videos credit the artist and have no uploader.
	Channel        *Ref
	VideoID        string
	BrowseID       string
	BrowseParams   string
	PlaylistID     string // watch-context playlist (RD…/VL…/OLAK…)
	WatchParams    string
	WatchIndex     int64
	HasWatchIndex  bool
	PageType       string
	MusicVideoType string
	// SetVideoID is playlistItemData.playlistSetVideoId, required to remove the
	// item from an owned playlist.
	SetVideoID string
	// Year / Info are convenience splits of the subtitle tail.
	Year string
	Info string
	// Duration is the fixed-column duration text ("3:21"); may be empty.
	Duration string
	// TrackNumber is the `index` column text (album/playlist rows).
	TrackNumber string
	// Rank / RankChange come from musicCustomIndexColumnRenderer (charts).
	Rank       string
	RankIcon   string // ARROW_DROP_UP / ARROW_DROP_DOWN / ARROW_CHART_NEUTRAL …
	RankLabel  string // accessibility text, e.g. "Rank increased to 2"
	Thumbnails []Thumbnail
	Explicit   bool
	// Badges are inline badge icon types / texts ("NEW", "EXPLICIT", …).
	Badges []string
	Menu   []MenuItem
	// TopResult marks the musicCardShelfRenderer highlighted result.
	TopResult bool
	// RankInSection is the 1-based position inside its shelf (0 = unknown).
	RankInSection int
	// Raw is the complete original JSON node for this item.
	Raw json.RawMessage
}

// SearchResult is kept as an alias: it is the same unified record.
type SearchResult = Item

// ArtistNames returns display artist names.
func (it Item) ArtistNames() []string {
	out := make([]string, 0, len(it.Artists))
	for _, a := range it.Artists {
		out = append(out, a.Name)
	}
	return out
}

// ArtistIDs returns linked artist browse ids.
func (it Item) ArtistIDs() []string {
	out := []string{}
	for _, a := range it.Artists {
		if a.ID != "" {
			out = append(out, a.ID)
		}
	}
	return out
}

// AlbumName / AlbumID return the linked album ref fields ("" when absent).
func (it Item) AlbumName() string {
	if it.Album == nil {
		return ""
	}
	return it.Album.Name
}
func (it Item) AlbumID() string {
	if it.Album == nil {
		return ""
	}
	return it.Album.ID
}

// ChannelName returns the uploader channel name ("" for official videos).
func (it Item) ChannelName() string {
	if it.Channel == nil {
		return ""
	}
	return it.Channel.Name
}

// BestThumbnailURL returns the widest artwork URL ("" when none).
func (it Item) BestThumbnailURL() string { return BestThumbnail(it.Thumbnails).URL }

// AlbumIDFromMenu finds the album browse id in the overflow menu (some rows
// omit the album from the subtitle; the menu always has it).
func (it Item) AlbumIDFromMenu() string {
	for _, m := range it.Menu {
		if m.BrowseID != "" && m.PageType == "MUSIC_PAGE_TYPE_ALBUM" {
			return m.BrowseID
		}
	}
	for _, m := range it.Menu {
		if len(m.BrowseID) > 5 && m.BrowseID[:5] == "MPREb" {
			return m.BrowseID
		}
	}
	return ""
}

// CreditsBrowseID returns the "View song credits" browse id from the menu.
func (it Item) CreditsBrowseID() string {
	for _, m := range it.Menu {
		if m.Label == "View song credits" {
			return m.BrowseID
		}
	}
	return ""
}

// RadioPlaylistID returns the radio/mix playlist nested in the menu's
// watchPlaylist endpoint ("" when absent).
func (it Item) RadioPlaylistID() string {
	for _, m := range it.Menu {
		if m.WatchPlaylistID != "" {
			return m.WatchPlaylistID
		}
	}
	return ""
}

// ViewAll is a section's "More"/"Show all" navigation target.
type ViewAll struct {
	Title    string
	BrowseID string
	Params   string
	PageType string
}

// Chip is a filter chip (search scopes, home mood chips, watch-tab filters).
// The endpoint fields carry whatever params the server sent for that chip,
// so clients never hardcode filter params.
type Chip struct {
	Label    string
	Selected bool
	// SearchEndpoint (search chips).
	Query  string
	Params string
	// BrowseEndpoint (home/explore chips).
	BrowseID     string
	BrowseParams string
	PageType     string
	// WatchEndpoint chips on the Up Next panel.
	VideoID        string
	PlaylistID     string
	WatchParams    string
	TrackingParams string
}

// Section is one shelf/carousel/grid within a page.
type Section struct {
	Title    string
	Subtitle string
	// Renderer is the shelf renderer name, e.g. musicShelfRenderer.
	Renderer     string
	Items        []Item
	Continuation string
	// ContinuationItct is the click-tracking token continuations are sent
	// with on the search endpoint; "" for body-token continuations.
	ContinuationItct string
	ViewAll          *ViewAll
	// TopHero is the card-shelf chrome hero (search top results only).
	TopHero *Item
	// Description is set for musicDescriptionShelfRenderer sections
	// (lyrics, artist about, album description).
	Description     string
	DescriptionRuns []Run
	Raw             json.RawMessage
}

// Header is a page header (responsiveHeaderRenderer or musicHeaderRenderer).
type Header struct {
	Title           string
	TitleRuns       []Run
	Subtitle        string
	SubtitleRuns    []Run
	Description     string
	DescriptionRuns []Run
	// Strapline artists (linked runs of the subtitle line 2, when present).
	Artists   []Ref
	ChannelID string
	Year      string
	// Stats is the raw stats runs text, e.g. "2013 • 13 songs • 1 hour, 14 minutes".
	Stats string
	// TrackStatsCount / TrackStatsDuration split Stats (may be empty).
	TrackStatsCount    string
	TrackStatsDuration string
	Thumbnails         []Thumbnail
	Badges             []string
	Explicit           bool
	// Play / Shuffle / Radio watch contexts from the header buttons.
	PlayVideoID       string
	PlayPlaylistID    string
	PlayParams        string
	ShufflePlaylistID string
	ShuffleParams     string
	RadioPlaylistID   string
	RadioVideoID      string
	RadioParams       string
	Menu              []MenuItem
	// SubscriberCount / MonthlyAudience / ViewsText are raw run texts,
	// e.g. "6.65M subscribers", "648M monthly audience".
	SubscriberCount string
	MonthlyAudience string
	ViewsText       string
	// Editable marks owner-only headers (your playlist).
	Editable bool
	// Saved reports the save-to-library toggle state, when present.
	Saved bool
	// DurationText / ProgressPct / ProgressToken come from
	// musicPlaybackProgressRenderer (podcast episode headers):
	// total duration text, % played, and the position feedback token.
	DurationText  string
	ProgressPct   float64
	ProgressToken string
	// BrowseID / PageType of the page itself, when the header carries them.
	BrowseID string
	PageType string
	Raw      json.RawMessage
}

// Page is the generic parse of any browse/search response: header, chips,
// sections (in order), a flattened item list, and continuation state.
// Every browse endpoint returns this shape; typed helpers (AlbumPage etc.)
// are views over it.
type Page struct {
	Header   *Header
	Chips    []Chip
	Sections []Section
	// Continuation is the page-level (sectionList) token, when present.
	// Shelf-level tokens live on their Section. Continuations are position
	// hints, not snapshots: replaying one may reorder results (see README).
	Continuation     string
	ContinuationItct string
	// LoggedIn is responseContext-driven (serviceTrackingParams logged_in).
	LoggedIn bool
	// Raw is the complete response JSON.
	Raw json.RawMessage
	// Items flattens all section items in order.
	Items []Item
}

// AllItemsAlias is provided for call sites that read page.Items directly.

// SearchPage is a parsed search response.
type SearchPage struct {
	Page
	// Filters is the chip cloud (All + every scope). Page.Chips mirrors it.
	Filters []Chip
	// TopResult is the highlighted card-shelf result (unfiltered searches).
	TopResult *Item
	// QueryStyleContinuation reports that Continuation must be sent as a
	// URL query token (search endpoint), not in the request body.
	QueryStyleContinuation bool
	ContinuationItct       string
}

// ThumbnailForWidth returns the smallest thumbnail at least width px wide
// (the right pick for a slot of that CSS width at 1–2x DPR), or the widest
// available. Use BestThumbnailURL when you simply want the largest.
func (it Item) ThumbnailForWidth(width int) Thumbnail {
	return thumbnailForWidth(it.Thumbnails, width)
}

// ThumbnailForWidth is Header's counterpart of Item.ThumbnailForWidth.
func (h *Header) ThumbnailForWidth(width int) Thumbnail {
	if h == nil {
		return Thumbnail{}
	}
	return thumbnailForWidth(h.Thumbnails, width)
}

func thumbnailForWidth(thumbs []Thumbnail, target int) Thumbnail {
	if len(thumbs) == 0 {
		return Thumbnail{}
	}
	best := Thumbnail{}
	bestW := -1
	for _, t := range thumbs {
		if t.Width >= target && (bestW < 0 || t.Width < bestW) {
			best, bestW = t, t.Width
		}
	}
	if bestW >= 0 {
		return best
	}
	return BestThumbnail(thumbs)
}

// ThumbnailSizes returns "60×60, 226×226, …" for every quality available
// (handy for tooltips/debug UIs proving the full ladder was kept).
func ThumbnailSizes(thumbs []Thumbnail) string {
	s := ""
	for i, t := range thumbs {
		if i > 0 {
			s += ", "
		}
		s += fmt.Sprintf("%d×%d", t.Width, t.Height)
	}
	return s
}
