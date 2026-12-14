package parser

// Thumbnail is one entry of an innertube `thumbnails` array.
type Thumbnail struct {
	URL    string
	Width  uint32
	Height uint32
}

// thumbnailPaths are every ladder location the music client emits, in
// discovery order. Different renderer families nest the same ladder
// differently:
//
//   - list rows / immersive + responsive headers:
//     thumbnail.musicThumbnailRenderer.thumbnail.thumbnails[]
//   - two-row cards: thumbnailRenderer.musicThumbnailRenderer.thumbnail.thumbnails[]
//   - watch-queue panel rows (playlistPanelVideoRenderer):
//     thumbnail.thumbnails[]  (direct — hqdefault/maxres ladders)
//   - lockup rows: image…sources[] (url entries, no width key)
var thumbnailPaths = []string{
	"/thumbnail/musicThumbnailRenderer/thumbnail/thumbnails",
	"/thumbnailRenderer/musicThumbnailRenderer/thumbnail/thumbnails",
	"/thumbnail/thumbnails",
	"/thumbnailRenderer/thumbnail/thumbnails",
	"/image/decoratedAvatarViewModel/avatar/avatarViewModel/image/sources",
	"/avatar/avatarViewModel/image/sources",
}

// AllThumbnails extracts the complete thumbnail ladder from a renderer
// payload, unioning every known ladder location and deduping by URL.
// Every quality is preserved, including entries whose width/height the
// server omitted (kept as 0) — earlier extractors dropped those.
func AllThumbnails(v any) []Thumbnail {
	var out []Thumbnail
	seen := map[string]bool{}
	for _, path := range thumbnailPaths {
		arr, ok := ArrAt(v, path)
		if !ok {
			continue
		}
		for _, t := range arr {
			url, ok := StrAt(t, "url")
			if !ok || url == "" || seen[url] {
				continue
			}
			seen[url] = true
			width, _ := UintAt(t, "width")
			height, _ := UintAt(t, "height")
			out = append(out, Thumbnail{URL: url, Width: uint32(width), Height: uint32(height)})
		}
	}
	return out
}

// Thumbnails extracts thumbnails from a thumbnail renderer payload.
// Path: `thumbnail.musicThumbnailRenderer.thumbnail.thumbnails[]`.
// Kept for compatibility; AllThumbnails is the superset.
func Thumbnails(v any) []Thumbnail {
	return AllThumbnails(v)
}

// ThumbnailsTwoRow extracts thumbnails from a `musicTwoRowItemRenderer`
// payload. Kept for compatibility; AllThumbnails is the superset.
func ThumbnailsTwoRow(v any) []Thumbnail {
	return AllThumbnails(v)
}

func thumbnailsAt(v any, path string) []Thumbnail {
	arr, ok := ArrAt(v, path)
	if !ok {
		return nil
	}
	out := make([]Thumbnail, 0, len(arr))
	for _, t := range arr {
		url, ok := StrAt(t, "url")
		if !ok || url == "" {
			continue
		}
		width, _ := UintAt(t, "width")
		height, _ := UintAt(t, "height")
		out = append(out, Thumbnail{URL: url, Width: uint32(width), Height: uint32(height)})
	}
	return out
}

// BestThumbnailURL returns the highest-resolution thumbnail URL, if any.
func BestThumbnailURL(v any) (string, bool) {
	thumbs := AllThumbnails(v)
	if len(thumbs) == 0 {
		return "", false
	}
	best := thumbs[0]
	for _, t := range thumbs[1:] {
		if t.Width > best.Width {
			best = t
		}
	}
	return best.URL, true
}

// ThumbnailForWidth returns the smallest thumbnail at least targetWidth
// wide (ideal for a slot of that CSS width at 1–2x DPR), or the widest
// available when none reach it. Entries without a width sort last.
func ThumbnailForWidth(thumbs []Thumbnail, targetWidth int) (Thumbnail, bool) {
	if len(thumbs) == 0 {
		return Thumbnail{}, false
	}
	best := Thumbnail{}
	bestW := -1
	for _, t := range thumbs {
		w := int(t.Width)
		if w >= targetWidth && (bestW < 0 || w < bestW) {
			best, bestW = t, w
		}
	}
	if bestW >= 0 {
		return best, true
	}
	best = thumbs[0]
	for _, t := range thumbs[1:] {
		if t.Width > best.Width {
			best = t
		}
	}
	return best, true
}
