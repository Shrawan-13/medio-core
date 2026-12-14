package ytmusic

import (
	"context"
	"strings"

	"github.com/TeamShryne/medio-core/parser"
)

// LikeStatus is a rating applied to a song/playlist/album/podcast.
type LikeStatus int

const (
	// Like adds a like (saves to Liked songs / library).
	Like LikeStatus = iota
	// Dislike adds a dislike.
	Dislike
	// Indifferent removes any rating.
	Indifferent
)

func (s LikeStatus) String() string {
	switch s {
	case Like:
		return "like"
	case Dislike:
		return "dislike"
	case Indifferent:
		return "removelike"
	default:
		return "unknown"
	}
}

func likeEndpoint(status LikeStatus) string {
	switch status {
	case Like:
		return "like/like"
	case Dislike:
		return "like/dislike"
	default:
		return "like/removelike"
	}
}

// MutationResult is the raw response of a mutation call (usually an
// acknowledgment with feedback tokens; Raw preserves everything).
type MutationResult struct {
	Raw []byte
	// FeedbackTokens are onResponseReceivedEndpoints feedback strings,
	// when the server sends them (e.g. "Added to Liked songs").
	FeedbackTokens []string
}

func mutationResult(tok doToken) *MutationResult {
	mr := &MutationResult{Raw: tok.Raw}
	var walk func(v any)
	walk = func(v any) {
		switch node := v.(type) {
		case map[string]any:
			for k, x := range node {
				if k == "feedbackToken" {
					if s, ok := x.(string); ok {
						mr.FeedbackTokens = append(mr.FeedbackTokens, s)
					}
				}
				walk(x)
			}
		case []any:
			for _, x := range node {
				walk(x)
			}
		}
	}
	walk(tok.JSON)
	return mr
}

