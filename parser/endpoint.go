package parser

// EndpointInfo is a fully-decoded navigation endpoint. EndpointOf (parser.go)
// is the historical lenient probe; EndpointInfo extracts every field a page
// needs to be re-opened (params, page type, video type, watch context).
type EndpointInfo struct {
	Kind           EndpointKind
	BrowseID       string
	BrowseParams   string
	PageType       string
	VideoID        string
	PlaylistID     string // watchPlaylist id, or watch context playlistId
	WatchParams    string
	WatchIndex     int64
	HasWatchIndex  bool
	MusicVideoType string
	Query          string
	SearchParams   string
	// Itct is the click-tracking token attached to the endpoint, when present.
	Itct string
}

// EndpointInfoOf decodes the navigation endpoint carried by v (a node holding
// navigationEndpoint / playNavigationEndpoint / a run / a whole item).
// v may itself be the endpoint object (has browseEndpoint/watchEndpoint/...).
func EndpointInfoOf(v any) (EndpointInfo, bool) {
	// Unwrap one frame: if v has no endpoint keys, look at its
	// navigationEndpoint child.
	node := v
	// Unwrap renderer frames ({buttonRenderer: {...}}, {musicPlayButtonRenderer: {...}}).
	for i := 0; i < 3; i++ {
		if name, payload, ok := Renderer(node); ok && name != "" {
			if _, has := Get(payload, "navigationEndpoint"); has {
				node = payload
				break
			}
			if _, has := Get(payload, "browseEndpoint"); has {
				node = payload
				break
			}
			if _, has := Get(payload, "watchEndpoint"); has {
				node = payload
				break
			}
			if _, has := Get(payload, "watchPlaylistEndpoint"); has {
				node = payload
				break
			}
			if _, has := Get(payload, "playNavigationEndpoint"); has {
				node = payload
				break
			}
			break
		}
		break
	}
	if n, ok := Get(node, "playNavigationEndpoint"); ok {
		node = n
	}
	if _, ok := Get(node, "browseEndpoint"); !ok {
		if _, ok := Get(v, "watchEndpoint"); !ok {
			if _, ok := Get(v, "watchPlaylistEndpoint"); !ok {
				if _, ok := Get(v, "searchEndpoint"); !ok {
					if ne, ok := Get(v, "navigationEndpoint"); ok {
						node = ne
					}
				}
			}
		}
	}
	info := EndpointInfo{}
	if ep, ok := Get(node, "browseEndpoint"); ok {
		id, ok := StrAt(ep, "browseId")
		if !ok {
			return info, false
		}
		info.Kind = EndpointBrowse
		info.BrowseID = id
		info.BrowseParams, _ = StrAt(ep, "params")
		info.PageType, _ = StrAt(ep, "/browseEndpointContextSupportedConfigs/browseEndpointContextMusicConfig/pageType")
		info.Itct, _ = StrAt(node, "clickTrackingParams")
		return info, true
	}
	if ep, ok := Get(node, "watchEndpoint"); ok {
		vid, ok := StrAt(ep, "videoId")
		if !ok {
			return info, false
		}
		info.Kind = EndpointWatch
		info.VideoID = vid
		info.PlaylistID, _ = StrAt(ep, "playlistId")
		info.WatchParams, _ = StrAt(ep, "params")
		if idx, ok := IntAt(ep, "index"); ok {
			info.WatchIndex, info.HasWatchIndex = idx, true
		}
		info.MusicVideoType, _ = StrAt(ep, "/watchEndpointMusicSupportedConfigs/watchEndpointMusicConfig/musicVideoType")
		info.Itct, _ = StrAt(node, "clickTrackingParams")
		return info, true
	}
	if ep, ok := Get(node, "watchPlaylistEndpoint"); ok {
		info.Kind = EndpointWatchPlaylist
		info.PlaylistID, _ = StrAt(ep, "playlistId")
		info.VideoID, _ = StrAt(ep, "videoId")
		info.WatchParams, _ = StrAt(ep, "params")
		info.Itct, _ = StrAt(node, "clickTrackingParams")
		return info, info.PlaylistID != "" || info.VideoID != ""
	}
	if ep, ok := Get(node, "searchEndpoint"); ok {
		info.Kind = EndpointSearch
		info.Query, _ = StrAt(ep, "query")
		info.SearchParams, _ = StrAt(ep, "params")
		info.Itct, _ = StrAt(node, "clickTrackingParams")
		return info, true
	}
	return info, false
}

// ContinuationToken extracts a continuation token from a node, probing the
// shapes InnerTube uses: continuationItemRenderer.continuationEndpoint,
// nextContinuationData[].continuation, continuations[].continuation,
// and a bare {"continuation": "..."} object.
func ContinuationToken(v any) (string, bool) {
	if s, ok := StrAt(v, "/continuationItemRenderer/continuationEndpoint/token"); ok {
		return s, true
	}
	if s, ok := StrAt(v, "/continuationEndpoint/token"); ok {
		return s, true
	}
	for _, key := range []string{"nextContinuationData", "continuations"} {
		if arr, ok := ArrAt(v, key); ok {
			for _, e := range arr {
				if s, ok := StrAt(e, "continuation"); ok && s != "" {
					return s, true
				}
			}
		}
	}
	if s, ok := StrAt(v, "continuation"); ok && s != "" {
		return s, true
	}
	return "", false
}

// TrackingParams returns trackingParams carried by a renderer payload.
func TrackingParams(v any) string {
	s, _ := StrAt(v, "trackingParams")
	return s
}
