# Coverage matrix

Every YT Music web surface, its wire mechanism, and how this library
verifies it. Method: the web client was driven in a real browser
(LibreWolf via `../projects/browser-use`) with fetch/XHR recording;
each page's actual `youtubei/v1/*` requests (decoded) and responses
were captured and compared against the parsers. Live tests
(`-tags live`) re-run the anonymous surface against the real API.

Status key: **LIVE** = verified against music.youtube.com today ·
**FIXTURE** = verified against a recorded response ·
**AUTH** = implemented from proven wire shapes, needs a logged-in
session to verify end-to-end (no Google session was available in the
audit browser) · **OUT** = deliberately out of scope.

## Catalog (anonymous-capable)

| Surface | Endpoint / browseId | Pagination | Status |
|---|---|---|---|
| Home | `browse FEmusic_home` | sectionList continuation (body): `BrowseContinuation` / `Pager` | LIVE |
| Home mood/Podcasts chips | chip params from response (`Chip.BrowseParams`) → `HomeWithParams` | per-chip page + continuation | LIVE (every chip opened) |
| Explore | `browse FEmusic_explore` | — (nav tiles `musicNavigationButtonRenderer` parsed) | LIVE |
| Explore → New releases | `FEmusic_new_releases` | — | LIVE |
| Explore sections "More" | `Section.ViewAll` (browseId+params) → `Browse` | shelf continuations | LIVE |
| Charts | `FEmusic_charts` + params `sgYP…explore` | — | LIVE |
| Charts country switch | form browse: `formData.selectedValues=["ZZ"]` (ISO codes decoded from `formItemEntityKey`) → `ChartsForCountry` | — | LIVE (Global verified; code list 69) |
| Charts sections | Video charts / Languages / Top artists carousels, `musicCustomIndexColumnRenderer` ranks (rank, icon, a11y label) | — | LIVE |
| Moods & genres index | `FEmusic_moods_and_genres`; tiles are nav-buttons with category params | — | LIVE (50 tiles) |
| Mood/genre category | `FEmusic_moods_and_genres_category` + tile params → `MoodCategory` | shelf continuations | LIVE |
| Podcasts hub | `FEmusic_non_music_audio` | section continuations | LIVE (230 items page 1) |
| Podcast show | `MPSP…` (`NormalizeShowID` from PLE…) | episodes continuation | LIVE + FIXTURE |
| Podcast episode page | `browse MPED<videoId>` (`Client.Episode`, accepts videoId/MPED/`/podcast/<id>`): responsive header (show strapline, views/age, duration, playback progress %) + description shelf with parsed chapters (timestamp runs → seconds + title) | shelf continuations via show page | LIVE + FIXTURE (web: `/podcast/<videoId>`, click from show page) |
| Search — All | `search` unfiltered: card-shelf top result + `itemSectionRenderer` rows | query-token continuation + itct | LIVE |
| Search — Songs/Videos/Albums/Artists/Featured playlists/Community playlists/Profiles/Episodes/Podcasts | `search` + per-scope params (constants + fresh chips from response) | query-token (`ctoken/continuation/type=next/itct`) | LIVE (all 9 + paging + dedupe pager) |
| Search suggestions | `music/get_search_suggestions` | — | LIVE |
| Artist page | `browse UC…`: immersive header (subs, monthly audience, channelId), Top songs shelf, sections | top-songs shelf continuation + bottom ViewAll | LIVE |
| Artist sections (Albums, Singles & EPs, Videos, Live, Featured on, Playlists by…, Fans also like, About) | `Section.ViewAll` (title-run / More-button endpoints) → `ArtistSection` | `sectionListContinuation` / grid continuations (`continuationContents`) | LIVE (Albums sub-page + combined discography `MPAD<UC>`) |
| Album | `browse MPREb_…` (responsive header + track shelf + related secondaryContents) | track-shelf continuation | LIVE + FIXTURE |
| Album-as-playlist | `OLAK5uy_…` via playlist path | appendContinuationItemsAction | LIVE |
| Playlist | `VL…`/`OLAK…`/`PL…`/`RD…` normalized | shelf continuation → `appendContinuationItemsAction` harvest | LIVE (page 2 verified) |
| Channel (user profile) | `browse UC…` + params from Profiles results → `Channel` | generic | FIXTURE-shape (generic walker) |
| Watch — queue | `next` {videoId, playlistId, params wAEB, tunerSetting} → panel items, isInfinite, radio continuation | `playlistPanelContinuation` | LIVE |
| Watch — Lyrics tab | `MPLYt_…` browse → description shelf | — | AUTH shape handled (description shelf, both nestings); anonymous returns `MissingField` by design — verify logged-in |
| Watch — Related tab | `MPTRt_…` browse | generic | LIVE |
| Watch — Comments tab | comments continuation token from tab → `next` | reload/append slots; sort filters (Top/Newest… tokens from header); replies tokens per thread | LIVE (page 1+2, sorts listed, replies fetched) |
| Song credits | menu "View song credits" browse id (`Item.CreditsBrowseID`) → `Browse` | generic | FIXTURE-shape (generic walker) |
| Radio/Mix from any row | menu nested `watchPlaylistEndpoint` (`Item.RadioPlaylistID`) → `Playlist` | generic | LIVE-shape (menu fully parsed; ids asserted in fixtures) |

