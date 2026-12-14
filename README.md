# ytmusic — a complete YouTube Music metadata library for Go

A metadata + library client for YouTube Music's InnerTube API (`WEB_REMIX`),
built by auditing the live web client page-by-page. It covers **every
surface**: home (incl. mood chips), explore, new releases, charts (all
countries), moods & genres, podcasts, search (all 10 scopes incl. All,
suggestions, query-style continuations), artist pages + every discography
sub-page, albums, playlists, podcast shows/episodes, the watch queue
(Up Next / Lyrics / Related / Comments tabs, replies, sort orders), the
full library (landing, playlists, liked songs/albums, artists,
subscriptions, history, uploads, downloads), account info, and the
write mutations (like/dislike, subscribe, playlist CRUD, add/remove/move,
library status, history removal).

**Not playback:** this library never resolves stream URLs. It composes
with whatever player backend you choose (mpv, ExoPlayer, …) — give it a
videoId and it gives you everything except the audio.

Design rules:

- **Nothing is dropped.** Every parsed `Item` retains all flex columns
  as runs, the full artwork ladder, badges, the complete overflow menu,
  and `Raw` — the untouched JSON node. `Page.Raw` keeps the whole
  response. Fields added upstream tomorrow are reachable today.
- **No hardcoded filter params where the server sends them.** Search
  chips, home chips, chart countries, mood tiles, and section "More"
  targets are all read from responses. The nine search-scope params are
  captured constants *and* available fresh from any response's chips.
- **Generic first, typed second.** `Browse(browseID, params)` parses any
  page into `*Page` (header → chips → sections → items → continuations).
  Typed views (`Album()`, `Artist()`, `Charts()`, …) sit on top. A new
  upstream surface works through `Browse` before it gets a typed wrapper.
- **Continuations are first-class**, in both wire styles the server
  uses: body tokens (most shelves) and URL query tokens (search), with
  their paired `itct` click-tracking tokens. `Pager` dedupes by
  videoId/browseId/category+title because tokens are position hints,
  not snapshots — replaying one can reorder results.
- **Zero dependencies, stdlib only.** One module, no cgo. Usable from
  desktop, server, TUI, WASM, and (pure-Go HTTP) mobile builds.

## Quickstart

```go
package main

import (
	"context"
	"fmt"
	"log"

	ytmusic "github.com/TeamShryne/medio-core"
)

func main() {
	c := ytmusic.NewClient(ytmusic.Config{}) // anonymous; bootstraps visitorData + client version

	// Search songs
	sp, err := c.Search(context.Background(), "arijit singh", ytmusic.SearchParamSongs)
	if err != nil { log.Fatal(err) }
	for _, it := range sp.Items {
		fmt.Println(it.Title, it.VideoID, it.ArtistNames(), it.Duration)
	}

	// Page through with the query-style continuation
	if sp.Continuation != "" {
		p2, _ := c.SearchContinuation(context.Background(), sp.Continuation, sp.ContinuationItct)
		_ = p2
	}

	// Or drain a whole result set with dedupe
	pager := c.NewSearchPagerParams("arijit singh", ytmusic.SearchParamSongs)
	pager.MaxPages = 5
	all, _ := pager.All(context.Background())
	fmt.Println(len(all), "unique songs")
}
```

More surfaces:

```go
home, _ := c.Home(ctx)                          // chips carry per-mood browse params
mood, _ := c.HomeWithParams(ctx, home.Chips[1].BrowseParams)
charts, _ := c.Charts(ctx)                      // + 69 country options (Code: "IN", "ZZ"=Global…)
global, _ := c.ChartsForCountry(ctx, "ZZ")
moods, _ := c.MoodsAndGenres(ctx)               // tiles carry BrowseParams
cat, _ := c.MoodCategory(ctx, moods.Items[0].BrowseParams)
artist, _ := c.Artist(ctx, "UCDxKh1gFWeYsqePvgVzmPoQ")
albums, _ := c.ArtistSection(ctx, artist.Sections[0].ViewAll.BrowseID, artist.Sections[0].ViewAll.Params)
album, _ := c.Album(ctx, "MPREb_LRyvIPGcPKM")   // album.Tracks, album.Related
watch, _ := c.Next(ctx, "i1o1p_DD6TU", ytmusic.NextOptions{PlaylistID: "RDAMVMi1o1p_DD6TU"})
lyrics, _ := c.Lyrics(ctx, watch.LyricsBrowseID)         // anon: usually a clean MissingField error
comments, _ := c.Comments(ctx, watch.CommentsContinuation)
```

## Login

There is no supported username/password flow for InnerTube, and this
library does not fake one. Three credential strategies are supported:

