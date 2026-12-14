package ytmusic

import (
	"context"
	"strings"

	"github.com/TeamShryne/medio-core/parser"
)

// Lyrics is a song's lyrics payload.
type Lyrics struct {
	// Text is the full lyrics text (lines joined with \n are in Lines).
	Text  string
	Lines []string
	// Title is the shelf title ("Lyrics" typically), when present.
	Title string
	// SourceBrowseID is the lyrics browse id this was fetched with.
	SourceBrowseID string
	Raw            []byte
}

// Lyrics fetches the lyrics tab page for a lyricsBrowseID taken from a
// WatchPage. Anonymous requests usually return "Lyrics not available";
// treat a KindMissingField/KindMissing error as "no lyrics", not a failure.
func (c *Client) Lyrics(ctx context.Context, lyricsBrowseID string) (*Lyrics, error) {
	if strings.TrimSpace(lyricsBrowseID) == "" {
		return nil, InvalidArg("empty lyrics browse id")
	}
	tok, err := c.do(ctx, "browse", map[string]any{"browseId": lyricsBrowseID}, requestOptions{})
	if err != nil {
		return nil, err
	}
	l, err := ParseLyrics(tok.JSON, tok.Raw)
	if err != nil {
		return nil, err
	}
	l.SourceBrowseID = lyricsBrowseID
	return l, nil
}

// ParseLyrics parses a lyrics browse response. It expects a
// musicDescriptionShelfRenderer; anonymous responses often carry a
// "Lyrics not available" messageRenderer instead (MissingField error).
func ParseLyrics(resp any, raw []byte) (*Lyrics, error) {
	desc, ok := parser.Ptr(resp, "/contents/sectionListRenderer/contents/0/musicDescriptionShelfRenderer/description")
	if !ok {
		// Some shapes nest under singleColumn tabs.
		page := ParsePage(resp, raw)
		for _, sec := range page.Sections {
			if sec.Description != "" {
				return &Lyrics{Text: sec.Description, Lines: splitLines(sec.Description), Title: sec.Title, Raw: raw}, nil
			}
		}
		return nil, MissingField("lyrics description")
	}
	text, _ := parser.Text(desc)
	lines := splitLines(text)
	if len(lines) == 0 {
		return nil, Missing("lyrics lines")
	}
	title := parser.TextAt(resp, "/contents/sectionListRenderer/contents/0/musicDescriptionShelfRenderer/title")
	return &Lyrics{Text: strings.Join(lines, "\n"), Lines: lines, Title: title, Raw: append([]byte(nil), raw...)}, nil
}

func splitLines(text string) []string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// CommentAuthor is a comment's author.
type CommentAuthor struct {
	ChannelID  string
	Name       string
	Avatar     string
	IsVerified bool
	IsCreator  bool
	IsArtist   bool
}

// Comment is a single comment (top-level or a reply).
type Comment struct {
	CommentID     string
	Content       string
	PublishedTime string
	Author        CommentAuthor
	LikeCount     string
	ReplyCount    string
	ReplyLevel    uint32
	// RepliesContinuation fetches this comment's replies (top-level only).
	RepliesContinuation string
	// EntityKey is the framework entity key of this comment.
	EntityKey string
	Raw       []byte
}

// CommentSortFilter is a comments sort option ("Top", "Newest", …).
type CommentSortFilter struct {
	Title             string
	Selected          bool
	ContinuationToken string
	Subtitle          string
}

// CommentsPage is one page of comments (initial, continuation, or replies).
type CommentsPage struct {
	// Count is the header total text (e.g. "7,010 Comments" count part).
	Count    string
	Comments []Comment
	// Continuation loads the next page of top-level comments.
	Continuation string
	SortFilters  []CommentSortFilter
	LoggedIn     bool
	Raw          []byte
}

