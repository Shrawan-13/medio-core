package ytmusic

import (
	"context"
	"strings"
)

// Pager iterates a paginated item stream (search/browse/watch queue)
// with deduplication. Continuations are position hints, not snapshots —
// the same token can return overlapping pages — so items are deduped by
// videoId, then browseId, then category+title, exactly the failure mode
// the web client itself papers over with its virtualised lists.
type Pager struct {
	client *Client
	token  string
	itct   string
	// query is the search query for search pagers.
	query string
	// browse-style: fetch fn injected by constructors.
	fetch func(ctx context.Context, token string) ([]Item, string, string, error)

	seen    map[string]bool
	started bool
	done    bool
	// MaxPages caps iteration (0 = no cap beyond server exhaustion).
	MaxPages int
	pages    int
}

// NewSearchPager pages an unfiltered (All) search.
func (c *Client) NewSearchPager(query string) *Pager {
	return c.NewSearchPagerParams(query, "")
}

func itemKey(it Item) string {
	switch {
	case it.VideoID != "":
		return "v:" + it.VideoID
	case it.BrowseID != "":
		return "b:" + it.BrowseID
	case it.PlaylistID != "":
		return "p:" + it.PlaylistID + ":" + it.Title
	default:
		return "t:" + it.Category.String() + ":" + strings.ToLower(strings.TrimSpace(it.Title))
	}
}

// NextPage fetches the next deduped batch. ok=false means exhausted.
// The returned continuation (token, itct) is the raw server state.
func (p *Pager) NextPage(ctx context.Context) (items []Item, ok bool, err error) {
	if p.done {
		return nil, false, nil
	}
	if p.MaxPages > 0 && p.pages >= p.MaxPages {
		p.done = true
		return nil, false, nil
	}
	if p.fetch == nil {
		return nil, false, InvalidArg("pager has no fetch function")
	}
	pageItems, nextToken, nextItct, err := p.fetch(ctx, p.token)
	if err != nil {
		return nil, false, err
	}
	p.started = true
	p.pages++
	p.token, p.itct = nextToken, nextItct
	if nextToken == "" {
		p.done = true
	}
	var out []Item
	for _, it := range pageItems {
		k := itemKey(it)
		if k == "t::" || p.seen[k] {
			if it.VideoID == "" && it.BrowseID == "" {
				// Title-only keys can false-positive across shelves; keep
				// first occurrence only within this pager.
			}
			if p.seen[k] {
				continue
			}
		}
		p.seen[k] = true
		out = append(out, it)
	}
	return out, true, nil
}

// Done reports exhaustion.
func (p *Pager) Done() bool { return p.done }

// Token returns the current continuation state (persist/replay cautiously:
// tokens are bound to the visitor identity that minted them).
func (p *Pager) Token() (token, itct string) { return p.token, p.itct }

// All drains the pager (respecting ctx and MaxPages) and returns every
// deduped item. It does not include the first page if NextPage was
// already called; construct a fresh pager to drain from the start.
func (p *Pager) All(ctx context.Context) ([]Item, error) {
	var out []Item
	for {
		items, ok, err := p.NextPage(ctx)
		if err != nil {
			return out, err
		}
		if !ok {
			return out, nil
		}
		out = append(out, items...)
		if p.done {
			return out, nil
		}
	}
}

// NewBrowsePager pages any browseId (first page fetched lazily). Uses
// body-style continuations, or section continuations when the first page
// exposes them via Page.Continuation.
func (c *Client) NewBrowsePager(browseID, params string) *Pager {
	p := &Pager{client: c, seen: map[string]bool{}}
	p.fetch = func(ctx context.Context, token string) ([]Item, string, string, error) {
		var page *Page
		var err error
		if token == "" {
			page, err = c.Browse(ctx, browseID, params)
		} else {
			page, err = c.BrowseContinuation(ctx, token)
		}
		if err != nil {
			return nil, "", "", err
		}
		next := page.Continuation
		if next == "" {
			for _, sec := range page.Sections {
				if sec.Continuation != "" {
					next = sec.Continuation
					break
				}
			}
		}
		return page.Items, next, "", nil
	}
	return p
}

// NewSearchPagerParams is NewSearchPager with an explicit filter.
func (c *Client) NewSearchPagerParams(query, filterParams string) *Pager {
	p := &Pager{client: c, seen: map[string]bool{}}
	p.fetch = func(ctx context.Context, token string) ([]Item, string, string, error) {
		var sp *SearchPage
		var err error
		if token == "" {
			sp, err = c.Search(ctx, query, filterParams)
		} else {
			sp, err = c.SearchContinuation(ctx, token, p.itct)
		}
		if err != nil {
			return nil, "", "", err
		}
		return sp.Items, sp.Continuation, sp.ContinuationItct, nil
	}
	return p
}

// SongFromQueue converts a WatchPage queue entry (used by watch pagers).
func (w *WatchPage) SongFromQueue(q QueueItem) Item {
	it := Item{
		Category: CategorySong, VideoID: q.VideoID, Title: q.Title,
		Artists: q.Artists, Duration: q.Duration, Thumbnails: q.Thumbnails,
		PlaylistID: q.WatchPlaylistID, WatchParams: q.WatchParams,
		SetVideoID: q.PlaylistSetVideoID, Explicit: q.Explicit,
	}
	if q.Album != "" {
		it.Album = &Ref{Name: q.Album, ID: q.AlbumID}
	}
	if q.HasIndex {
		it.WatchIndex, it.HasWatchIndex = q.Index, true
	}
	return it
}
