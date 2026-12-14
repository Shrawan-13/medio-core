package ytmusic

// DiscographyView is a parsed album/playlist detail page: shared header,
// track list (first shelf's items), remaining shelves (related), and the
// track shelf continuation. AlbumPage and PlaylistPage are aliases because
// the wire shape is identical (a playlist payload parses as an album with
// an empty artist, and vice versa — upstream behaviour, kept deliberately).
type DiscographyView struct {
	Page         *Page
	Header       *Header
	Tracks       []Item
	Sections     []Section // shelves after the track shelf (related etc.)
	Related      []Section
	Continuation string // track-shelf continuation, when paginated
}

// AlbumPage views a *Page as an album.
func AlbumPageOf(p *Page) *DiscographyView { return discographyOf(p) }

// PlaylistPageOf views a *Page as a playlist.
func PlaylistPageOf(p *Page) *DiscographyView { return discographyOf(p) }

// AlbumPage is an alias for the discography view (album-shaped reads).
type AlbumPage = DiscographyView

// PlaylistPage is an alias for the discography view (playlist-shaped reads).
type PlaylistPage = DiscographyView

func discographyOf(p *Page) *DiscographyView {
	if p == nil {
		return &DiscographyView{}
	}
	v := &DiscographyView{Page: p, Header: p.Header}
	if len(p.Sections) > 0 {
		v.Tracks = p.Sections[0].Items
		v.Continuation = p.Sections[0].Continuation
		if len(p.Sections) > 1 {
			v.Sections = p.Sections[1:]
			v.Related = v.Sections
		}
	}
	return v
}

// Title / helpers on the view (nil-safe).
func (v *DiscographyView) Title() string {
	if v == nil || v.Header == nil {
		return ""
	}
	return v.Header.Title
}

// ArtistPageOf views a *Page as an artist page: immersive header, top
// songs shelf, and every remaining Medication section. Sections retain
// their ViewAll targets (discography sub-pages) for ArtistSection calls.
type ArtistPage struct {
	Page     *Page
	Header   *Header
	TopSongs []Item
	// TopSongsViewAll browses the full top-songs playlist (VL…), when set.
	TopSongsViewAll *ViewAll
	Sections        []Section
	Continuation    string // top-songs shelf continuation
	// Description falls back to the About description shelf.
	Description string
}

// ArtistPageOf builds the artist view.
func ArtistPageOf(p *Page) *ArtistPage {
	ap := &ArtistPage{Page: p, Header: p.Header}
	if p == nil {
		return ap
	}
	for _, sec := range p.Sections {
		switch sec.Renderer {
		case "musicShelfRenderer", "musicPlaylistShelfRenderer":
			if len(ap.TopSongs) == 0 {
				ap.TopSongs = sec.Items
				ap.Continuation = sec.Continuation
				ap.TopSongsViewAll = sec.ViewAll
			} else {
				ap.Sections = append(ap.Sections, sec)
			}
		default:
			ap.Sections = append(ap.Sections, sec)
			if sec.Description != "" && ap.Description == "" {
				ap.Description = sec.Description
			}
		}
	}
	if ap.Header != nil && ap.Header.Description != "" {
		ap.Description = ap.Header.Description
	}
	return ap
}

// ChartOption is one entry of the charts country selector. Params is the
// per-country browse params extracted from the selector command (never
// hardcoded): pass it to ChartsWithParams / Browse with FEmusic_charts.
type ChartOption struct {
	Label         string
	Selected      bool
	BrowseID      string
	Params        string
	FormEntityKey string
	// Code is the ISO country code embedded in FormEntityKey
	// ("ZZ" = Global). Pass it to ChartsForCountry.
	Code string
}

// ChartsPage is the charts browse page plus its country selector options.
type ChartsPage struct {
	Page            *Page
	Countries       []ChartOption
	SelectedCountry string
}
