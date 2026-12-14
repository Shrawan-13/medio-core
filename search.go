package ytmusic

import (
	"context"
	"strings"

	"github.com/TeamShryne/medio-core/parser"
)

// SearchFilterParams are the base64 filter params for the search scope
// chips, captured from the live web client (2026-12, hl=en). They encode
// the scope + "filter bar" defaults; the authoritative source is the chip
// cloud in any unfiltered Search response (SearchPage.Filters), which is
// locale-fresh. Use the constants for direct filtered searches and prefer
// response chips when paging a session you opened unfiltered.
const (
	SearchParamAll                = ""
	SearchParamSongs              = "EgWKAQIIAWoSEAUQDhAJEAMQBBAKEBUQEBAR"
	SearchParamVideos             = "EgWKAQIQAWoSEAUQDhAJEAMQBBAKEBUQEBAR"
	SearchParamAlbums             = "EgWKAQIYAWoSEAUQDhAJEAMQBBAKEBUQEBAR"
	SearchParamArtists            = "EgWKAQIgAWoSEAUQDhAJEAMQBBAKEBUQEBAR"
	SearchParamFeaturedPlaylists  = "EgeKAQQoADgBahIQBRAOEAkQAxAEEAoQFRAQEBE%3D"
	SearchParamCommunityPlaylists = "EgeKAQQoAEABahIQBRAOEAkQAxAEEAoQFRAQEBE%3D"
	SearchParamProfiles           = "EgWKAQJYAWoSEAUQDhAJEAMQBBAKEBUQEBAR"
	SearchParamEpisodes           = "EgWKAQJIAWoSEAUQDhAJEAMQBBAKEBUQEBAR"
	SearchParamPodcasts           = "EgWKAQJQAWoSEAUQDhAJEAMQBBAKEBUQEBAR"
)

// Search runs a search. filterParams is "" for the unfiltered (All) result
// set — top-result card + mixed shelves — or one of the SearchParam*
// constants / a Chip.Params from an earlier response.
func (c *Client) Search(ctx context.Context, query, filterParams string) (*SearchPage, error) {
	body := map[string]any{"query": query}
	if filterParams != "" {
		body["params"] = filterParams
	}
	body["inlineSettingStatus"] = "INLINE_SETTING_STATUS_ON"
	tok, err := c.do(ctx, "search", body, requestOptions{})
	if err != nil {
		return nil, err
	}
	return parseSearchResponse(tok), nil
}

// SearchContinuation fetches the next search page. Search continuations
// use the query-token wire format (?ctoken=&continuation=&type=next&itct=)
// captured from the web client — the token must be sent verbatim there,
// not in the JSON body.
func (c *Client) SearchContinuation(ctx context.Context, token, itct string) (*SearchPage, error) {
	if token == "" {
		return nil, InvalidArg("empty search continuation token")
	}
	tok, err := c.do(ctx, "search", map[string]any{}, requestOptions{queryContinuation: token, itct: itct})
	if err != nil {
		return nil, err
	}
	return parseSearchResponse(tok), nil
}

func parseSearchResponse(tok doToken) *SearchPage {
	page := ParsePage(tok.JSON, tok.Raw)
	sp := &SearchPage{Page: *page, Filters: page.Chips, QueryStyleContinuation: true}
	// Filtered searches paginate via the shelf token, unfiltered via the
	// sectionList token; expose whichever the server sent.
	if ct := page.Continuation; ct != "" {
		sp.Continuation = ct
		sp.ContinuationItct = page.ContinuationItct
	} else {
		for _, sec := range page.Sections {
			if sec.Continuation != "" {
				sp.Continuation = sec.Continuation
				sp.ContinuationItct = sec.ContinuationItct
				break
			}
		}
	}
	// Top result: first card-shelf hero, if any.
	for _, sec := range page.Sections {
		if sec.TopHero != nil {
			h := *sec.TopHero
			sp.TopResult = &h
			break
		}
	}
	if sp.TopResult == nil {
		for i := range page.Items {
			if page.Items[i].TopResult {
				h := page.Items[i]
				sp.TopResult = &h
				break
			}
		}
	}
	return sp
}

// ParseSearchResponse parses a decoded search response (fixtures/tests).
func ParseSearchResponse(resp any, raw []byte) *SearchPage {
	return parseSearchResponse(doToken{JSON: resp, Raw: raw})
}

// Suggestion is one search suggestion (runs preserved).
type Suggestion struct {
	Text string
	Runs []Run
}

// Suggestions returns autocomplete suggestions for input (the search-box
// dropdown). Endpoint: music/get_search_suggestions.
func (c *Client) Suggestions(ctx context.Context, input string) ([]Suggestion, error) {
	if strings.TrimSpace(input) == "" {
		return nil, InvalidArg("empty suggestion input")
	}
	tok, err := c.do(ctx, "music/get_search_suggestions", map[string]any{"input": input}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return ParseSuggestions(tok.JSON), nil
}

// ParseSuggestions parses a get_search_suggestions response.
func ParseSuggestions(resp any) []Suggestion {
	var out []Suggestion
	var walk func(v any)
	walk = func(v any) {
		switch node := v.(type) {
		case map[string]any:
			if p, ok := parser.Get(node, "searchSuggestionRenderer"); ok {
				n, _ := parser.Get(p, "suggestion")
				if n == nil {
					n, _ = parser.Get(p, "suggestionText")
				}
				if n == nil {
					n, _ = parser.Get(p, "text")
				}
				out = append(out, Suggestion{Text: textOf(n), Runs: decodeRuns(n)})
				return
			}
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
	return out
}
