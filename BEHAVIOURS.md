# Upstream behaviours

Things YouTube Music does that look like bugs but are load-bearing.
Recorded so future code does not "fix" them by accident. (Inherited
from the Mediyo/terminal_music research lineage, re-verified live
2026-12 where noted.)

## Continuations are position hints, not snapshots

Replaying a search/browse continuation token does **not** reliably
return the same page — the same token can return overlapping items in
a different order. Consequences baked into this library:

- `Pager` dedupes by videoId → browseId → category+title.
- You cannot re-fetch "page N" after the fact; cache pages as they arrive.
- A token is bound to the visitor identity that minted it. Rotating
  `visitorData` (or switching accounts) invalidates outstanding
  tokens. `SetVisitorData` is for recovery, not routine use.

## Search continuations travel in the URL, not the body

Filtered-search paging sends `?ctoken=…&continuation=…&type=next&itct=…`
with the token verbatim in the query and only `context` in the body
(verified in browser captures). `SearchContinuation` reproduces this;
`BrowseContinuation` (body tokens) is for browse/watch shelves. The
`itct` (clickTrackingParams paired with the token) is easy to drop —
it is preserved on `SearchPage.ContinuationItct` / `Section.ContinuationItct`.

## Section-list tokens ≠ track-shelf tokens

Album/playlist pages carry a `sectionListRenderer`-level continuation
that paginates *carousel sections* (related shelves), not tracks.
Using it as the track continuation makes small playlists look
paginated and loads carousel items as tracks. Track paging uses the
track shelf's own token (`DiscographyView.Continuation`) — and on
playlist pages that arrives via `appendContinuationItemsAction`, not
`continuationContents`. Home is the opposite: its page-level token
*is* section pagination (`Page.Continuation`).

## Lyrics require authentication (usually)

Anonymous `WEB_REMIX` requests usually get no Lyrics tab, or a
"Lyrics not available" `messageRenderer`. `Lyrics()` surfaces that as
`MissingField("lyrics description")` — treat it as "no lyrics", not a
failure. Gate on `WatchPage.LyricsBrowseID != ""` first (best-effort
either way).

## Charts country selection is a form, not a param

Every option in the charts country menu carries the *same* browse
params; the selected country travels as
`formData.selectedValues: ["<ISO>"]` (`"ZZ"` = Global), and the ISO
code is embedded in each option's `formItemEntityKey`. The selected
option is the only one *without* a `selectedCommand` (`selectedIcon`
is present on all options — do not key off it). `ChartsForCountry`
handles all of this; `ChartOption.Code` exposes the codes.

## Library grid asymmetries

- `ParseLibraryPlaylists`-style paths drop the "New playlist" card
  (its endpoint is not a browseEndpoint). `LibraryArtists` keeps the
  lenient path: on grid payloads the card can survive in `Items` —
  filter on `BrowseID` when rendering. Kept deliberately (upstream parity).
- The liked-songs shelf's first row can be a "Shuffle all" header
  (icon-badge thumbnail, no video). Dropped from `LibraryPage.Items`
  for songs; always present in `Page.Raw`.

## Classification: structural first, localized label last

`Item.Category` derives from endpoint structure (page type, music
video type, id prefixes `MPREb_`/`MPSP`/`VL`) before falling back to
the subtitle's leading word ("Song", "Album"…), which is localized
and breaks under a non-English `hl`. Podcasts/episodes/community
playlists often have *no* category word at all.

Two conflations to avoid:

- `MUSIC_PAGE_TYPE_USER_CHANNEL` and `MUSIC_PAGE_TYPE_ARTIST` both use
  `UC…` ids. Channel rows credit the uploader (`Item.Channel`); the
  display artist name is still kept in `Item.Artists` (without id).
- Official videos (`MUSIC_VIDEO_TYPE_OMV`) credit the artist and have
  no uploader channel; user uploads credit the channel. Check
  `Item.Channel == nil` to tell them apart.

## Subtitle decomposition edge cases

- Multi-artist runs arrive as separate linked runs joined by bare
  separators (`" & "`, `", "`). `parseSubtitle` flushes per linked
  run so three artists stay three `Ref`s, not one merged string.
- A bare (unlinked) subtitle segment becomes `Year` (4-digit) or the
  first `Info` only; later unlinked segments are dropped. Linked runs
  are unaffected. Duration-shaped segments (`"4:57"`) become
  `Item.Duration`.
- Queue bylines: artists come only from linked `UC` runs. Rows that
  link only an upload channel legitimately yield no artist id — fall
  back to album/title in UI.

## Where ids actually live

Some fields exist *only* in the overflow menu: album id on rows whose
subtitle omits it, "View song credits", and the radio/mix playlist
nested in `watchPlaylistEndpoint`. Use `Item.AlbumIDFromMenu()`,
`Item.CreditsBrowseID()`, `Item.RadioPlaylistID()` — all menus are
fully retained in `Item.Menu` regardless.

## Thumbnails are ladders

`Thumbnails` keeps every size smallest-first as sent (usually). Use
`BestThumbnail(thumbs)` / `Item.BestThumbnailURL()` for the widest;
never assume a fixed index.
