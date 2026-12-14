package ytmusic

import (
	"context"
	"regexp"
	"strconv"
	"strings"
)

// Chapter is one timestamped segment of a podcast episode description.
type Chapter struct {
	TimeText string // as written, e.g. "02:59" or "1:10:25"
	Seconds  int64
	Title    string
}

// EpisodePage is a parsed podcast episode page (browse MPED<videoId>).
// The web client opens it at /podcast/<videoId>.
type EpisodePage struct {
	Page            *Page
	Header          *Header
	VideoID         string
	BrowseID        string // MPED<videoId>
	ShowBrowseID    string // MPSP… from the strapline, "" when absent
	ShowName        string
	ShowPlaylistID  string // bare playlist id (PLE…/PL…) for watch context, "" when unknown
	Description     string
	DescriptionRuns []Run
	Chapters        []Chapter
	DurationText    string // e.g. "1 hr 56 min"
	ProgressPct     float64
	ProgressToken   string
	Subtitle        string // "776K views • 2d ago"
}

// NormalizeEpisodeID converts any episode reference to the MPED… browse
// id. Accepts "MPED…", a bare 11-char videoId, "/podcast/<videoId>" and
// full URLs. Returns "" for unrecognised shapes.
func NormalizeEpisodeID(s string) string {
	s = trimID(s)
	if strings.HasPrefix(s, "MPED") {
		return s
	}
	if isVideoID(s) {
		return "MPED" + s
	}
	return ""
}

func isVideoID(s string) bool {
	if len(s) != 11 {
		return false
	}
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
		if !ok {
			return false
		}
	}
	return true
}

// EpisodeBrowseID returns the MPED browse id for a bare videoId.
func EpisodeBrowseID(videoID string) string {
	if isVideoID(videoID) {
		return "MPED" + videoID
	}
	return NormalizeEpisodeID(videoID)
}

// Episode fetches a podcast episode page by videoId, MPED id, or
// /podcast/<videoId> reference.
func (c *Client) Episode(ctx context.Context, id string) (*EpisodePage, error) {
	bid := NormalizeEpisodeID(id)
	if bid == "" {
		return nil, InvalidArg("unrecognised episode id: " + id)
	}
	page, err := c.Browse(ctx, bid, "")
	if err != nil {
		return nil, err
	}
	return EpisodePageOf(page), nil
}

// EpisodeFromVideo is Episode for a bare videoId (same call, clearer intent
// at podcast call sites).
func (c *Client) EpisodeFromVideo(ctx context.Context, videoID string) (*EpisodePage, error) {
	return c.Episode(ctx, videoID)
}

// EpisodePageOf views a *Page as a podcast episode page.
func EpisodePageOf(p *Page) *EpisodePage {
	ep := &EpisodePage{Page: p}
	if p == nil {
		return ep
	}
	ep.Header = p.Header
	if p.Header != nil {
		ep.DurationText = p.Header.DurationText
		ep.ProgressPct = p.Header.ProgressPct
		ep.ProgressToken = p.Header.ProgressToken
		ep.Subtitle = p.Header.Subtitle
		ep.VideoID = p.Header.PlayVideoID
		if len(p.Header.Artists) > 0 {
			a := p.Header.Artists[0]
			ep.ShowName = a.Name
			ep.ShowBrowseID = a.ID
			ep.ShowPlaylistID = strings.TrimPrefix(a.ID, "MPSP")
		}
	}
	for _, sec := range p.Sections {
		if sec.Description != "" && ep.Description == "" {
			ep.Description = sec.Description
			ep.DescriptionRuns = sec.DescriptionRuns
			ep.Chapters = parseChapters(sec.DescriptionRuns)
		}
	}
	ep.BrowseID = EpisodeBrowseID(ep.VideoID)
	if ep.BrowseID == "" {
		// Derive from the play playlist (MPED appears in OLAK contexts rarely);
		// leave empty when the header carried no play button.
		ep.BrowseID = ""
	}
	return ep
}

var reChapterTime = regexp.MustCompile(`^\d{1,2}:\d{2}(:\d{2})?$`)

// parseChapters extracts timestamp chapters from description runs:
// a linked timestamp run ("02:59") followed by a " — Title\n" run.
func parseChapters(runs []Run) []Chapter {
	var out []Chapter
	for i, r := range runs {
		t := strings.TrimSpace(r.Text)
		if !reChapterTime.MatchString(t) {
			continue
		}
		if r.VideoID == "" && r.BrowseID == "" && r.PlaylistID == "" {
			// Timestamp-looking text without a link is prose, not a chapter.
			// (Web descriptions link every chapter timestamp.)
			continue
		}
		title := ""
		if i+1 < len(runs) {
			title = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(runs[i+1].Text), "—"))
			title = strings.TrimSpace(strings.TrimPrefix(title, "-"))
		}
		secs, ok := parseTimestamp(t)
		if !ok {
			continue
		}
		out = append(out, Chapter{TimeText: t, Seconds: secs, Title: title})
	}
	return out
}

func parseTimestamp(t string) (int64, bool) {
	parts := strings.Split(t, ":")
	var total int64
	for _, p := range parts {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return 0, false
		}
		total = total*60 + n
	}
	return total, true
}
