# medio-core on Android

Complete YouTube Music metadata core (catalog, search, podcasts,
library, mutations) written in Go, bound for Android with
[gomobile](https://pkg.go.dev/golang.org/x/mobile/cmd/gomobile).

## Get the AAR

Download `medio.aar` from the [latest release](https://github.com/TeamShryne/medio-core/releases),
drop it in `app/libs/`, and wire it up:

```kotlin
// app/build.gradle.kts
dependencies {
    implementation(files("libs/medio.aar"))
}
```

Releases are built by GitHub Actions for **all Android ABIs**
(`arm64-v8a`, `armeabi-v7a`, `x86_64`, `x86`) at `androidapi 24`. No
other runtime dependencies — the Go runtime is statically linked.

## Usage

One `Session` per process. Every call returns a **JSON string**
(lossless: identical shape to the Go structs in `../types.go`) and
throws on a Go error. Call from a background dispatcher/coroutine.

```kotlin
import ytmusic.Session
import ytmusic.Ytmusic
import org.json.JSONObject

val session: Session = Ytmusic.newSessionWithLocale("en", "IN")
session.bootstrap() // mints visitorData + refreshes client version

// Home (params "" = default feed; chip BrowseParams switches chips)
val home = JSONObject(session.home(""))
val sections = home.getJSONArray("Sections")

// Search all scopes; page with the query-token continuation
val songs = JSONObject(session.search("arijit singh", Ytmusic.SearchParamSongs))
var token = songs.optString("Continuation")
var itct = songs.optString("ContinuationItct")
val page2 = JSONObject(session.searchNext(token, itct))

// Detail pages
val artist = JSONObject(session.artist("UCDxKh1gFWeYsqePvgVzmPoQ"))
val album = JSONObject(session.album("MPREb_LRyvIPGcPKM"))
val playlist = JSONObject(session.playlist("VLLM")) // Liked Music
val episode = JSONObject(session.episode("8N4W9qb-IMw"))

// Watch queue (metadata only — resolve streams with your own backend)
val watch = JSONObject(session.watch("i1o1p_DD6TU", "RDAMVMi1o1p_DD6TU"))
val lyrics = session.lyrics(watch.getString("LyricsBrowseID")) // may throw = no lyrics
val comments = JSONObject(session.comments(watch.getString("CommentsContinuation")))

// Charts by ISO country code ("ZZ" = Global)
val charts = JSONObject(session.charts("ZZ"))
```

### Binding API at a glance

| Area | Java/Kotlin methods |
|---|---|
| Identity | `session.bootstrap()`, `visitorData()`, `setVisitorData()`, `clientVersion()`, `loggedIn()` |
| Catalog | `home(params)`, `explore()`, `newReleases()`, `charts(countryCode)`, `moods()`, `moodCategory(params)`, `podcasts()`, `podcastShow(id)`, `episode(id)`, `browse(browseId, params)`, `browseNext(token)` |
| Search | `search(query, filter)`, `searchNext(token, itct)`, `suggestions(input)` |
| Detail | `artist(id)`, `artistSection(browseId, params)`, `album(id)`, `playlist(id)`, `channel(id, params)` |
| Watch | `watch(videoId, playlistId)`, `watchNext(token)`, `lyrics(browseId)`, `comments(token)` |
| Library | `library(section)` — `playlists/songs/albums/artists/subscriptions/history/landing/uploads-songs/uploads-albums/downloads` or any browseId |
| Account | `account()` |
| Mutations | `rateSong(videoId, status)`, `ratePlaylist(playlistId, status)`, `subscribe(ids)`, `unsubscribe(ids)`, `createPlaylist(...)`, `editPlaylist(...)`, `deletePlaylist(...)`, `addToPlaylist(playlistId, videoIds)`, `removeFromPlaylist(...)`, `moveInPlaylist(...)` — list args are **newline-joined** |
| Statics | `Ytmusic.normalizeAlbumID/PlaylistID/ShowID/ArtistID/EpisodeID(...)`, `Ytmusic.discographyID(...)`, `Ytmusic.SearchParam*` constants |

Mutations take the same id forms as the Go library: albums save by
`OLAK…` playlist id, podcasts by bare `PLE…`, playlists by VL-stripped
id; remove/move need `SetVideoID` from the playlist page JSON.

### JSON shapes

Fields are PascalCase Go names (`Title`, `VideoID`, `BrowseID`,
`Thumbnails: [{URL, Width, Height}]`, …) — see `../types.go` in the
repo for the authoritative schema. Per-item `Raw` nodes are preserved;
only the duplicated top-level `Page.Raw` is stripped. Decode with
`org.json`, Gson, or kotlinx.serialization (`@SerialName` per field).

## Login

No username/password flow exists for InnerTube. Collect credentials
in-app and hand them over:

```kotlin
session.setCookieHeader("SAPISID=…; SID=…; __Secure-3PAPISID=…")
// or from a cookies.txt export:
session.setCookiesText(text)
```

`CookieAuth` derives the `SAPISIDHASH` family per request. Store the
cookie header in encrypted prefs / Keystore — SAPISID cookies rotate.

## Building the AAR yourself

```bash
make deps      # records the gobind tool dependency (once)
make bindings  # Java bindings only (no NDK) -> build/java/
make aar       # full AAR -> build/medio.aar (all ABIs, androidapi 24)
```

Requires Go 1.26+, JDK 17, and Android SDK/NDK
(`ANDROID_HOME`, NDK 27.0.12077973 by default; override `NDK_VERSION`).
Releases are normally built by `.github/workflows/release.yml` on
`v*` tags — the repo never builds the AAR on a developer machine.
