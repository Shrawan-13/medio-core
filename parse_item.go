package ytmusic

import (
	"encoding/json"
	"strings"

	"github.com/TeamShryne/medio-core/parser"
)

// categoryFromLabel classifies from a UI label (localized; fallback only).
func categoryFromLabel(label string) Category {
	switch label {
	case "Song":
		return CategorySong
	case "Video":
		return CategoryVideo
	case "Album", "Single", "EP":
		return CategoryAlbum
	case "Artist":
		return CategoryArtist
	case "Playlist":
		return CategoryPlaylist
	case "Episode":
		return CategoryEpisode
	case "Podcast":
		return CategoryPodcast
	case "Profile":
		return CategoryProfile
	default:
		return CategoryUnknown
	}
}

func categoryFromPageType(pt string) Category {
	switch pt {
	case "MUSIC_PAGE_TYPE_ALBUM":
		return CategoryAlbum
	case "MUSIC_PAGE_TYPE_ARTIST":
		return CategoryArtist
	case "MUSIC_PAGE_TYPE_PLAYLIST":
		return CategoryPlaylist
	case "MUSIC_PAGE_TYPE_USER_CHANNEL":
		return CategoryProfile
	case "MUSIC_PAGE_TYPE_PODCAST_SHOW_DETAIL_PAGE":
		return CategoryPodcast
	default:
		return CategoryUnknown
	}
}

func categoryFromVideoType(mvt string) Category {
	switch mvt {
	case "MUSIC_VIDEO_TYPE_ATV":
		return CategorySong
	case "MUSIC_VIDEO_TYPE_OMV":
		return CategoryVideo
	case "MUSIC_VIDEO_TYPE_PODCAST_EPISODE":
		return CategoryEpisode
	default:
		return CategoryUnknown
	}
}

// resolveCategory: structural endpoint info first, label word last.
func resolveCategory(info parser.EndpointInfo, hasInfo bool, subtitleNode any) Category {
	if hasInfo {
		if info.VideoID != "" || info.Kind == parser.EndpointWatch {
			if c := categoryFromVideoType(info.MusicVideoType); c != CategoryUnknown {
				return c
			}
			// Podcast episodes link with watchPlaylist sometimes; handled below.
		} else {
			if c := categoryFromPageType(info.PageType); c != CategoryUnknown {
				return c
			}
			if strings.HasPrefix(info.BrowseID, "MPREb_") || strings.HasPrefix(info.BrowseID, "MPRE") {
				return CategoryAlbum
			}
			if strings.HasPrefix(info.BrowseID, "MPSP") {
				return CategoryPodcast
			}
			if strings.HasPrefix(info.BrowseID, "VL") && info.PageType == "" {
				return CategoryPlaylist
			}
		}
	}
	if subtitleNode != nil {
		if items := parser.RunItems(subtitleNode); len(items) > 0 {
			return categoryFromLabel(strings.TrimSpace(items[0].Text))
		}
	}
	return CategoryUnknown
}