// RateSong likes/dislikes/unlikes a song (videoId).
func (c *Client) RateSong(ctx context.Context, videoID string, status LikeStatus) (*MutationResult, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(videoID) == "" {
		return nil, InvalidArg("empty videoId")
	}
	tok, err := c.do(ctx, likeEndpoint(status), map[string]any{
		"target": map[string]any{"videoId": videoID},
	}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return mutationResult(tok), nil
}

// RatePlaylist saves/removes a playlist, album (OLAK… id), or podcast
// (MPSP…/PLE… id) to/from the library.
func (c *Client) RatePlaylist(ctx context.Context, playlistID string, status LikeStatus) (*MutationResult, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(playlistID) == "" {
		return nil, InvalidArg("empty playlistId")
	}
	tok, err := c.do(ctx, likeEndpoint(status), map[string]any{
		"target": map[string]any{"playlistId": playlistID},
	}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return mutationResult(tok), nil
}

// Subscribe subscribes to artist/channel ids (UC…).
func (c *Client) Subscribe(ctx context.Context, channelIDs ...string) (*MutationResult, error) {
	return c.subscribe(ctx, "subscription/subscribe", channelIDs)
}

// Unsubscribe removes subscriptions to artist/channel ids (UC…).
func (c *Client) Unsubscribe(ctx context.Context, channelIDs ...string) (*MutationResult, error) {
	return c.subscribe(ctx, "subscription/unsubscribe", channelIDs)
}

func (c *Client) subscribe(ctx context.Context, endpoint string, ids []string) (*MutationResult, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	clean := make([]string, 0, len(ids))
	for _, id := range ids {
		if n := NormalizeArtistID(id); n != "" {
			clean = append(clean, n)
		}
	}
	if len(clean) == 0 {
		return nil, InvalidArg("no valid channel ids")
	}
	arr := make([]any, len(clean))
	for i, id := range clean {
		arr[i] = id
	}
	tok, err := c.do(ctx, endpoint, map[string]any{"channelIds": arr}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return mutationResult(tok), nil
}

// CreatePlaylist creates an owned playlist and returns its playlistId.
// privacy is "PRIVATE" (default) or "PUBLIC"/"UNLISTED" as the server
// accepts; empty means PRIVATE.
func (c *Client) CreatePlaylist(ctx context.Context, title, description, privacy string) (string, *MutationResult, error) {
	if err := c.RequireAuth(); err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(title) == "" {
		return "", nil, InvalidArg("empty playlist title")
	}
	if privacy == "" {
		privacy = "PRIVATE"
	}
	body := map[string]any{"title": title, "description": description, "privacyStatus": privacy}
	tok, err := c.do(ctx, "playlist/create", body, requestOptions{})
	if err != nil {
		return "", nil, err
	}
	id, _ := parser.StrAt(tok.JSON, "playlistId")
	if id == "" {
		return "", mutationResult(tok), MissingField("playlistId")
	}
	return id, mutationResult(tok), nil
}

// EditPlaylist renames/re-describes an owned playlist.
func (c *Client) EditPlaylist(ctx context.Context, playlistID, title, description string) (*MutationResult, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	body := map[string]any{"playlistId": playlistID}
	if title != "" {
		body["title"] = title
	}
	if description != "" {
		body["description"] = description
	}
	tok, err := c.do(ctx, "playlist/change_details", body, requestOptions{})
	if err != nil {
		return nil, err
	}
	return mutationResult(tok), nil
}

// DeletePlaylist deletes an owned playlist.
func (c *Client) DeletePlaylist(ctx context.Context, playlistID string) (*MutationResult, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	tok, err := c.do(ctx, "playlist/delete", map[string]any{"playlistId": playlistID}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return mutationResult(tok), nil
}

// AddToPlaylist adds one video to an owned playlist.
func (c *Client) AddToPlaylist(ctx context.Context, playlistID, videoID string) (*MutationResult, error) {
	return c.AddManyToPlaylist(ctx, playlistID, []string{videoID})
}

// AddManyToPlaylist adds videos to an owned playlist.
func (c *Client) AddManyToPlaylist(ctx context.Context, playlistID string, videoIDs []string) (*MutationResult, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	if len(videoIDs) == 0 {
		return nil, InvalidArg("no videoIds")
	}
	actions := make([]any, 0, len(videoIDs))
	for _, vid := range videoIDs {
		actions = append(actions, map[string]any{"action": "ACTION_ADD_VIDEO", "addedVideoId": vid})
	}
	tok, err := c.do(ctx, "browse/edit_playlist", map[string]any{
		"playlistId": playlistID, "actions": actions,
	}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return mutationResult(tok), nil
}

// RemoveFromPlaylist removes a video from an owned playlist. setVideoID
// comes from Item.SetVideoID on the playlist page.
func (c *Client) RemoveFromPlaylist(ctx context.Context, playlistID, setVideoID, videoID string) (*MutationResult, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	if setVideoID == "" || videoID == "" {
		return nil, InvalidArg("setVideoId and videoId are required")
	}
	tok, err := c.do(ctx, "browse/edit_playlist", map[string]any{
		"playlistId": playlistID,
		"actions": []any{map[string]any{
			"action": "ACTION_REMOVE_VIDEO", "setVideoId": setVideoID, "removedVideoId": videoID,
		}},
	}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return mutationResult(tok), nil
}

// MoveInPlaylist reorders an item: moves setVideoID to just before/after
// the item identified by targetSetVideoID.
func (c *Client) MoveInPlaylist(ctx context.Context, playlistID, setVideoID, targetSetVideoID string, before bool) (*MutationResult, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	action := "ACTION_MOVE_VIDEO_AFTER"
	if before {
		action = "ACTION_MOVE_VIDEO_BEFORE"
	}
	tok, err := c.do(ctx, "browse/edit_playlist", map[string]any{
		"playlistId": playlistID,
		"actions": []any{map[string]any{
			"action": action, "setVideoId": setVideoID, "movedSetVideoId": setVideoID, "targetSetVideoId": targetSetVideoID,
		}},
	}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return mutationResult(tok), nil
}

// LibraryStatus is an edit_song_library_status status value.
type LibraryStatus string

const (
	// LibraryAdd adds a song to the library (Liked songs).
	LibraryAdd LibraryStatus = "ACTION_ADD_LIST_ITEM"
	// LibraryRemove removes it.
	LibraryRemove LibraryStatus = "ACTION_REMOVE_LIST_ITEM"
)

// EditSongLibraryStatus adds/removes a song from the library by videoId.
// NOTE: auth-only endpoint shape (best-known from ytmusicapi); verify
// against a logged-in capture before relying on it in production.
func (c *Client) EditSongLibraryStatus(ctx context.Context, videoID string, status LibraryStatus) (*MutationResult, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	tok, err := c.do(ctx, "library/edit_song_library_status", map[string]any{
		"videoId": videoID, "status": string(status),
	}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return mutationResult(tok), nil
}

// RemoveFromHistory removes history entries by video id.
func (c *Client) RemoveFromHistory(ctx context.Context, videoIDs ...string) (*MutationResult, error) {
	if err := c.RequireAuth(); err != nil {
		return nil, err
	}
	if len(videoIDs) == 0 {
		return nil, InvalidArg("no videoIds")
	}
	arr := make([]any, len(videoIDs))
	for i, v := range videoIDs {
		arr[i] = v
	}
	tok, err := c.do(ctx, "history/remove_history", map[string]any{"ids": arr}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return mutationResult(tok), nil
}
