package ytmusic

import (
	"context"
	"strings"

	"github.com/TeamShryne/medio-core/parser"
)

// NextOptions tunes a Watch call (all optional).
type NextOptions struct {
	// PlaylistID is the queue context (RD… radio, VL… playlist, OLAK…).
	PlaylistID string
	// Params is the watch params (default "wAEB", the song default).
	Params string
	// Index is the 0-based position in PlaylistID (-1 = unset).
	Index int64
	// TunerSettingValue: "AUTOMIX_SETTING_NORMAL" (default) / "AUTOMIX_SETTING_OFF".
	TunerSettingValue string
	// Autoplay when true and PlaylistID set with Index, mirrors the web
	// client's autoplay request shape.
	Autoplay bool
}

// QueueItem is one playlistPanelVideoRenderer entry in a watch queue.
type QueueItem struct {
	VideoID            string
	PlaylistSetVideoID string
	Title              string
	Artists            []Ref
	Album              string
	AlbumID            string
	Duration           string
	Selected           bool
	Index              int64
	HasIndex           bool
	Thumbnails         []Thumbnail
	Explicit           bool
	// WatchEndpoint fields for re-queueing this entry.
	WatchPlaylistID string
	WatchParams     string
	Raw             []byte
}

// BestThumbnailURL returns the widest artwork URL.
func (q QueueItem) BestThumbnailURL() string { return BestThumbnail(q.Thumbnails).URL }

// WatchPage is a parsed `next` response: current song, the full queue
// (Up Next panel), and the tab browse ids for Lyrics/Related plus the
// comments continuation. Playback itself is out of scope.
type WatchPage struct {
	VideoID            string
	PlaylistID         string
	PlaylistSetVideoID string
	Title              string
	Artists            []Ref
	Album              string
	Duration           string
	Thumbnails         []Thumbnail
	Queue              []QueueItem
	Current            *QueueItem
	// QueueContinuation extends the queue (NextContinuation).
	QueueContinuation string
	IsInfinite        bool
	// LyricsBrowseID / RelatedBrowseID open the player tabs.
	LyricsBrowseID  string
	RelatedBrowseID string
	// CommentsContinuation opens the comments tab (Top sort). Use
	// CommentsSort filters from the first comments page for other sorts.
	CommentsContinuation string
	// Autoplay is the automix ("play similar") setting echoed by the queue.
	Autoplay bool
	// TunerSettingValue as requested/echoed ("AUTOMIX_SETTING_NORMAL"…).
	TunerSettingValue string
	Raw               []byte
	LoggedIn          bool
}

// Next fetches the watch queue for a video (song/episode/video), optionally
// inside a playlist context. This is metadata only: no stream is resolved.
func (c *Client) Next(ctx context.Context, videoID string, opts NextOptions) (*WatchPage, error) {
	if strings.TrimSpace(videoID) == "" {
		return nil, InvalidArg("empty videoId")
	}
	body := map[string]any{
		"videoId":                       videoID,
		"enablePersistentPlaylistPanel": true,
	}
	params := opts.Params
	if params == "" {
		params = "wAEB"
	}
	body["params"] = params
	tuner := opts.TunerSettingValue
	if tuner == "" {
		tuner = "AUTOMIX_SETTING_NORMAL"
	}
	body["tunerSettingValue"] = tuner
	if opts.PlaylistID != "" {
		body["playlistId"] = opts.PlaylistID
	}
	if opts.Index >= 0 && opts.PlaylistID != "" {
		body["index"] = opts.Index
	}
	tok, err := c.do(ctx, "next", body, requestOptions{})
	if err != nil {
		return nil, err
	}
	w, err := ParseWatch(tok.JSON, tok.Raw)
	if err != nil {
		return nil, err
	}
	w.TunerSettingValue = tuner
	return w, nil
}

// NextContinuation extends a queue / loads a player tab continuation.
// Body-style token (next endpoint). NOTE: comments continuations are
// fetched with this too, then parsed with ParseCommentsPage.
func (c *Client) NextContinuation(ctx context.Context, token string) (*WatchPage, error) {
	if token == "" {
		return nil, InvalidArg("empty next continuation token")
	}
	tok, err := c.do(ctx, "next", map[string]any{"continuation": token}, requestOptions{})
	if err != nil {
		return nil, err
	}
	// Queue continuations parse as watch pages (panel at top level);
	// comment continuations are handled by CommentsContinuation below.
	if w, err := ParseWatch(tok.JSON, tok.Raw); err == nil && len(w.Queue) > 0 {
		return w, nil
	}
	return ParseWatch(tok.JSON, tok.Raw)
}

const queuePanelPath = "/contents/singleColumnMusicWatchNextResultsRenderer/tabbedRenderer/watchNextTabbedResultsRenderer/tabs/0/tabRenderer/content/musicQueueRenderer/content/playlistPanelRenderer"
const queueContPanelPath = "/continuationContents/playlistPanelContinuation"