1. **Browser cookies (most faithful).** Sign in at music.youtube.com,
   copy the `Cookie` header from devtools (or export `cookies.txt`),
   then:

   ```go
   auth, _ := ytmusic.ParseCookiesFile(string(bytes)) // Netscape cookies.txt
   // or: auth := &ytmusic.CookieAuth{CookieHeader: "SAPISID=…; SID=…; …"}
   c := ytmusic.NewClient(ytmusic.Config{Auth: auth})
   ```

   `CookieAuth` reproduces the current web client's auth exactly: the
   full cookie header plus `SAPISIDHASH` / `SAPISID1PHASH` /
   `SAPISID3PHASH` (SHA1 of `"<ts> <cookie> <origin>"`, space-joined,
   computed fresh per request). Persist the cookie header in your app's
   secret store; SAPISID cookies rotate, so expect to re-export
   periodically — `LoggedIn()` only checks presence.

2. **Verbatim Authorization header.** Copy the `Authorization` header
   from a browser request and pass `&HeaderAuth{Authorization: …, CookieHeader: …}`.
   Immune to upstream format changes because you control the value.

3. **OAuth bearer token.** `&TokenAuth{AccessToken: …, Refresh: func(ctx) (string, error) {…}}`
   for apps running their own OAuth flow. The client refreshes once on
   a 401 and retries.

Anonymous access works for the whole catalog surface. Library reads and
**all mutations** return a `KindAuth` error (`IsAuth(err)`) when no
credentials are configured — explicit instead of an opaque server error.

## Probe CLI

```bash
go run ./cmd/probe home
go run ./cmd/probe search "arijit singh" songs
go run ./cmd/probe artist UCDxKh1gFWeYsqePvgVzmPoQ
go run ./cmd/probe charts Global
go run ./cmd/probe watch i1o1p_DD6TU RDAMVMi1o1p_DD6TU
YTM_COOKIE_FILE=cookies.txt go run ./cmd/probe library playlists
```

## Tests

```bash
go test ./...                        # offline fixture tests (recorded responses)
go test -tags live -run TestLive ./...  # live anonymous smoke tests against music.youtube.com
```

Fixtures under `testdata/fixtures/` are real responses captured from
the web client (visitor data stripped). Regenerate deliberately and
review the diff — a layout change upstream should show up as a test
diff, not a silently missing field.

## Layout

```
*.go            package ytmusic — Client, auth, transport, typed endpoints, parsers
parser/         generic InnerTube JSON walker + endpoint decoding (public, reusable)
cmd/probe/      CLI exerciser for every surface
testdata/       recorded response fixtures
COVERAGE.md     surface-by-surface completeness matrix + verification status
BEHAVIOURS.md   upstream quirks that look like bugs but are load-bearing
live_test.go    -tags live suite (excluded from default runs)
```

See [COVERAGE.md](COVERAGE.md) for exactly what is verified live,
verified by fixture, implemented-but-auth-gated, and out of scope.

## Web UI (test harness)

A local web front-end over this library — every surface above is
clickable: Home (+chips), Explore, New releases, Charts (country
picker), Moods & Genres, Podcasts, Search (all filters, suggestions,
paging), Artist/Album/Playlist/Podcast/Channel pages, Watch (queue,
Lyrics/Related/Comments tabs, replies, sort orders), Library (all
sections + login), and mutations (like, subscribe, save, create/delete
playlist, add-to-playlist). No playback — metadata only, by design.

```bash
# one-time: build the frontend (pnpm), then run the embedded server
pnpm --prefix web install
pnpm --prefix web build            # outputs to cmd/webui/dist (embedded)
go run ./cmd/webui                 # http://localhost:8080

# dev mode (hot reload): server + vite proxy
go run ./cmd/webui &               # :8080 API
pnpm --prefix web dev              # :5173 UI

# logged-in from the start:
YTM_COOKIE_FILE=cookies.txt go run ./cmd/webui
# or paste cookies in the Library page's connect form at runtime.
```

Stack: Go stdlib HTTP server (`cmd/webui`, zero new Go deps) serving
JSON at `/api/*` + the embedded SPA; React 19 + Vite + TypeScript +
lucide icons, dark YT-Music-like theme, collapsible icon sidebar
(toggle persists; auto-collapses ≤760px with hover tooltips).

## Android

A gomobile binding lives in [`android/`](android/README.md): one
`Session` handle, every feature above as JSON-returning methods
(catalog, search, library, mutations — all lossless). Releases publish
an all-ABI `medio.aar` built by GitHub Actions; see
`.github/workflows/release.yml`.
