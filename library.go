package ytmusic

import (
	"context"

	"github.com/TeamShryne/medio-core/parser"
)

// LibraryPage is a parsed library shelf page. Items are the actionable
// rows (the "New playlist" create-card and the "Shuffle all" header row
// are dropped from Items but remain in Page.Raw for lossless access).
type LibraryPage struct {
	Page         *Page
	Items        []Item
	Continuation string
}

// libraryPage wraps a generic Page with library filtering.
func libraryPage(p *Page, dropNewPlaylist bool) *LibraryPage {
	lp := &LibraryPage{Page: p, Continuation: p.Continuation}
	for _, sec := range p.Sections {
		if sec.Continuation != "" && lp.Continuation == "" {
			lp.Continuation = sec.Continuation
		}
		for _, it := range sec.Items {
			if dropNewPlaylist && it.Title == "New playlist" && it.BrowseID == "" && it.VideoID == "" && it.PlaylistID == "" {
				continue
			}
			if it.Title == "Shuffle all" {
				continue
			}
			lp.Items = append(lp.Items, it)
		}
	}
	if len(lp.Items) == 0 {
		lp.Items = p.Items
	}
	return lp
}

func (c *Client) libraryBrowse(ctx context.Context, browseID string, dropNew bool) (*LibraryPage, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	page, err := c.Browse(ctx, browseID, "")
	if err != nil {
		return nil, err
	}
	return libraryPage(page, dropNew), nil
}

// LibraryLanding fetches the library landing grid (FEmusic_library_landing).
func (c *Client) LibraryLanding(ctx context.Context) (*LibraryPage, error) {
	return c.libraryBrowse(ctx, BrowseLibraryLanding, true)
}

// LibraryPlaylists fetches your playlists (FEmusic_liked_playlists).
func (c *Client) LibraryPlaylists(ctx context.Context) (*LibraryPage, error) {
	return c.libraryBrowse(ctx, BrowseLikedPlaylists, true)
}

// LikedSongs fetches liked songs (FEmusic_liked_videos).
func (c *Client) LikedSongs(ctx context.Context) (*LibraryPage, error) {
	return c.libraryBrowse(ctx, BrowseLikedSongs, true)
}

// LikedAlbums fetches liked/saved albums (FEmusic_liked_albums).
func (c *Client) LikedAlbums(ctx context.Context) (*LibraryPage, error) {
	return c.libraryBrowse(ctx, BrowseLikedAlbums, true)
}

// LibraryArtists fetches artists you have in your library
// (FEmusic_library_corpus_track_artists). NOTE upstream asymmetry: on
// grid-shaped payloads a "New playlist" card can survive into Items —
// filter on BrowseID if you render it directly.
func (c *Client) LibraryArtists(ctx context.Context) (*LibraryPage, error) {
	return c.libraryBrowse(ctx, BrowseLibraryArtists, false)
}

// Subscriptions fetches subscribed artists/channels
// (FEmusic_library_corpus_artists).
func (c *Client) Subscriptions(ctx context.Context) (*LibraryPage, error) {
	return c.libraryBrowse(ctx, BrowseSubscriptions, false)
}

// History fetches listening history (FEmusic_history).
func (c *Client) History(ctx context.Context) (*LibraryPage, error) {
	return c.libraryBrowse(ctx, BrowseHistory, true)
}

// UploadsSongs fetches your uploaded songs (FEmusic_library_upload_songs).
func (c *Client) UploadsSongs(ctx context.Context) (*LibraryPage, error) {
	return c.libraryBrowse(ctx, BrowseUploadsSongs, true)
}

// UploadsAlbums fetches your uploaded albums (FEmusic_library_upload_albums).
func (c *Client) UploadsAlbums(ctx context.Context) (*LibraryPage, error) {
	return c.libraryBrowse(ctx, BrowseUploadsAlbums, true)
}

// Downloads fetches the downloads library page (FEmusic_downloads).
// Account-dependent: returns whatever the server sends for this account;
// on accounts without downloads it may be an empty/promo page.
func (c *Client) Downloads(ctx context.Context) (*LibraryPage, error) {
	return c.libraryBrowse(ctx, BrowseDownloads, true)
}

// LibraryBrowse fetches any library browseId generically (escape hatch for
// account-specific surfaces: liked podcasts, episodes, etc.).
func (c *Client) LibraryBrowse(ctx context.Context, browseID string) (*LibraryPage, error) {
	return c.libraryBrowse(ctx, browseID, true)
}

// AccountInfo is the signed-in account summary from account/account_menu.
type AccountInfo struct {
	Name          string
	ChannelHandle string
	ChannelID     string
	AvatarURL     string
	// Avatars is the complete account-photo ladder (every quality).
	Avatars []Thumbnail
	Email   string
	// IsPremium / membership text when the payload carries it.
	Membership string
	Raw        []byte
}

// Account fetches account info (requires login).
func (c *Client) Account(ctx context.Context) (*AccountInfo, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	tok, err := c.do(ctx, "account/account_menu", map[string]any{}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return ParseAccount(tok.JSON, tok.Raw), nil
}

// ParseAccount parses an account_menu response.
func ParseAccount(resp any, raw []byte) *AccountInfo {
	ai := &AccountInfo{Raw: append([]byte(nil), raw...)}
	// Walk for activeAccountHeaderRenderer anywhere in the payload.
	var walk func(v any)
	walk = func(v any) {
		if ai.Name != "" {
			return
		}
		if h, ok := parser.Get(v, "activeAccountHeaderRenderer"); ok {
			ai.Name = parser.TextAt(h, "accountName")
			ai.ChannelHandle = parser.TextAt(h, "channelHandle")
			ai.Email = parser.StringAt(h, "accountEmail")
			if ai.Email == "" {
				ai.Email = parser.TextAt(h, "accountEmail")
			}
			if arr, ok := parser.ArrAt(h, "/accountPhoto/thumbnails"); ok {
				// Keep every quality, not just the widest.
				for _, t := range arr {
					u, _ := parser.StrAt(t, "url")
					if u == "" {
						continue
					}
					w, _ := parser.UintAt(t, "width")
					ht, _ := parser.UintAt(t, "height")
					ai.Avatars = append(ai.Avatars, Thumbnail{URL: u, Width: int(w), Height: int(ht)})
				}
				ai.AvatarURL = BestThumbnail(ai.Avatars).URL
			}
			if id, ok := parser.StrAt(h, "channelId"); ok {
				ai.ChannelID = id
			}
			return
		}
		switch node := v.(type) {
		case map[string]any:
			for _, x := range node {
				walk(x)
			}
		case []any:
			for _, x := range node {
				walk(x)
			}
		}
	}
	walk(resp)
	return ai
}
