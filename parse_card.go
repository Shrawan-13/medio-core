package ytmusic

import (
	"strings"

	"github.com/TeamShryne/medio-core/parser"
)

// parseCardShelf parses a musicCardShelfRenderer (search top result) into
// the chrome hero item plus its "More from ..." rows, mirroring upstream:
// the shelf title links at the top entity, rows that repeat the hero are
// dropped, and rows without an artist inherit the shelf topic artist.
func parseCardShelf(card any) ([]Item, *Item) {
	var results []Item
	hero := cardHero(card)
	var heroKey string
	if hero != nil {
		heroKey = hero.VideoID
		if heroKey == "" {
			heroKey = hero.BrowseID
		}
		if heroKey == "" {
			heroKey = hero.PlaylistID
		}
	}
	if hero != nil {
		hero.TopResult = true
		results = append(results, *hero)
	}
	topic, hasTopic := topicArtist(card)
	if arr, ok := parser.ArrAt(card, "contents"); ok {
		for _, frame := range arr {
			it, ok := parseAnyItem(frame)
			if !ok {
				continue
			}
			rowKey := it.VideoID
			if rowKey == "" {
				rowKey = it.BrowseID
			}
			if heroKey != "" && rowKey == heroKey && rowKey != "" {
				continue
			}
			if len(it.Artists) == 0 && it.VideoID != "" && hasTopic {
				it.Artists = append(it.Artists, Ref{Name: topic})
			}
			it.TopResult = true
			results = append(results, it)
		}
	}
	return results, hero
}

func topicArtist(card any) (string, bool) {
	name, _, ok := topicArtistEntity(card)
	return name, ok
}

func topicArtistEntity(card any) (string, string, bool) {
	title, ok := parser.Get(card, "title")
	if !ok {
		return "", "", false
	}
	items := parser.RunItems(title)
	if len(items) == 0 || !items[0].HasNav {
		return "", "", false
	}
	ei, ok := parser.EndpointInfoOf(items[0].Nav)
	if !ok || ei.Kind != parser.EndpointBrowse || !strings.HasPrefix(ei.BrowseID, "UC") {
		return "", "", false
	}
	if ei.PageType != "" && ei.PageType != "MUSIC_PAGE_TYPE_ARTIST" {
		return "", "", false
	}
	name := strings.TrimSpace(items[0].Text)
	return name, ei.BrowseID, name != ""
}

func cardHero(card any) *Item {
	if name, id, ok := topicArtistEntity(card); ok {
		it := &Item{
			Category: CategoryArtist, Title: name, BrowseID: id, PageType: "MUSIC_PAGE_TYPE_ARTIST",
			Thumbnails: toThumbs(parser.Thumbnails(card)), TopResult: true, Raw: rawOf(card),
		}
		if s, ok := parser.Get(card, "subtitle"); ok {
			it.Subtitle = textOf(s)
			it.Info = it.Subtitle
		}
		return it
	}
	return cardChromeTop(card)
}

func cardChromeTop(card any) *Item {
	titleNode, ok := parser.Get(card, "title")
	if !ok {
		return nil
	}
	title, ok := parser.Text(titleNode)
	if !ok || strings.TrimSpace(title) == "" {
		return nil
	}
	var info parser.EndpointInfo
	hasInfo := false
	if items := parser.RunItems(titleNode); len(items) > 0 && items[0].HasNav {
		if ei, ok := parser.EndpointInfoOf(items[0].Nav); ok {
			info, hasInfo = ei, true
		}
	}
	if !hasInfo || (info.VideoID == "" && info.BrowseID == "" && info.PlaylistID == "") {
		return nil // chrome not actionable without an id; rows carry the data
	}
	it := &Item{Raw: rawOf(card), TopResult: true}
	it.Title = strings.TrimSpace(title)
	it.TitleRuns = decodeRuns(titleNode)
	it.Thumbnails = toThumbs(parser.Thumbnails(card))
	it.Badges, it.Explicit = badgesOf(card)
	it.BrowseID, it.BrowseParams, it.PageType = info.BrowseID, info.BrowseParams, info.PageType
	it.VideoID, it.PlaylistID, it.WatchParams = info.VideoID, info.PlaylistID, info.WatchParams
	it.MusicVideoType = info.MusicVideoType
	if info.Kind == parser.EndpointWatchPlaylist && it.BrowseID == "" {
		it.BrowseID = info.PlaylistID
	}
	subtitleNode, hasSubtitle := parser.Get(card, "subtitle")
	it.Category = resolveCategory(info, hasInfo, subtitleNode)
	if it.Category == CategoryUnknown {
		if it.VideoID != "" {
			it.Category = CategorySong
		} else {
			it.Category = CategoryPlaylist
		}
	}
	if hasSubtitle {
		it.Subtitle = textOf(subtitleNode)
		it.SubtitleRuns = decodeRuns(subtitleNode)
		parts := parseSubtitle(subtitleNode)
		it.Artists, it.Album, it.Channel = parts.Artists, parts.Album, parts.Channel
		it.Year, it.Info = parts.Year, parts.Info
		for _, ri := range parser.RunItems(subtitleNode) {
			t := strings.TrimSpace(ri.Text)
			if len(t) <= 8 && strings.Contains(t, ":") && isDigitsAndColons(t) {
				it.Duration = t
				break
			}
		}
		if it.Duration != "" && it.Info == it.Duration {
			it.Info = ""
		}
	}
	return it
}

func isDigitsAndColons(s string) bool {
	for i := 0; i < len(s); i++ {
		if (s[i] < '0' || s[i] > '9') && s[i] != ':' {
			return false
		}
	}
	return len(s) > 0
}