func rawOf(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

// decodeRuns converts a text node to []Run with endpoints decoded.
func decodeRuns(node any) []Run {
	items := parser.RunItems(node)
	out := make([]Run, 0, len(items))
	for _, ri := range items {
		r := Run{Text: ri.Text}
		if ri.HasNav {
			if ei, ok := parser.EndpointInfoOf(ri.Nav); ok {
				r.BrowseID = ei.BrowseID
				r.BrowseParams = ei.BrowseParams
				r.PageType = ei.PageType
				r.VideoID = ei.VideoID
				r.PlaylistID = ei.PlaylistID
				r.Params = ei.WatchParams
				if r.Params == "" {
					r.Params = ei.SearchParams
				}
			}
		}
		out = append(out, r)
	}
	return out
}

func textOf(node any) string {
	s, _ := parser.Text(node)
	return s
}

// subtitleParts is the decomposed subtitle (string fields, not pointers).
type subtitleParts struct {
	Artists  []Ref
	Album    *Ref
	Channel  *Ref
	Year     string
	Info     string
	Duration string
}

func isDurationText(text string) bool {
	// "4:57" / "1:02:03" / "12:34"
	if len(text) < 4 || len(text) > 9 || !strings.Contains(text, ":") {
		return false
	}
	for _, r := range text {
		if (r < '0' || r > '9') && r != ':' {
			return false
		}
	}
	return true
}

func parseSubtitle(node any) subtitleParts {
	var p subtitleParts
	items := parser.RunItems(node)
	if len(items) == 0 {
		return p
	}
	current := ""
	var currentNav any
	var hasCurrentNav bool
	flush := func() {
		classifySegment(&p, current, currentNav, hasCurrentNav)
		current, currentNav, hasCurrentNav = "", nil, false
	}
	for i, item := range items {
		text, nav, hasNav := item.Text, item.Nav, item.HasNav
		if i == 0 && isCategoryLabel(strings.TrimSpace(text)) {
			continue
		}
		if text == " • " || text == " •" || text == "• " || text == "•" {
			flush()
			continue
		}
		if !hasNav && isArtistSeparator(text) && currentEpIsArtist(currentNav, hasCurrentNav) {
			flush()
			continue
		}
		if current != "" {
			newID, hasNew := artistEndpointID(nav, hasNav)
			curID, hasCur := artistEndpointID(currentNav, hasCurrentNav)
			if hasNew && hasCur && newID != curID {
				flush()
			}
		}
		if current == "" {
			currentNav, hasCurrentNav = nav, hasNav
		}
		current += text
	}
	flush()
	return p
}

func artistEndpointID(nav any, hasNav bool) (string, bool) {
	if !hasNav {
		return "", false
	}
	ep, ok := parser.EndpointOf(nav)
	if !ok || ep.Kind != parser.EndpointBrowse || !strings.HasPrefix(ep.BrowseID, "UC") {
		return "", false
	}
	if pt, ok := parser.PageType(nav); ok && pt == "MUSIC_PAGE_TYPE_USER_CHANNEL" {
		return "", false
	}
	return ep.BrowseID, true
}

func currentEpIsArtist(nav any, hasNav bool) bool {
	_, ok := artistEndpointID(nav, hasNav)
	return ok
}

func isArtistSeparator(text string) bool {
	switch text {
	case ",", ", ", "&", " & ", " and ", " feat. ", " feat ", " ft. ", " ft ", " x ", " X ", " with ", "/":
		return true
	}
	return false
}

func isCategoryLabel(text string) bool {
	switch text {
	case "Song", "Video", "Album", "Artist", "Playlist", "Episode", "Podcast", "Profile", "Single", "EP", "Upload":
		return true
	}
	return false
}

func classifySegment(p *subtitleParts, segment string, nav any, hasNav bool) {
	text := strings.TrimSpace(segment)
	if text == "" {
		return
	}
	if hasNav {
		if ei, ok := parser.EndpointInfoOf(nav); ok && ei.Kind == parser.EndpointBrowse {
			id := ei.BrowseID
			if strings.HasPrefix(id, "UC") {
				if ei.PageType == "MUSIC_PAGE_TYPE_USER_CHANNEL" {
					p.Artists = append(p.Artists, Ref{Name: text})
					if p.Channel == nil {
						p.Channel = &Ref{Name: text, ID: id, PageType: ei.PageType, Params: ei.BrowseParams}
					}
					return
				}
				p.Artists = append(p.Artists, Ref{Name: text, ID: id, PageType: ei.PageType, Params: ei.BrowseParams})
				return
			}
			if ei.PageType == "MUSIC_PAGE_TYPE_ALBUM" || strings.HasPrefix(id, "MPREb_") {
				p.Album = &Ref{Name: text, ID: id, PageType: ei.PageType, Params: ei.BrowseParams}
			}
			return
		}
	}
	if parser.IsYear(text) {
		p.Year = text
	} else if isDurationText(text) && p.Duration == "" {
		p.Duration = text
	} else if p.Info == "" {
		// BEHAVIOURS note: only the first unlinked segment is kept as Info
		// (matches upstream mediyo-core). Linked runs are unaffected.
		p.Info = text
	}
}

// badgesOf extracts inline badge labels/icon types and explicitness.
func badgesOf(payload any) ([]string, bool) {
	arr, ok := parser.ArrAt(payload, "badges")
	if !ok {
		return nil, false
	}
	var out []string
	explicit := false
	for _, b := range arr {
		label := parser.StringAt(b, "/musicInlineBadgeRenderer/accessibilityData/accessibilityData/label")
		icon := parser.StringAt(b, "/musicInlineBadgeRenderer/icon/iconType")
		if strings.Contains(label, "Explicit") || icon == "MUSIC_EXPLICIT_BADGE" {
			explicit = true
		}
		if label != "" {
			out = append(out, label)
		} else if icon != "" {
			out = append(out, icon)
		}
	}
	return out, explicit
}

// parseMenu decodes a renderer payload's overflow menu (menuRenderer.items
// plus the newer `menu` / `actionMenu` shapes).
func parseMenu(payload any) []MenuItem {
	var items []MenuItem
	seen := map[string]bool{}
	add := func(list any) {
		arr, ok := parser.Arr(list)
		if !ok {
			return
		}
		for _, e := range arr {
			mi, ok := parseMenuEntry(e)
			if !ok {
				continue
			}
			key := mi.Label + "|" + mi.BrowseID + "|" + mi.VideoID + "|" + mi.PlaylistID
			if seen[key] && mi.Label != "" {
				continue
			}
			seen[key] = true
			items = append(items, mi)
		}
	}
	if m, ok := parser.Get(payload, "menu"); ok {
		add(parser.MustAt(m, "items"))
	}
	if m, ok := parser.Get(payload, "actionMenu"); ok {
		add(parser.MustAt(m, "items"))
	}
	return items
}

func parseMenuEntry(e any) (MenuItem, bool) {
	name, p, ok := parser.Renderer(e)
	if !ok {
		return MenuItem{}, false
	}
	mi := MenuItem{Kind: name, Raw: rawOf(e)}
	mi.TrackingParams = parser.TrackingParams(p)
	switch {
	case strings.Contains(name, "Toggle"):
		mi.Kind = "toggle"
		mi.Label = textOf(nodeAt(p, "text"))
		mi.IconType = parser.StringAt(p, "/icon/iconType")
		if st, ok := parser.StrAt(p, "/defaultServiceEndpoint/toggleServiceEndpoint/state"); ok {
			mi.ToggleState = st
		}
		// toggle target: defaultServiceEndpoint.extract... video/playlist id
		for _, path := range []string{
			"/defaultServiceEndpoint/likeEndpoint/target/videoId",
			"/defaultServiceEndpoint/likeEndpoint/target/playlistId",
		} {
			if s, ok := parser.StrAt(p, path); ok {
				if strings.HasSuffix(path, "videoId") {
					mi.VideoID = s
				} else {
					mi.PlaylistID = s
				}
			}
		}
	case strings.Contains(name, "Download"):
		mi.Kind = "download"
		mi.Label = textOf(nodeAt(p, "text"))
		mi.IconType = parser.StringAt(p, "/icon/iconType")
	case strings.Contains(name, "Navigation"):
		mi.Kind = "navigation"
		mi.Label = textOf(nodeAt(p, "title"))
		mi.RunText = mi.Label
		if ei, ok := parser.EndpointInfoOf(p); ok {
			mi.BrowseID, mi.BrowseParams, mi.PageType = ei.BrowseID, ei.BrowseParams, ei.PageType
			mi.VideoID, mi.PlaylistID, mi.Params = ei.VideoID, ei.PlaylistID, ei.WatchParams
		}
	default:
		mi.Kind = strings.TrimSuffix(strings.TrimPrefix(name, "music"), "Renderer")
		mi.Label = textOf(nodeAt(p, "text"))
		if mi.Label == "" {
			mi.Label = parser.StringAt(p, "/text/runs/0/text")
		}
		mi.RunText = mi.Label
		mi.IconType = parser.StringAt(p, "/icon/iconType")
	}
	// Service endpoint ids (common shapes).
	for _, path := range []string{
		"/defaultServiceEndpoint/likeEndpoint/target/videoId",
		"/defaultServiceEndpoint/likeEndpoint/target/playlistId",
	} {
		if s, ok := parser.StrAt(p, path); ok {
			if strings.HasSuffix(path, "videoId") && mi.VideoID == "" {
				mi.VideoID = s
			}
			if strings.HasSuffix(path, "playlistId") && mi.PlaylistID == "" {
				mi.PlaylistID = s
			}
		}
	}
	if ei, ok := serviceEndpointInfo(p); ok {
		if mi.BrowseID == "" {
			mi.BrowseID = ei.BrowseID
		}
		if mi.VideoID == "" {
			mi.VideoID = ei.VideoID
		}
		if mi.PlaylistID == "" {
			mi.PlaylistID = ei.PlaylistID
		}
		if ei.Kind == parser.EndpointWatchPlaylist {
			mi.WatchPlaylistID = ei.PlaylistID
			mi.WatchVideoID = ei.VideoID
			mi.WatchParams = ei.WatchParams
		}
		mi.BrowseParams = ei.BrowseParams
		mi.PageType = ei.PageType
	}
	if mi.Label == "" && mi.BrowseID == "" && mi.VideoID == "" && mi.PlaylistID == "" && mi.IconType == "" {
		// Keep unknown menu entries too (lossless), labelled by kind.
		mi.Label = mi.Kind
	}
	return mi, true
}

func nodeAt(v any, key string) any {
	n, _ := parser.Get(v, key)
	return n
}

// serviceEndpointInfo scans common service-endpoint locations in a menu entry.
func serviceEndpointInfo(p any) (parser.EndpointInfo, bool) {
	candidates := []string{
		"defaultServiceEndpoint",
		"serviceEndpoint",
		"navigationEndpoint",
		"onTap",
		"command",
	}
	for _, k := range candidates {
		if sub, ok := parser.Get(p, k); ok {
			if ei, ok := parser.EndpointInfoOf(sub); ok {
				return ei, true
			}
			// Nested commands (commandExecutorCommand.commands[]).
			if arr, ok := parser.ArrAt(sub, "/commandExecutorCommand/commands"); ok {
				for _, c := range arr {
					if ei, ok := parser.EndpointInfoOf(c); ok {
						return ei, true
					}
				}
			}
		}
	}
	// Direct browse/watch keys on the entry itself (navigation items).
	return parser.EndpointInfoOf(p)
}

// applyMenuExtras backfills album/credits/radio from the menu.
func applyMenuExtras(it *Item) {
	// Covered by Item helper methods; nothing to mutate here.
	_ = it
}

// parseResponsiveItem parses musicResponsiveListItemRenderer.
func parseResponsiveItem(frame any) (Item, bool) {
	_, payload, ok := parser.Renderer(frame)
	if !ok {
		return Item{}, false
	}
	flexCols, ok := parser.ArrAt(payload, "flexColumns")
	if !ok || len(flexCols) == 0 {
		return Item{}, false
	}
	colText := func(i int) (any, bool) {
		c, ok := parser.At(flexCols, i)
		if !ok {
			return nil, false
		}
		c, ok = parser.Get(c, "musicResponsiveListItemFlexColumnRenderer")
		if !ok {
			return nil, false
		}
		return parser.Get(c, "text")
	}
	it := Item{Raw: rawOf(frame)}
	if tn, ok := colText(0); ok {
		it.Title = textOf(tn)
		it.TitleRuns = decodeRuns(tn)
	}
	var subtitleNode any
	hasSubtitle := false
	if sn, ok := colText(1); ok {
		subtitleNode, hasSubtitle = sn, true
	}
	for i := range flexCols {
		if n, ok := colText(i); ok {
			it.Columns = append(it.Columns, decodeRuns(n))
		}
	}
	it.Thumbnails = toThumbs(parser.Thumbnails(payload))
	it.Badges, it.Explicit = badgesOf(payload)
	it.Menu = parseMenu(payload)
	// playlistItemData.playlistSetVideoId is the per-playlist entry id
	// (hex, e.g. "AC4AC3D983556BFA") required by remove/move mutations;
	// playlistItemData.videoId is just the video id.
	it.SetVideoID, _ = parser.StrAt(payload, "/playlistItemData/playlistSetVideoId")
	if it.SetVideoID == "" {
		it.SetVideoID, _ = parser.StrAt(payload, "/playlistItemData/setVideoId")
	}
	// Fixed column duration.
	if node, ok := parser.Ptr(payload, "/fixedColumns/0/musicResponsiveListItemFixedColumnRenderer/text"); ok {
		it.Duration = textOf(node)
	}
	// Index column (track number or chart rank).
	if node, ok := parser.Ptr(payload, "/index/runs"); ok {
		_ = node
		if s, ok := parser.StrAt(payload, "/index/runs/0/text"); ok {
			it.TrackNumber = s
		}
	}
	if ci, ok := parser.Get(payload, "customIndexColumn"); ok {
		if r, ok := parser.Get(ci, "musicCustomIndexColumnRenderer"); ok {
			it.Rank = textOf(nodeAt(r, "text"))
			it.RankIcon = parser.StringAt(r, "/icon/iconType")
			it.RankLabel = parser.StringAt(r, "/accessibilityData/accessibilityData/label")
			if it.TrackNumber == "" {
				it.TrackNumber = it.Rank
			}
		}
	}

	var info parser.EndpointInfo
	hasInfo := false
	var mvt string
	if ne, ok := parser.Get(payload, "navigationEndpoint"); ok {
		if ei, ok := parser.EndpointInfoOf(ne); ok {
			info, hasInfo = ei, true
			it.BrowseID, it.BrowseParams, it.PageType = ei.BrowseID, ei.BrowseParams, ei.PageType
			it.VideoID, it.PlaylistID, it.WatchParams = ei.VideoID, ei.PlaylistID, ei.WatchParams
			it.WatchIndex, it.HasWatchIndex = ei.WatchIndex, ei.HasWatchIndex
			it.MusicVideoType = ei.MusicVideoType
			mvt = ei.MusicVideoType
		}
	}
	if overlayEP, ok := parser.Ptr(payload, "/overlay/musicItemThumbnailOverlayRenderer/content/musicPlayButtonRenderer/playNavigationEndpoint"); ok {
		if ei, ok := parser.EndpointInfoOf(overlayEP); ok {
			if ei.VideoID != "" {
				it.VideoID = ei.VideoID
			}
			if ei.PlaylistID != "" && it.PlaylistID == "" {
				it.PlaylistID = ei.PlaylistID
			}
			if ei.WatchParams != "" && it.WatchParams == "" {
				it.WatchParams = ei.WatchParams
			}
			if ei.MusicVideoType != "" {
				it.MusicVideoType = ei.MusicVideoType
				mvt = ei.MusicVideoType
				hasInfo = true
				info = ei
			}
		}
	}
	if it.SetVideoID == "" {
		if vid, ok := parser.StrAt(payload, "/playlistItemData/videoId"); ok && vid != "" {
			// playlistItemData.videoId doubles as the playable id on rows
			// without an overlay endpoint.
			if it.VideoID == "" {
				it.VideoID = vid
			}
		}
	}
	_ = mvt
	it.Category = resolveCategory(info, hasInfo, subtitleNode)
	if hasSubtitle {
		it.SubtitleRuns = decodeRuns(subtitleNode)
		it.Subtitle = textOf(subtitleNode)
		parts := parseSubtitle(subtitleNode)
		it.Artists, it.Album, it.Channel = parts.Artists, parts.Album, parts.Channel
		it.Year, it.Info = parts.Year, parts.Info
		if it.Duration == "" {
			it.Duration = parts.Duration
		}
	}
	return it, true
}

// parseTwoRowItem parses musicTwoRowItemRenderer (cards/carousels).
func parseTwoRowItem(frame any) (Item, bool) {
	_, payload, ok := parser.Renderer(frame)
	if !ok {
		return Item{}, false
	}
	it := Item{Raw: rawOf(frame)}
	it.Title = parser.TextAt(payload, "title")
	if tn, ok := parser.Get(payload, "title"); ok {
		it.TitleRuns = decodeRuns(tn)
	}
	subtitleNode, hasSubtitle := parser.Get(payload, "subtitle")
	it.Thumbnails = toThumbs(parser.ThumbnailsTwoRow(payload))
	it.Badges, it.Explicit = badgesOf(payload)
	it.Menu = parseMenu(payload)

	var info parser.EndpointInfo
	hasInfo := false
	if ne, ok := parser.Get(payload, "navigationEndpoint"); ok {
		if ei, ok := parser.EndpointInfoOf(ne); ok {
			info, hasInfo = ei, true
			it.BrowseID, it.BrowseParams, it.PageType = ei.BrowseID, ei.BrowseParams, ei.PageType
			it.VideoID = ei.VideoID
			it.PlaylistID = ei.PlaylistID
			it.WatchParams = ei.WatchParams
			it.MusicVideoType = ei.MusicVideoType
			// Rust parity: watchPlaylist on two-row rows is the browse id.
			if ei.Kind == parser.EndpointWatchPlaylist && it.BrowseID == "" {
				it.BrowseID = ei.PlaylistID
			}
		}
	}
	it.Category = resolveCategory(info, hasInfo, subtitleNode)
	if hasSubtitle {
		it.SubtitleRuns = decodeRuns(subtitleNode)
		it.Subtitle = textOf(subtitleNode)
		it.Columns = [][]Run{it.SubtitleRuns}
		parts := parseSubtitle(subtitleNode)
		it.Artists, it.Album, it.Channel = parts.Artists, parts.Album, parts.Channel
		it.Year, it.Info = parts.Year, parts.Info
		if it.Duration == "" {
			it.Duration = parts.Duration
		}
	}
	return it, true
}

// parseMultiRowItem parses musicMultiRowListItemRenderer (podcast rows).
func parseMultiRowItem(frame any) (Item, bool) {
	_, payload, ok := parser.Renderer(frame)
	if !ok {
		return Item{}, false
	}
	it := Item{Raw: rawOf(frame), Category: CategoryEpisode}
	it.Title = parser.TextAt(payload, "title")
	it.Thumbnails = toThumbs(parser.Thumbnails(payload))
	it.Badges, it.Explicit = badgesOf(payload)
	it.Menu = parseMenu(payload)
	it.BrowseID, _ = parser.StrAt(payload, "/title/runs/0/navigationEndpoint/browseEndpoint/browseId")
	it.BrowseParams, _ = parser.StrAt(payload, "/title/runs/0/navigationEndpoint/browseEndpoint/params")
	it.VideoID, _ = parser.StrAt(payload, "/onTap/watchEndpoint/videoId")
	if it.VideoID == "" {
		it.VideoID, _ = parser.StrAt(payload, "/overlay/musicItemThumbnailOverlayRenderer/content/musicPlayButtonRenderer/playNavigationEndpoint/watchEndpoint/videoId")
	}
	it.PlaylistID, _ = parser.StrAt(payload, "/onTap/watchEndpoint/playlistId")
	if node, ok := parser.Get(payload, "subtitle"); ok {
		it.Subtitle = textOf(node)
		it.SubtitleRuns = decodeRuns(node)
		it.Info = it.Subtitle
	}
	if node, ok := parser.Get(payload, "secondTitle"); ok {
		name := textOf(node)
		ref := &Ref{Name: name}
		if id, ok := parser.StrAt(payload, "/secondTitle/runs/0/navigationEndpoint/browseEndpoint/browseId"); ok {
			ref.ID = id
		}
		it.Album = ref
	}
	// Duration lives in the menu/fixed area on some shapes; keep subtitle tail.
	return it, true
}

// parseAnyItem dispatches on the item renderer family.
func parseAnyItem(frame any) (Item, bool) {
	name, _, ok := parser.Renderer(frame)
	if !ok {
		return Item{}, false
	}
	switch name {
	case "musicResponsiveListItemRenderer":
		return parseResponsiveItem(frame)
	case "musicTwoRowItemRenderer":
		return parseTwoRowItem(frame)
	case "musicMultiRowListItemRenderer":
		return parseMultiRowItem(frame)
	case "musicNavigationButtonRenderer":
		return parseNavButtonItem(frame)
	case "lockupViewModel":
		return parseLockupItem(frame)
	default:
		return Item{}, false
	}
}

// parseLockupItem handles the newer lockupViewModel rows best-effort
// (title/subtitle content strings + contentId). Unknown future renderers
// remain available verbatim via Section.Raw.
func parseLockupItem(frame any) (Item, bool) {
	_, p, ok := parser.Renderer(frame)
	if !ok {
		return Item{}, false
	}
	it := Item{Raw: rawOf(frame)}
	it.Title = parser.StringAt(p, "/metadata/title/content")
	it.Subtitle = parser.StringAt(p, "/metadata/subtitle/content")
	it.BrowseID, _ = parser.StrAt(p, "contentId")
	ct, _ := parser.StrAt(p, "contentType")
	it.MusicVideoType = ct
	switch {
	case strings.HasPrefix(it.BrowseID, "MPRE"):
		it.Category = CategoryAlbum
	case ct != "":
		it.Category = categoryFromVideoType(ct)
	}
	if arr, ok := parser.ArrAt(p, "/image/decoratedAvatarViewModel/avatar/avatarViewModel/image/sources"); ok {
		for _, s := range arr {
			it.Thumbnails = append(it.Thumbnails, Thumbnail{
				URL:    parser.StringAt(s, "url"),
				Width:  int(parser.Must64At(s, "width")),
				Height: int(parser.Must64At(s, "height")),
			})
		}
	}
	return it, it.Title != "" || it.BrowseID != ""
}

// parseNavButtonItem parses musicNavigationButtonRenderer tiles (mood /
// genre tiles, explore quick-nav). The clickCommand browse endpoint is
// the page this tile opens.
func parseNavButtonItem(frame any) (Item, bool) {
	_, p, ok := parser.Renderer(frame)
	if !ok {
		return Item{}, false
	}
	it := Item{Raw: rawOf(frame), Category: CategoryUnknown}
	it.Title = parser.TextAt(p, "buttonText")
	if tn, ok := parser.Get(p, "buttonText"); ok {
		it.TitleRuns = decodeRuns(tn)
	}
	if cc, ok := parser.Get(p, "clickCommand"); ok {
		if ei, ok := parser.EndpointInfoOf(cc); ok {
			it.BrowseID, it.BrowseParams, it.PageType = ei.BrowseID, ei.BrowseParams, ei.PageType
		}
	}
	it.Category = resolveCategory(parser.EndpointInfo{BrowseID: it.BrowseID, PageType: it.PageType}, it.BrowseID != "", nil)
	return it, it.Title != "" || it.BrowseID != ""
}