// ParseWatch parses a `next` response (initial or continuation).
func ParseWatch(resp any, raw []byte) (*WatchPage, error) {
	w := &WatchPage{Raw: append([]byte(nil), raw...), LoggedIn: loggedInFromResponse(resp)}
	panel, ok := parser.Ptr(resp, queuePanelPath)
	if !ok {
		panel, ok = parser.Ptr(resp, queueContPanelPath)
	}
	if !ok {
		return nil, MissingField("queue panel")
	}
	w.PlaylistID = parser.StringAt(panel, "playlistId")
	if b, ok := parser.BoolAt(panel, "isInfinite"); ok {
		w.IsInfinite = b
	}
	if tok, ok := panelContinuation(panel); ok {
		w.QueueContinuation = tok
	}
	if contents, ok := parser.ArrAt(panel, "contents"); ok {
		for _, frame := range contents {
			name, p, ok := parser.Renderer(frame)
			if !ok || name != "playlistPanelVideoRenderer" {
				continue
			}
			it := parseQueueItem(p, frame)
			w.Queue = append(w.Queue, it)
			if it.Selected && w.Current == nil {
				cp := it
				w.Current = &cp
			}
		}
	}
	if w.Current == nil && len(w.Queue) > 0 {
		cp := w.Queue[0]
		w.Current = &cp
	}
	if w.Current != nil {
		w.VideoID = w.Current.VideoID
		w.PlaylistSetVideoID = w.Current.PlaylistSetVideoID
		w.Title = w.Current.Title
		w.Artists = w.Current.Artists
		w.Album = w.Current.Album
		w.Duration = w.Current.Duration
		w.Thumbnails = w.Current.Thumbnails
	}
	// Media-session fallbacks (album/artist when the panel row omits them).
	if w.Album == "" {
		if a, ok := parser.Ptr(resp, "/playerOverlays/playerOverlayRenderer/browserMediaSession/browserMediaSessionRenderer/album"); ok {
			if s, ok := parser.Text(a); ok && strings.TrimSpace(s) != "" {
				w.Album = strings.TrimSpace(s)
			}
		}
	}
	w.LyricsBrowseID, w.RelatedBrowseID = watchTabBrowseIDs(resp)
	w.CommentsContinuation = commentsToken(resp)
	return w, nil
}

func panelContinuation(panel any) (string, bool) {
	if arr, ok := parser.ArrAt(panel, "continuations"); ok {
		for _, e := range arr {
			if tok, ok := parser.ContinuationToken(e); ok {
				return tok, true
			}
			// nextRadioContinuationData shape (automix extension).
			if s, ok := parser.StrAt(e, "/nextRadioContinuationData/continuation"); ok {
				return s, true
			}
		}
	}
	return "", false
}

func parseQueueItem(p, frame any) QueueItem {
	it := QueueItem{Raw: rawOf(frame)}
	it.VideoID, _ = parser.StrAt(p, "videoId")
	if it.VideoID == "" {
		it.VideoID, _ = parser.StrAt(p, "/navigationEndpoint/watchEndpoint/videoId")
	}
	it.WatchPlaylistID, _ = parser.StrAt(p, "/navigationEndpoint/watchEndpoint/playlistId")
	it.WatchParams, _ = parser.StrAt(p, "/navigationEndpoint/watchEndpoint/params")
	it.PlaylistSetVideoID, _ = parser.StrAt(p, "playlistSetVideoId")
	it.Title = parser.TextAt(p, "title")
	if byline, ok := parser.Get(p, "longBylineText"); ok {
		parts := QueueByline(byline)
		it.Artists = parts.Artists
		if parts.Album != nil {
			it.Album = parts.Album.Name
			it.AlbumID = parts.Album.ID
		}
	}
	// Panel rows carry duration in lengthText (a runs node).
	if lt, ok := parser.Get(p, "lengthText"); ok {
		it.Duration = textOf(lt)
	}
	if it.Duration == "" {
		if d, ok := parser.Ptr(p, "/fixedColumns/0/musicResponsiveListItemFixedColumnRenderer/text"); ok {
			it.Duration = textOf(d)
		}
	}
	if idx, ok := parser.IntAt(p, "index"); ok {
		it.Index, it.HasIndex = idx, true
	}
	it.Selected, _ = parser.BoolAt(p, "selected")
	it.Thumbnails = toThumbs(parser.Thumbnails(p))
	_, it.Explicit = badgesOf(p)
	return it
}

