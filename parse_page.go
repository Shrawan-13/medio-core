package ytmusic

import (
	"strings"

	"github.com/TeamShryne/medio-core/parser"
)

// loggedInFromResponse reads responseContext GFEEDBACK logged_in.
func loggedInFromResponse(resp any) bool {
	arr, ok := parser.ArrAt(resp, "/responseContext/serviceTrackingParams")
	if !ok {
		return false
	}
	for _, e := range arr {
		svc, _ := parser.StrAt(e, "service")
		if svc != "GFEEDBACK" {
			continue
		}
		params, _ := parser.Arr(parser.MustAt(e, "params"))
		for _, p := range params {
			k, _ := parser.Get(p, "key")
			v, _ := parser.Get(p, "value")
			if k == "logged_in" {
				return v == "1"
			}
		}
	}
	return false
}

// sectionListsOf returns every sectionListRenderer payload in a browse
// response, in display order (primary tabs first, then secondary/related).
func sectionListsOf(resp any) []any {
	var out []any
	contents, _ := parser.Get(resp, "contents")
	add := func(sl any) {
		if sl != nil {
			out = append(out, sl)
		}
	}
	tabContent := func(tab any) {
		// tabRenderer.content.sectionListRenderer (or tab.content...)
		if c, ok := parser.Ptr(tab, "/tabRenderer/content/sectionListRenderer"); ok {
			add(c)
		} else if c, ok := parser.Ptr(tab, "/tabRenderer/content"); ok {
			if _, sl, ok2 := parser.Renderer(c); ok2 {
				add(sl)
			}
		}
	}
	if tabs, ok := parser.ArrAt(contents, "/singleColumnBrowseResultsRenderer/tabs"); ok {
		for _, t := range tabs {
			tabContent(t)
		}
	}
	if tabs, ok := parser.ArrAt(contents, "/tabbedSearchResultsRenderer/tabs"); ok {
		for _, t := range tabs {
			tabContent(t)
		}
	}
	if tabs, ok := parser.ArrAt(contents, "/twoColumnBrowseResultsRenderer/tabs"); ok {
		for _, t := range tabs {
			tabContent(t)
		}
	}
	if sl, ok := parser.Ptr(contents, "/twoColumnBrowseResultsRenderer/secondaryContents/sectionListRenderer"); ok {
		add(sl)
	}
	if sl, ok := parser.Get(contents, "sectionListRenderer"); ok {
		add(sl)
	}
	// Continuation responses: continuationContents.<*Continuation>
	if cc, ok := parser.Get(resp, "continuationContents"); ok {
		if m, ok := parser.Obj(cc); ok {
			for _, k := range sortedKeysOf(m) {
				v := m[k]
				if sl, ok := parser.Get(v, "sectionListRenderer"); ok {
					add(sl)
				} else {
					// musicShelfContinuation etc. act as a section list:
					// synthesise one node the walker understands.
					out = append(out, map[string]any{"contents": contContentsOf(v), "continuations": parser.MustAt(v, "continuations")})
				}
			}
		}
	}
	return out
}

func contContentsOf(v any) any {
	if c, ok := parser.Get(v, "contents"); ok {
		return c
	}
	if c, ok := parser.Get(v, "items"); ok {
		return c
	}
	return []any{}
}

