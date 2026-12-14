package parser

import "strings"

// EndpointKind discriminates the variants of the Rust `parser::Endpoint` enum.
type EndpointKind int

const (
	// EndpointBrowse is a `browseEndpoint` → an artist/album/playlist/channel page.
	EndpointBrowse EndpointKind = iota
	// EndpointWatch is a `watchEndpoint` → a song/video/episode.
	EndpointWatch
	// EndpointWatchPlaylist is a `watchPlaylistEndpoint` → a playlist (watch context).
	EndpointWatchPlaylist
	// EndpointSearch is a `searchEndpoint` → a search query (used by filter chips).
	EndpointSearch
)

func (k EndpointKind) String() string {
	switch k {
	case EndpointBrowse:
		return "browse"
	case EndpointWatch:
		return "watch"
	case EndpointWatchPlaylist:
		return "watchPlaylist"
	case EndpointSearch:
		return "search"
	default:
		return "unknown"
	}
}

// Endpoint is a navigation endpoint extracted from a node. Only the field
// matching Kind is populated.
type Endpoint struct {
	Kind EndpointKind

	// BrowseID is set for EndpointBrowse.
	BrowseID string
	// VideoID is set for EndpointWatch.
	VideoID string
	// PlaylistID is set for EndpointWatchPlaylist.
	PlaylistID string
	// Query is set for EndpointSearch.
	Query string
}

// Renderer finds the renderer of a node: the first key ending with "Renderer",
// in sorted key order. It returns the renderer name and its payload.
func Renderer(v any) (string, any, bool) {
	m, ok := Obj(v)
	if !ok {
		return "", nil, false
	}
	for _, k := range sortedKeys(m) {
		if strings.HasSuffix(k, "Renderer") {
			return k, m[k], true
		}
	}
	return "", nil, false
}

// EndpointOf extracts the navigation endpoint from a node
// (`navigationEndpoint`, `playNavigationEndpoint`, `defaultServiceEndpoint`, ...).
//
// Endpoint kinds are probed in the order browse, watch, watchPlaylist, search.
// If the matching key exists but its required id field is absent or not a
// string, the whole lookup fails — matching the `?` early-returns of the Rust
// original.
func EndpointOf(v any) (Endpoint, bool) {
	if _, ok := Obj(v); !ok {
		return Endpoint{}, false
	}

	if ep, ok := Get(v, "browseEndpoint"); ok {
		id, ok := StrAt(ep, "browseId")
		if !ok {
			return Endpoint{}, false
		}
		return Endpoint{Kind: EndpointBrowse, BrowseID: id}, true
	}
	if ep, ok := Get(v, "watchEndpoint"); ok {
		videoID, ok := StrAt(ep, "videoId")
		if !ok {
			return Endpoint{}, false
		}
		return Endpoint{Kind: EndpointWatch, VideoID: videoID}, true
	}
	if ep, ok := Get(v, "watchPlaylistEndpoint"); ok {
		playlistID, ok := StrAt(ep, "playlistId")
		if !ok {
			return Endpoint{}, false
		}
		return Endpoint{Kind: EndpointWatchPlaylist, PlaylistID: playlistID}, true
	}
	if ep, ok := Get(v, "searchEndpoint"); ok {
		query, ok := StrAt(ep, "query")
		if !ok {
			return Endpoint{}, false
		}
		return Endpoint{Kind: EndpointSearch, Query: query}, true
	}
	return Endpoint{}, false
}

// PageType reads `browseEndpointContextMusicConfig.pageType`, e.g.
// MUSIC_PAGE_TYPE_ALBUM.
func PageType(v any) (string, bool) {
	if _, ok := Obj(v); !ok {
		return "", false
	}
	ep, ok := Get(v, "browseEndpoint")
	if !ok {
		return "", false
	}
	return StrAt(ep, "/browseEndpointContextSupportedConfigs/browseEndpointContextMusicConfig/pageType")
}

// MusicVideoType reads
// `watchEndpointMusicSupportedConfigs.watchEndpointMusicConfig.musicVideoType`,
// e.g. MUSIC_VIDEO_TYPE_ATV, MUSIC_VIDEO_TYPE_OMV,
// MUSIC_VIDEO_TYPE_PODCAST_EPISODE.
func MusicVideoType(v any) (string, bool) {
	if _, ok := Obj(v); !ok {
		return "", false
	}
	ep, ok := Get(v, "watchEndpoint")
	if !ok {
		return "", false
	}
	return StrAt(ep, "/watchEndpointMusicSupportedConfigs/watchEndpointMusicConfig/musicVideoType")
}

// FindInList returns the payload of the child renderer whose name ends with
// suffix, found in the `<renderer>List` or container object at v.
func FindInList(v any, suffix string) (any, bool) {
	m, ok := Obj(v)
	if !ok {
		return nil, false
	}
	for _, k := range sortedKeys(m) {
		if strings.HasSuffix(k, "List") || strings.HasSuffix(k, "Items") {
			if found, ok := ChildRenderer(m[k], suffix); ok {
				return found, true
			}
		}
	}
	return nil, false
}

// ChildRenderer returns the payload of the first renderer in a list of renderer
// frames whose name ends with suffix.
func ChildRenderer(v any, suffix string) (any, bool) {
	arr, ok := Arr(v)
	if !ok {
		return nil, false
	}
	for _, item := range arr {
		name, payload, ok := Renderer(item)
		if !ok {
			continue
		}
		if strings.HasSuffix(name, suffix) {
			return payload, true
		}
	}
	return nil, false
}

// Field returns an object field by exact key name.
func Field(v any, key string) (any, bool) {
	return Get(v, key)
}

// IsYear reports whether text is a 4-digit ASCII year, matching the Rust
// `is_year` helper.
func IsYear(text string) bool {
	if len(text) != 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}