// QueueByline splits a playlist-panel longBylineText: linked UC runs are
// artists; the album-linked run is the album. (Panel rows without links
// legitimately yield no artists — fall back to Album/title in UI.)
func QueueByline(node any) subtitleParts {
	var parts subtitleParts
	for _, ri := range parser.RunItems(node) {
		if !ri.HasNav {
			continue
		}
		ei, ok := parser.EndpointInfoOf(ri.Nav)
		if !ok || ei.Kind != parser.EndpointBrowse {
			continue
		}
		name := strings.TrimSpace(ri.Text)
		if name == "" || name == "•" {
			continue
		}
		switch {
		case ei.PageType == "MUSIC_PAGE_TYPE_ALBUM" || strings.HasPrefix(ei.BrowseID, "MPREb_"):
			ref := Ref{Name: name, ID: ei.BrowseID, PageType: ei.PageType, Params: ei.BrowseParams}
			parts.Album = &ref
		case strings.HasPrefix(ei.BrowseID, "UC"):
			if ei.PageType == "MUSIC_PAGE_TYPE_USER_CHANNEL" {
				// Display artist is the uploader name (no artist id);
				// keep the channel ref for "open channel" (upstream parity).
				parts.Artists = append(parts.Artists, Ref{Name: name})
				ref := Ref{Name: name, ID: ei.BrowseID, PageType: ei.PageType, Params: ei.BrowseParams}
				parts.Channel = &ref
			} else {
				parts.Artists = append(parts.Artists, Ref{Name: name, ID: ei.BrowseID, PageType: ei.PageType, Params: ei.BrowseParams})
			}
		}
	}
	return parts
}

// watchTabBrowseIDs extracts the Lyrics and Related tab browse ids.
func watchTabBrowseIDs(resp any) (lyricsID, relatedID string) {
	tabs, ok := parser.ArrAt(resp, "/contents/singleColumnMusicWatchNextResultsRenderer/tabbedRenderer/watchNextTabbedResultsRenderer/tabs")
	if !ok {
		return "", ""
	}
	for _, t := range tabs {
		tr, ok := parser.Get(t, "tabRenderer")
		if !ok {
			continue
		}
		title, _ := parser.StrAt(tr, "title")
		pt := parser.StringAt(tr, "/content/sectionListRenderer/contents/0/musicDescriptionShelfRenderer/header/runs/0/navigationEndpoint/browseEndpoint/browseEndpointContextSupportedConfigs/browseEndpointContextMusicConfig/pageType")
		_ = pt
		// Tabs carry their browse endpoint either as the tab endpoint or on
		// the first content header run.
		var bid string
		if ei, ok := parser.EndpointInfoOf(tr); ok && ei.BrowseID != "" {
			bid = ei.BrowseID
		}
		if bid == "" {
			// Walk for a *LYt_ / *Rt_ browse id under this tab.
			bid = findTabBrowseID(tr, title)
		}
		switch title {
		case "Lyrics":
			lyricsID = bid
		case "Related":
			relatedID = bid
		}
	}
	return lyricsID, relatedID
}

func findTabBrowseID(tab any, title string) string {
	want := "LYt_"
	if title == "Related" {
		want = "Rt_"
	}
	found := ""
	var walk func(v any)
	walk = func(v any) {
		if found != "" {
			return
		}
		switch node := v.(type) {
		case map[string]any:
			for k, x := range node {
				if k == "browseId" {
					if s, ok := x.(string); ok && strings.Contains(s, want) {
						found = s
						return
					}
				}
				walk(x)
			}
		case []any:
			for _, x := range node {
				walk(x)
			}
		}
	}
	walk(tab)
	return found
}

// commentsToken extracts the Comments tab reload continuation.
func commentsToken(resp any) string {
	tabs, ok := parser.ArrAt(resp, "/contents/singleColumnMusicWatchNextResultsRenderer/tabbedRenderer/watchNextTabbedResultsRenderer/tabs")
	if !ok {
		return ""
	}
	for _, t := range tabs {
		tr, ok := parser.Get(t, "tabRenderer")
		if !ok {
			continue
		}
		title, _ := parser.StrAt(tr, "title")
		if title != "Comments" {
			continue
		}
		if tok, ok := parser.StrAt(tr, "/content/sectionListRenderer/continuations/0/reloadContinuationData/continuation"); ok {
			return tok
		}
		if arr, ok := parser.ArrAt(tr, "/content/sectionListRenderer/continuations"); ok {
			for _, e := range arr {
				if tok, ok := parser.ContinuationToken(e); ok {
					return tok
				}
			}
		}
	}
	return ""
}

// Song returns the watch page's current track as an Item-shaped record.
func (w *WatchPage) Song() Item {
	it := Item{
		VideoID: w.VideoID, PlaylistID: w.PlaylistID, Title: w.Title,
		Artists: w.Artists, Duration: w.Duration, Thumbnails: w.Thumbnails,
	}
	if w.Current != nil {
		it.SetVideoID = w.Current.PlaylistSetVideoID
		it.WatchIndex, it.HasWatchIndex = w.Current.Index, w.Current.HasIndex
		it.Explicit = w.Current.Explicit
	}
	if w.Album != "" {
		id := ""
		if w.Current != nil {
			id = w.Current.AlbumID
		}
		it.Album = &Ref{Name: w.Album, ID: id}
	}
	if w.VideoID != "" {
		it.Category = CategorySong
	}
	return it
}