func sortedKeysOf(m map[string]any) []string {
	// parser keeps keys sorted internally for Renderer(); here any order is
	// fine because continuationContents holds exactly one key. Sort anyway
	// for determinism.
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

// parseChips decodes a chipCloudRenderer node (search + home + watch chips).
func parseChips(cloud any) []Chip {
	chips, ok := parser.ArrAt(cloud, "chips")
	if !ok {
		return nil
	}
	var out []Chip
	for _, chip := range chips {
		p, ok := parser.Get(chip, "chipCloudChipRenderer")
		if !ok {
			continue
		}
		label := parser.StringAt(p, "/text/runs/0/text")
		if strings.TrimSpace(label) == "" {
			// Filtered searches echo a leading param-less "clear" chip with
			// an empty label; it carries no scope — drop it.
			continue
		}
		c := Chip{Label: label}
		if b, ok := parser.BoolAt(p, "isSelected"); ok {
			c.Selected = b
		}
		c.TrackingParams = parser.TrackingParams(p)
		if ne, ok := parser.Get(p, "navigationEndpoint"); ok {
			if ei, ok := parser.EndpointInfoOf(ne); ok {
				c.Query, c.Params = ei.Query, ei.SearchParams
				c.BrowseID, c.BrowseParams, c.PageType = ei.BrowseID, ei.BrowseParams, ei.PageType
				c.VideoID, c.PlaylistID, c.WatchParams = ei.VideoID, ei.PlaylistID, ei.WatchParams
			}
		}
		out = append(out, c)
	}
	return out
}

func chipsOf(resp any, sectionLists []any) []Chip {
	// Search/home/watch: sectionListRenderer.header.chipCloudRenderer.
	for _, sl := range sectionLists {
		if h, ok := parser.Get(sl, "header"); ok {
			if cc, ok := parser.Get(h, "chipCloudRenderer"); ok {
				if chips := parseChips(cc); len(chips) > 0 {
					return chips
				}
			}
		}
	}
	// Continuation responses carry the chip cloud in `header`.
	if h, ok := parser.Get(resp, "header"); ok {
		if cc, ok := parser.Get(h, "chipCloudRenderer"); ok {
			return parseChips(cc)
		}
		// Nested: header.musicHeaderRenderer.header.chipCloudRenderer
		if cc, ok := parser.Ptr(h, "/musicHeaderRenderer/header/chipCloudRenderer"); ok {
			return parseChips(cc)
		}
	}
	return nil
}

// shelfContinuation extracts a shelf-level continuation token.
func shelfContinuation(payload any) string {
	for _, path := range []string{
		"/continuations/0/nextContinuationData/continuation",
		"/continuations/0/reloadContinuationData/continuation",
		"/continuations/0/nextRadioContinuationData/continuation",
		"/continuations/0/continuation",
	} {
		if s, ok := parser.StrAt(payload, path); ok && s != "" {
			return s
		}
	}
	return ""
}

// shelfItctOf extracts clickTrackingParams paired with a shelf continuation.
func shelfItctOf(payload any) string {
	if arr, ok := parser.ArrAt(payload, "continuations"); ok {
		for _, e := range arr {
			for _, k := range []string{"nextContinuationData", "reloadContinuationData", "nextRadioContinuationData", "continuation"} {
				if sub, ok := parser.Get(e, k); ok {
					if s, ok := parser.StrAt(sub, "clickTrackingParams"); ok && s != "" {
						return s
					}
				}
			}
		}
	}
	if arr, ok := parser.ArrAt(payload, "contents"); ok {
		for _, f := range arr {
			if s, ok := parser.StrAt(f, "/continuationItemRenderer/continuationEndpoint/clickTrackingParams"); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func itemsOfSection(payload any) ([]Item, string) {
	var items []Item
	cont := ""
	contents, _ := parser.Get(payload, "contents")
	if contents == nil {
		contents = parser.MustAt(payload, "items")
	}
	arr, _ := parser.Arr(contents)
	for _, frame := range arr {
		name, _, ok := parser.Renderer(frame)
		if !ok {
			continue
		}
		if name == "continuationItemRenderer" {
			if tok, ok := parser.StrAt(frame, "/continuationItemRenderer/continuationEndpoint/continuationCommand/token"); ok {
				cont = tok
			} else if tok, ok := parser.ContinuationToken(frame); ok {
				cont = tok
			}
			continue
		}
		if it, ok := parseAnyItem(frame); ok {
			it.RankInSection = len(items) + 1
			items = append(items, it)
		}
	}
	if cont == "" {
		cont = shelfContinuation(payload)
	}
	return items, cont
}

// viewAllOf extracts a section ViewAll from common locations.
func viewAllOf(payload any) *ViewAll {
	candidates := []any{}
	if v, ok := parser.Get(payload, "bottomEndpoint"); ok {
		candidates = append(candidates, v)
	}
	if hdr, ok := parser.Get(payload, "header"); ok {
		// carousel basic header: navigationEndpoint / moreContentButton
		for _, key := range []string{"navigationEndpoint", "moreContentButton"} {
			if v, ok := parser.Get(hdr, key); ok {
				candidates = append(candidates, v)
			}
			if basic, ok := parser.Get(hdr, "musicCarouselShelfBasicHeaderRenderer"); ok {
				if v, ok := parser.Get(basic, key); ok {
					candidates = append(candidates, v)
				}
				// Title runs carry the ViewAll endpoint on artist carousels.
				if tn, ok := parser.Ptr(basic, "/title/runs/0/navigationEndpoint"); ok {
					candidates = append(candidates, tn)
				}
				if v, ok := parser.Ptr(basic, "/moreContentButton/buttonRenderer/navigationEndpoint"); ok {
					candidates = append(candidates, v)
				}
			}
		}
	}
	if v, ok := parser.Get(payload, "navigationEndpoint"); ok {
		candidates = append(candidates, v)
	}
	for _, c := range candidates {
		if ei, ok := parser.EndpointInfoOf(c); ok && ei.BrowseID != "" {
			return &ViewAll{BrowseID: ei.BrowseID, Params: ei.BrowseParams, PageType: ei.PageType}
		}
		if id, ok := parser.StrAt(c, "browseId"); ok && id != "" {
			va := &ViewAll{BrowseID: id}
			va.Params, _ = parser.StrAt(c, "params")
			va.PageType, _ = parser.StrAt(c, "/browseEndpointContextSupportedConfigs/browseEndpointContextMusicConfig/pageType")
			return va
		}
	}
	return nil
}

func sectionTitle(payload any, renderer string) (string, string) {
	switch renderer {
	case "musicCarouselShelfRenderer":
		h := parser.StringAt(payload, "/header/musicCarouselShelfBasicHeaderRenderer/title/runs/0/text")
		if h == "" {
			h = parser.TextAt(payload, "/header/musicCarouselShelfBasicHeaderRenderer/title")
		}
		return h, parser.TextAt(payload, "/header/musicCarouselShelfBasicHeaderRenderer/strapline/runs")
	case "musicShelfRenderer", "musicPlaylistShelfRenderer":
		return parser.TextAt(payload, "title"), ""
	case "musicCardShelfRenderer":
		return parser.TextAt(payload, "title"), parser.TextAt(payload, "subtitle")
	case "musicDescriptionShelfRenderer":
		return parser.TextAt(payload, "title"), ""
	default:
		return parser.TextAt(payload, "title"), ""
	}
}

// parseSection parses one sectionListRenderer contents entry.
func parseSection(frame any) (Section, bool) {
	name, payload, ok := parser.Renderer(frame)
	if !ok {
		return Section{}, false
	}
	sec := Section{Renderer: name, Raw: rawOf(frame)}
	switch name {
	case "musicResponsiveHeaderRenderer", "musicImmersiveHeaderRenderer", "musicHeaderRenderer":
		// Headers are lifted to Page.Header by parsePage; not a section.
		return sec, false
	case "musicShelfRenderer", "musicPlaylistShelfRenderer":
		sec.Title, sec.Subtitle = sectionTitle(payload, name)
		sec.Items, sec.Continuation = itemsOfSection(payload)
		if len(sec.Items) == 0 && sec.Title == "" {
			// Filter-header-only shelves (charts country selector row:
			// shelfDivider + subheaders, no contents) are not sections.
			if _, hasSub := parser.Get(payload, "subheaders"); hasSub {
				return sec, false
			}
		}
		sec.ContinuationItct = shelfItctOf(payload)
		sec.ViewAll = viewAllOf(payload)
	case "musicCarouselShelfRenderer":
		sec.Title, sec.Subtitle = sectionTitle(payload, name)
		sec.Items, sec.Continuation = itemsOfSection(payload)
		sec.ContinuationItct = shelfItctOf(payload)
		sec.ViewAll = viewAllOf(payload)
		if sec.ViewAll != nil && sec.ViewAll.Title == "" {
			sec.ViewAll.Title = parser.TextAt(payload, "/header/musicCarouselShelfBasicHeaderRenderer/title")
		}
	case "gridRenderer":
		sec.Title = parser.TextAt(payload, "/header/gridHeaderRenderer/title")
		_, sec.Subtitle = sectionTitle(payload, name)
		sec.Items, sec.Continuation = itemsOfSection(payload)
		sec.ContinuationItct = shelfItctOf(payload)
		sec.ViewAll = viewAllOf(payload)
	case "itemSectionRenderer":
		sec.Items, sec.Continuation = itemsOfSection(payload)
	case "musicCardShelfRenderer":
		sec.Title, sec.Subtitle = sectionTitle(payload, name)
		items, hero := parseCardShelf(payload)
		sec.Items = items
		sec.TopHero = hero
	case "musicDescriptionShelfRenderer":
		sec.Title, _ = sectionTitle(payload, name)
		if d, ok := parser.Get(payload, "description"); ok {
			sec.Description = textOf(d)
			sec.DescriptionRuns = decodeRuns(d)
		}
	case "sectionListRenderer":
		// Nested lists (rare): flatten children as pseudo-sections is worse
		// than keeping the raw node; recurse one level.
		if arr, ok := parser.ArrAt(payload, "contents"); ok {
			for _, child := range arr {
				if cs, ok2 := parseSection(child); ok2 {
					sec.Items = append(sec.Items, cs.Items...)
					sec.Continuation = cs.Continuation
				}
			}
		}
	default:
		// Unknown shelf families (tastebuilder, promo, …) are preserved in
		// Raw; try generic contents/items harvesting.
		sec.Items, sec.Continuation = itemsOfSection(payload)
		if len(sec.Items) == 0 {
			return sec, false
		}
	}
	return sec, true
}

// continuationSections builds sections from a continuationContents node
// (musicShelfContinuation, gridContinuation, playlistPanelContinuation is
// watch-only and handled by ParseWatch, sectionListContinuation, …).
func continuationSections(cc any) []Section {
	m, ok := parser.Obj(cc)
	if !ok {
		return nil
	}
	var out []Section
	for _, k := range sortedKeysOf(m) {
		v := m[k]
		sec := Section{Renderer: k, Raw: rawOf(v)}
		switch k {
		case "sectionListContinuation":
			if arr, ok := parser.ArrAt(v, "contents"); ok {
				for _, frame := range arr {
					if cs, ok2 := parseSection(frame); ok2 {
						out = append(out, cs)
					}
				}
			}
			continue
		case "musicShelfContinuation", "gridContinuation", "itemSectionContinuation", "musicCarouselShelfContinuation":
			sec.Items, sec.Continuation = itemsOfSection(v)
			sec.ContinuationItct = shelfItctOf(v)
			if k == "gridContinuation" {
				sec.Renderer = "gridRenderer"
			}
		default:
			sec.Items, sec.Continuation = itemsOfSection(v)
			sec.ContinuationItct = shelfItctOf(v)
			if len(sec.Items) == 0 {
				continue
			}
		}
		out = append(out, sec)
	}
	return out
}

// ParsePage is the generic parser for browse and search responses.
func ParsePage(resp any, raw []byte) *Page {
	page := &Page{Raw: append([]byte(nil), raw...), LoggedIn: loggedInFromResponse(resp)}
	lists := sectionListsOf(resp)
	page.Chips = chipsOf(resp, lists)
	page.Header = headerOf(resp, lists)
	// Continuation responses (musicShelfContinuation etc.) have no
	// sectionListRenderer; build their sections directly.
	if cc, ok := parser.Get(resp, "continuationContents"); ok {
		for _, part := range continuationSections(cc) {
			page.Sections = append(page.Sections, part)
			page.Items = append(page.Items, part.Items...)
			if part.Continuation != "" && page.Continuation == "" {
				page.Continuation = part.Continuation
				page.ContinuationItct = part.ContinuationItct
			}
		}
		if len(page.Sections) > 0 {
			return page
		}
	}
	// Playlist/track continuations arrive as
	// onResponseReceivedActions[].appendContinuationItemsAction.
	if acts, ok := parser.ArrAt(resp, "onResponseReceivedActions"); ok {
		for _, a := range acts {
			act, ok := parser.Get(a, "appendContinuationItemsAction")
			if !ok {
				continue
			}
			items, cont := itemsOfSection(map[string]any{"contents": parser.MustAt(act, "continuationItems")})
			if len(items) == 0 && cont == "" {
				continue
			}
			sec := Section{Renderer: "appendContinuationItemsAction", Items: items, Continuation: cont, ContinuationItct: shelfItctOf(act)}
			page.Sections = append(page.Sections, sec)
			page.Items = append(page.Items, items...)
			if cont != "" && page.Continuation == "" {
				page.Continuation = cont
				page.ContinuationItct = sec.ContinuationItct
			}
		}
		if len(page.Sections) > 0 {
			return page
		}
	}
	for _, sl := range lists {
		if tok := shelfContinuation(sl); tok != "" && page.Continuation == "" {
			page.Continuation = tok
		}
		if tok, ok := parser.ContinuationToken(sl); ok && page.Continuation == "" {
			page.Continuation = tok
		}
		contents, _ := parser.ArrAt(sl, "contents")
		for _, frame := range contents {
			if sec, ok := parseSection(frame); ok {
				page.Sections = append(page.Sections, sec)
				page.Items = append(page.Items, sec.Items...)
			}
		}
	}
	return page
}

// parseHeaderOfSection extracts a musicResponsiveHeaderRenderer section
// (album/playlist pages carry the header as the first section).
func headerOf(resp any, lists []any) *Header {
	// Top-level header (artist immersive / charts musicHeader).
	if h, ok := parser.Get(resp, "header"); ok {
		if name, p, ok := parser.Renderer(h); ok {
			switch name {
			case "musicImmersiveHeaderRenderer":
				return parseImmersiveHeader(p, h)
			case "musicHeaderRenderer":
				return parseMusicHeader(p, h)
			case "musicResponsiveHeaderRenderer":
				return parseResponsiveHeader(p, h)
			}
		}
	}
	for _, sl := range lists {
		if contents, ok := parser.ArrAt(sl, "contents"); ok {
			for _, frame := range contents {
				if name, p, ok := parser.Renderer(frame); ok && name == "musicResponsiveHeaderRenderer" {
					return parseResponsiveHeader(p, frame)
				}
			}
		}
	}
	return nil
}

func splitTrackStats(text string) (count, duration string) {
	// "25 songs" / "1 hour, 30 minutes" in secondSubtitle, or
	// "Album • 2013 • 25 songs • 1 hour, 30 minutes" style mixes.
	parts := strings.Split(text, " • ")
	for _, p := range parts {
		p = strings.TrimSpace(p)
		switch {
		case strings.Contains(p, "song") || strings.Contains(p, "episode") || strings.Contains(p, "video"):
			count = p
		case strings.Contains(p, "hour") || strings.Contains(p, "minute"):
			duration = p
		}
	}
	if len(parts) == 2 && count == "" && duration == "" {
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	}
	return count, duration
}

// headerButtons decodes play/shuffle/radio watch endpoints and the
// save-to-library toggle from a header payload. Button frames are
// renderer-keyed: musicPlayButtonRenderer (playNavigationEndpoint),
// buttonRenderer (navigationEndpoint; shuffle/radio by label), and
// toggleButtonRenderer (save-to-library, isToggled).
func headerButtons(h *Header, payload any) {
	if arr, ok := parser.ArrAt(payload, "buttons"); ok {
		for _, b := range arr {
			name, bp, ok := parser.Renderer(b)
			if !ok {
				continue
			}
			switch name {
			case "musicPlayButtonRenderer":
				if ne, ok := parser.Get(bp, "playNavigationEndpoint"); ok {
					if ei, ok := parser.EndpointInfoOf(ne); ok {
						h.PlayVideoID, h.PlayPlaylistID, h.PlayParams = ei.VideoID, ei.PlaylistID, ei.WatchParams
					}
				}
			case "toggleButtonRenderer":
				if on, ok := parser.BoolAt(bp, "isToggled"); ok && on {
					h.Saved = true
				}
			case "buttonRenderer":
				lbl := parser.TextAt(bp, "/accessibilityData/accessibilityData/label")
				if lbl == "" {
					lbl = parser.TextAt(bp, "/text/runs/0/text")
				}
				if ei, ok := parser.EndpointInfoOf(bp); ok {
					switch {
					case strings.Contains(lbl, "Shuffle"):
						h.ShufflePlaylistID, h.ShuffleParams = ei.PlaylistID, ei.WatchParams
						if h.ShuffleParams == "" {
							h.ShuffleParams = ei.WatchParams
						}
					case strings.Contains(lbl, "Radio"):
						h.RadioPlaylistID, h.RadioVideoID, h.RadioParams = ei.PlaylistID, ei.VideoID, ei.WatchParams
					default:
						if h.PlayPlaylistID == "" && h.PlayVideoID == "" {
							h.PlayPlaylistID, h.PlayVideoID, h.PlayParams = ei.PlaylistID, ei.VideoID, ei.WatchParams
						}
					}
				}
			}
		}
	}
	// Immersive-header style buttons (artist pages).
	if n, ok := parser.Ptr(payload, "/playButton/buttonRenderer/navigationEndpoint"); ok {
		if ei, ok := parser.EndpointInfoOf(n); ok && h.PlayVideoID == "" {
			h.PlayVideoID, h.PlayPlaylistID, h.PlayParams = ei.VideoID, ei.PlaylistID, ei.WatchParams
		}
	}
	if n, ok := parser.Ptr(payload, "/startRadioButton/buttonRenderer/navigationEndpoint"); ok {
		if ei, ok := parser.EndpointInfoOf(n); ok && h.RadioVideoID == "" {
			h.RadioVideoID, h.RadioPlaylistID, h.RadioParams = ei.VideoID, ei.PlaylistID, ei.WatchParams
		}
	}
	if n, ok := parser.Ptr(payload, "/shuffleButton/buttonRenderer/navigationEndpoint"); ok {
		if ei, ok := parser.EndpointInfoOf(n); ok && h.ShufflePlaylistID == "" {
			h.ShufflePlaylistID, h.ShuffleParams = ei.PlaylistID, ei.WatchParams
		}
	}
}

func parseResponsiveHeader(p, frame any) *Header {
	h := &Header{Raw: rawOf(frame)}
	h.Title = parser.TextAt(p, "title")
	if tn, ok := parser.Get(p, "title"); ok {
		h.TitleRuns = decodeRuns(tn)
	}
	h.Thumbnails = toThumbs(parser.Thumbnails(p))
	h.Badges, h.Explicit = badgesOf(p)
	if st, ok := parser.Get(p, "straplineTextOne"); ok {
		runs := decodeRuns(st)
		h.SubtitleRuns = runs
		for _, r := range runs {
			// Strapline runs interleave linked names with ", " / " & "
			// separator runs — separators are not artists.
			t := strings.TrimSpace(r.Text)
			if t == "" || t == "," || t == "&" || t == "•" || t == "·" {
				continue
			}
			h.Artists = append(h.Artists, Ref{Name: r.Text, ID: r.BrowseID, PageType: r.PageType, Params: r.BrowseParams})
		}
	}
	if sn, ok := parser.Get(p, "subtitle"); ok {
		h.Subtitle = textOf(sn)
		h.SubtitleRuns = decodeRuns(sn)
	}
	if runs, ok := parser.ArrAt(p, "/subtitle/runs"); ok {
		for _, run := range runs {
			if t, ok := parser.StrAt(run, "text"); ok && parser.IsYear(strings.TrimSpace(t)) {
				h.Year = strings.TrimSpace(t)
			}
		}
	}
	// Episode headers carry playback progress + total duration.
	if prog, ok := parser.Ptr(p, "/progress/musicPlaybackProgressRenderer"); ok {
		if f, ok := parser.FloatAt(prog, "playbackProgressPercentage"); ok {
			h.ProgressPct = f
		}
		h.ProgressToken = parser.StringAt(prog, "videoPlaybackPositionFeedbackToken")
		if dt, ok := parser.Get(prog, "durationText"); ok {
			h.DurationText = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(textOf(dt)), "•"))
		}
	}
	second := parser.TextAt(p, "secondSubtitle")
	h.Stats = second
	h.TrackStatsCount, h.TrackStatsDuration = splitTrackStats(second)
	h.Description = parser.TextAt(p, "/description/musicDescriptionShelfRenderer/description")
	if d, ok := parser.Ptr(p, "/description/musicDescriptionShelfRenderer/description"); ok {
		h.DescriptionRuns = decodeRuns(d)
	}
	h.Editable, _ = parser.BoolAt(p, "editable")
	h.Menu = parseMenu(p)
	headerButtons(h, p)
	return h
}

func parseImmersiveHeader(p, frame any) *Header {
	h := &Header{Raw: rawOf(frame)}
	h.Title = parser.TextAt(p, "title")
	if tn, ok := parser.Get(p, "title"); ok {
		h.TitleRuns = decodeRuns(tn)
	}
	h.Description = parser.TextAt(p, "description")
	if d, ok := parser.Get(p, "description"); ok {
		h.DescriptionRuns = decodeRuns(d)
	}
	h.Thumbnails = toThumbs(parser.Thumbnails(p))
	h.SubscriberCount = parser.TextAt(p, "/subscriptionButton/subscribeButtonRenderer/subscriberCountText")
	h.MonthlyAudience = parser.TextAt(p, "monthlyListenerCount")
	h.ChannelID = parser.StringAt(p, "/subscriptionButton/subscribeButtonRenderer/channelId")
	headerButtons(h, p)
	return h
}

func parseMusicHeader(p, frame any) *Header {
	h := &Header{Raw: rawOf(frame)}
	h.Title = parser.TextAt(p, "title")
	h.Subtitle = parser.TextAt(p, "subtitle")
	if sn, ok := parser.Get(p, "subtitle"); ok {
		h.SubtitleRuns = decodeRuns(sn)
	}
	h.Thumbnails = toThumbs(parser.Thumbnails(p))
	h.Badges, h.Explicit = badgesOf(p)
	return h
}