// Comments fetches the first comments page using the token from a
// WatchPage (CommentsContinuation) or a sort filter token.
func (c *Client) Comments(ctx context.Context, token string) (*CommentsPage, error) {
	if token == "" {
		return nil, InvalidArg("empty comments continuation token")
	}
	tok, err := c.do(ctx, "next", map[string]any{"continuation": token}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return ParseComments(tok.JSON, tok.Raw), nil
}

// CommentReplies fetches replies using a Comment.RepliesContinuation token.
func (c *Client) CommentReplies(ctx context.Context, token string) (*CommentsPage, error) {
	return c.Comments(ctx, token)
}

// ParseComments parses a comments initial/continuation/replies response.
// One parser serves all three shapes (they differ only in which
// onResponseReceivedEndpoints slot carries the items).
func ParseComments(resp any, raw []byte) *CommentsPage {
	page := &CommentsPage{Raw: append([]byte(nil), raw...), LoggedIn: loggedInFromResponse(resp)}
	if endpoints, ok := parser.ArrAt(resp, "onResponseReceivedEndpoints"); ok {
		for _, ep := range endpoints {
			if cmd, ok := parser.Get(ep, "reloadContinuationItemsCommand"); ok {
				if items, ok := parser.ArrAt(cmd, "continuationItems"); ok {
					for _, item := range items {
						if hdr, ok := parser.Get(item, "commentsHeaderRenderer"); ok {
							page.Count = parser.TextAt(hdr, "countText")
							page.SortFilters = parseSortFilters(hdr)
						}
					}
					if len(items) > 0 && page.Continuation == "" {
						page.Continuation = extractContinuationToken(items[len(items)-1])
					}
				}
			}
			if act, ok := parser.Get(ep, "appendContinuationItemsAction"); ok {
				if items, ok := parser.ArrAt(act, "continuationItems"); ok && len(items) > 0 {
					page.Continuation = extractContinuationToken(items[len(items)-1])
				}
			}
		}
	}
	threadMap := threadReplyMap(resp)
	for _, ce := range commentEntities(resp) {
		c := commentFromEntity(ce.entity)
		c.EntityKey = ce.entityKey
		c.Raw = rawOf(ce.entity)
		if c.ReplyLevel == 0 {
			c.RepliesContinuation = threadMap[ce.entityKey]
		}
		page.Comments = append(page.Comments, c)
	}
	return page
}

type commentEnt struct {
	entityKey string
	entity    any
}

func commentEntities(resp any) []commentEnt {
	mutations, ok := parser.ArrAt(resp, "/frameworkUpdates/entityBatchUpdate/mutations")
	if !ok {
		return nil
	}
	var out []commentEnt
	for _, m := range mutations {
		cep, ok := parser.Ptr(m, "/payload/commentEntityPayload")
		if !ok {
			continue
		}
		out = append(out, commentEnt{entityKey: parser.StringAt(m, "entityKey"), entity: cep})
	}
	return out
}

func commentFromEntity(cep any) Comment {
	c := Comment{
		CommentID:     parser.StringAt(cep, "/properties/commentId"),
		Content:       parser.StringAt(cep, "/properties/content/content"),
		PublishedTime: parser.StringAt(cep, "/properties/publishedTime"),
		LikeCount:     parser.StringAt(cep, "/toolbar/likeCountNotliked"),
		ReplyCount:    parser.StringAt(cep, "/toolbar/replyCount"),
	}
	c.Author = CommentAuthor{
		ChannelID: parser.StringAt(cep, "/author/channelId"),
		Name:      parser.StringAt(cep, "/author/displayName"),
		Avatar:    parser.StringAt(cep, "/author/avatarThumbnailUrl"),
	}
	c.Author.IsVerified, _ = parser.BoolAt(cep, "/author/isVerified")
	c.Author.IsCreator, _ = parser.BoolAt(cep, "/author/isCreator")
	c.Author.IsArtist, _ = parser.BoolAt(cep, cepKey(cep, "isArtist"))
	if lvl, ok := parser.UintAt(cep, "/properties/replyLevel"); ok {
		c.ReplyLevel = uint32(lvl)
	}
	return c
}

func cepKey(_ any, k string) string { return "/author/" + k }

func threadReplyMap(resp any) map[string]string {
	m := map[string]string{}
	endpoints, ok := parser.ArrAt(resp, "onResponseReceivedEndpoints")
	if !ok {
		return m
	}
	for _, ep := range endpoints {
		var items []any
		if cmd, ok := parser.Get(ep, "reloadContinuationItemsCommand"); ok {
			items, _ = parser.ArrAt(cmd, "continuationItems")
		}
		if items == nil {
			if act, ok := parser.Get(ep, "appendContinuationItemsAction"); ok {
				items, _ = parser.ArrAt(act, "continuationItems")
			}
		}
		for _, item := range items {
			ctr, ok := parser.Get(item, "commentThreadRenderer")
			if !ok {
				continue
			}
			key := parser.StringAt(ctr, "/commentViewModel/commentViewModel/commentKey")
			if key == "" {
				continue
			}
			if tok, ok := repliesToken(ctr); ok {
				m[key] = tok
			}
		}
	}
	return m
}

func repliesToken(ctr any) (string, bool) {
	sub, ok := parser.ArrAt(ctr, "/replies/commentRepliesRenderer/subThreads")
	if !ok {
		return "", false
	}
	for _, st := range sub {
		if tok, ok := parser.StrAt(st, "/continuationItemRenderer/continuationEndpoint/continuationCommand/token"); ok {
			return tok, true
		}
	}
	return "", false
}

func extractContinuationToken(item any) string {
	cir, ok := parser.Get(item, "continuationItemRenderer")
	if !ok {
		return ""
	}
	if tok, ok := parser.StrAt(cir, "/continuationEndpoint/continuationCommand/token"); ok {
		return tok
	}
	if tok, ok := parser.StrAt(cir, "/button/buttonRenderer/command/continuationCommand/token"); ok {
		return tok
	}
	return ""
}

func parseSortFilters(hdr any) []CommentSortFilter {
	items, ok := parser.ArrAt(hdr, "/sortMenu/sortFilterSubMenuRenderer/subMenuItems")
	if !ok {
		return nil
	}
	var out []CommentSortFilter
	for _, item := range items {
		title, ok := parser.StrAt(item, "title")
		if !ok {
			continue
		}
		token, _ := parser.StrAt(item, "/continuation/reloadContinuationData/continuation")
		selected, _ := parser.BoolAt(item, "selected")
		out = append(out, CommentSortFilter{
			Title: title, Selected: selected, ContinuationToken: token,
			Subtitle: parser.StringAt(item, "subtitle"),
		})
	}
	return out
}