## Library & account (login required — all return `KindAuth` anonymously)

| Surface | browseId / endpoint | Status |
|---|---|---|
| Library landing | `FEmusic_library_landing` | AUTH (generic walker; tiles parse like explore grids) |
| Playlists | `FEmusic_liked_playlists` | AUTH + FIXTURE (synthetic: New-playlist card filtered) |
| Liked songs | `FEmusic_liked_videos` | AUTH + FIXTURE (synthetic: Shuffle-all row filtered) |
| Liked albums | `FEmusic_liked_albums` | AUTH + FIXTURE (empty-state synthetic) |
| Library artists | `FEmusic_library_corpus_track_artists` | AUTH |
| Subscriptions | `FEmusic_library_corpus_artists` | AUTH |
| History | `FEmusic_history` | AUTH + FIXTURE (synthetic parse) |
| Uploads (songs/albums) | `FEmusic_library_upload_songs/albums` | AUTH (generic) |
| Downloads | `FEmusic_downloads` (best-known id; account-dependent payload) | AUTH — **verify id with a logged-in capture** |
| Liked videos variant | `FEmusic_liked_videos_recent` constant exported | AUTH — verify |
| Account menu | `account/account_menu` → name/handle/avatar/channel | AUTH + FIXTURE (synthetic parse) |
| Any other library surface | `LibraryBrowse(browseID)` escape hatch | AUTH (generic) |

## Mutations (login required)

| Operation | Endpoint | Status |
|---|---|---|
| Like/dislike/unlike song | `like/like|dislike|removelike` {target.videoId} | AUTH (proven shapes from `terminal_music/ytm`) |
| Save/remove playlist·album·podcast | same, {target.playlistId} | AUTH |
| Subscribe/unsubscribe | `subscription/subscribe|unsubscribe` {channelIds} | AUTH |
| Create playlist | `playlist/create` → playlistId | AUTH |
| Edit playlist details | `playlist/change_details` | AUTH |
| Delete playlist | `playlist/delete` | AUTH |
| Add/remove/move items | `browse/edit_playlist` ACTION_ADD_VIDEO / REMOVE (setVideoId) / MOVE_BEFORE·AFTER | AUTH |
| Song library status | `library/edit_song_library_status` | AUTH — **best-known shape, verify with logged-in capture** |
| Remove history | `history/remove_history` {ids} | AUTH |

## Out of scope

- Stream URL resolution / playback (by design — compose with your player).
- Google password login (no supported flow; see README → Login for the
  three supported credential strategies).
- `player` endpoint responses (not metadata surfaces; ignored).

## Known unverified edges (honest list)

1. **Lyrics logged-in** — shape handled, anonymous capture only shows
   the "not available" message. One logged-in capture closes this.
2. **Downloads / liked-videos browseIds** — account-dependent; verify
   with a logged-in capture, `LibraryBrowse` covers misses meanwhile.
3. **`lockupViewModel` rows** — not emitted by the music web client in
   Dec 2026 captures; a best-effort parser ships, unknown renderers
   remain lossless in `Section.Raw`.
4. **Client version bootstrap** picks the longest embedded version
   string; both observed values work against the live API.
