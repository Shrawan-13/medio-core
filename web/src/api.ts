// API client + wire types. Field names are PascalCase because the Go
// structs marshal with their Go names (no json tags in the library).

export interface Thumbnail { URL: string; Width: number; Height: number }
export interface Ref { Name: string; ID: string; PageType?: string; Params?: string }
export interface Run { Text: string; BrowseID?: string; PageType?: string; VideoID?: string; PlaylistID?: string }
export interface MenuItem { Label: string; IconType?: string; Kind?: string }

export const enum Category {
  Unknown = 0, Song = 1, Video = 2, Album = 3, Artist = 4,
  Playlist = 5, Episode = 6, Podcast = 7, Profile = 8, Chapter = 9,
}
export const categoryNames = ["Unknown", "Song", "Video", "Album", "Artist", "Playlist", "Episode", "Podcast", "Profile", "Chapter"];

export interface Item {
  Category: number;
  Title: string;
  Subtitle?: string;
  Artists?: Ref[];
  Album?: Ref | null;
  Channel?: Ref | null;
  VideoID?: string;
  BrowseID?: string;
  BrowseParams?: string;
  PlaylistID?: string;
  WatchParams?: string;
  SetVideoID?: string;
  PageType?: string;
  Year?: string;
  Info?: string;
  Duration?: string;
  TrackNumber?: string;
  Rank?: string;
  RankIcon?: string;
  RankLabel?: string;
  Thumbnails?: Thumbnail[];
  Explicit?: boolean;
  Badges?: string[];
  Menu?: MenuItem[];
  TopResult?: boolean;
}

export interface ViewAll { Title?: string; BrowseID: string; Params?: string; PageType?: string }
export interface Section {
  Title?: string; Subtitle?: string; Renderer?: string;
  Items?: Item[]; Continuation?: string; ContinuationItct?: string;
  ViewAll?: ViewAll | null; Description?: string;
}
export interface Chip {
  Label: string; Selected?: boolean; Query?: string; Params?: string;
  BrowseID?: string; BrowseParams?: string; PageType?: string;
}
export interface Header {
  Title?: string; Subtitle?: string; Description?: string;
  Artists?: Ref[]; ChannelID?: string; Year?: string; Stats?: string;
  TrackStatsCount?: string; TrackStatsDuration?: string;
  Thumbnails?: Thumbnail[]; Explicit?: boolean; Badges?: string[];
  SubscriberCount?: string; MonthlyAudience?: string; Saved?: boolean;
  PlayVideoID?: string; PlayPlaylistID?: string;
  ShufflePlaylistID?: string; RadioPlaylistID?: string; RadioVideoID?: string;
}
export interface Page {
  Header?: Header | null; Chips?: Chip[]; Sections?: Section[];
  Continuation?: string; ContinuationItct?: string; LoggedIn?: boolean;
  Items?: Item[];
}
export interface SearchPage extends Page {
  Filters?: Chip[]; TopResult?: Item | null;
}
export interface ChartOption { Label: string; Code: string; Selected?: boolean; BrowseID?: string; Params?: string }
export interface ChartsPage { Page: Page; Countries?: ChartOption[]; SelectedCountry?: string }
export interface ArtistPage {
  Page: Page; Header?: Header | null; TopSongs?: Item[];
  TopSongsViewAll?: ViewAll | null; Sections?: Section[];
  Continuation?: string; Description?: string;
}
export interface DiscographyView {
  Page: Page; Header?: Header | null; Tracks?: Item[];
  Sections?: Section[]; Related?: Section[]; Continuation?: string;
}
export interface QueueItem {
  VideoID: string; PlaylistSetVideoID?: string; Title: string;
  Artists?: Ref[]; Album?: string; AlbumID?: string; Duration?: string;
  Selected?: boolean; Index?: number; Thumbnails?: Thumbnail[]; Explicit?: boolean;
  WatchPlaylistID?: string;
}
export interface WatchPage {
  VideoID: string; PlaylistID?: string; Title?: string; Artists?: Ref[];
  Album?: string; Duration?: string; Thumbnails?: Thumbnail[];
  Queue?: QueueItem[]; Current?: QueueItem | null;
  QueueContinuation?: string; IsInfinite?: boolean;
  LyricsBrowseID?: string; RelatedBrowseID?: string;
  CommentsContinuation?: string; TunerSettingValue?: string;
}
export interface Lyrics { Text?: string; Lines?: string[]; Title?: string }
export interface CommentAuthor { ChannelID?: string; Name?: string; Avatar?: string; IsVerified?: boolean; IsCreator?: boolean; IsArtist?: boolean }
export interface Comment {
  CommentID?: string; Content?: string; PublishedTime?: string;
  Author?: CommentAuthor; LikeCount?: string; ReplyCount?: string;
  ReplyLevel?: number; RepliesContinuation?: string;
}
export interface CommentSortFilter { Title: string; Selected?: boolean; ContinuationToken?: string; Subtitle?: string }
export interface CommentsPage {
  Count?: string; Comments?: Comment[]; Continuation?: string; SortFilters?: CommentSortFilter[];
}
export interface LibraryPage { Page: Page; Items?: Item[]; Continuation?: string }
export interface Chapter { TimeText: string; Seconds: number; Title: string }
export interface EpisodePage {
  Page: Page; Header?: Header | null; VideoID: string; BrowseID?: string;
  ShowBrowseID?: string; ShowName?: string; ShowPlaylistID?: string;
  Description?: string; Chapters?: Chapter[];
  DurationText?: string; ProgressPct?: number; Subtitle?: string;
}
export interface AccountInfo { Name?: string; ChannelHandle?: string; ChannelID?: string; AvatarURL?: string; Email?: string; Membership?: string }

export class ApiError extends Error {
  kind?: string;
  status: number;
  constructor(status: number, message: string, kind?: string) {
    super(message);
    this.status = status;
    this.kind = kind;
  }
}

async function get<T>(path: string): Promise<T> {
  const r = await fetch(path);
  const body = await r.json().catch(() => ({}));
  if (!r.ok) throw new ApiError(r.status, body.error ?? `HTTP ${r.status}`, body.kind);
  return body as T;
}

async function post<T>(path: string, payload: unknown): Promise<T> {
  const r = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  const body = await r.json().catch(() => ({}));
  if (!r.ok) throw new ApiError(r.status, body.error ?? `HTTP ${r.status}`, body.kind);
  return body as T;
}

const qs = (o: Record<string, string | undefined>) => {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(o)) if (v) p.set(k, v);
  return `?${p}`;
};

export const api = {
  authStatus: () => get<{ loggedIn: boolean }>("/api/auth/status"),
  login: (cookieHeader: string, cookiesText: string) =>
    post<{ loggedIn: boolean }>("/api/auth", { cookieHeader, cookiesText }),

  home: (params?: string) => get<Page>(`/api/home${qs({ params })}`),
  explore: () => get<Page>("/api/explore"),
  newReleases: () => get<Page>("/api/new-releases"),
  charts: (country?: string) => get<ChartsPage>(`/api/charts${qs({ country })}`),
  moods: () => get<Page>("/api/moods"),
  mood: (params: string) => get<Page>(`/api/mood${qs({ params })}`),
  podcasts: () => get<Page>("/api/podcasts"),
  podcast: (id: string) => get<Page>(`/api/podcast${qs({ id })}`),
  episode: (id: string) => get<EpisodePage>(`/api/episode${qs({ id })}`),
  browse: (browseId: string, params?: string) => get<Page>(`/api/browse${qs({ browseId, params })}`),
  browseNext: (token: string) => get<Page>(`/api/browse/next${qs({ token })}`),

  search: (q: string, filter?: string) => get<SearchPage>(`/api/search${qs({ q, filter })}`),
  searchNext: (token: string, itct?: string) => get<SearchPage>(`/api/search/next${qs({ token, itct })}`),
  suggestions: async (q: string) => {
    const r = await get<{ suggestions: { Text: string }[] }>(`/api/suggestions${qs({ q })}`);
    return (r.suggestions ?? []).map((s) => s.Text);
  },

  artist: (id: string) => get<ArtistPage>(`/api/artist${qs({ id })}`),
  artistSection: (browseId: string, params?: string) =>
    get<Page>(`/api/artist/section${qs({ browseId, params })}`),
  album: (id: string) => get<DiscographyView>(`/api/album${qs({ id })}`),
  playlist: (id: string) => get<DiscographyView>(`/api/playlist${qs({ id })}`),
  channel: (id: string, params?: string) => get<Page>(`/api/channel${qs({ id, params })}`),

  watch: (videoId: string, playlistId?: string) => get<WatchPage>(`/api/watch${qs({ videoId, playlistId })}`),
  watchNext: (token: string) => get<WatchPage>(`/api/watch/next${qs({ token })}`),
  lyrics: (browseId: string) => get<Lyrics>(`/api/lyrics${qs({ browseId })}`),
  comments: (token: string) => get<CommentsPage>(`/api/comments${qs({ token })}`),

  library: (section: string) => get<LibraryPage>(`/api/library${qs({ section })}`),
  account: () => get<AccountInfo>("/api/account"),

  rate: (videoId: string, playlistId: string, status: string) =>
    post("/api/rate", { videoId, playlistId, status }),
  subscribe: (channelIds: string[], subscribe: boolean) => post("/api/subscribe", { channelIds, subscribe }),
  createPlaylist: (title: string, description: string, privacy: string) =>
    post<{ playlistId: string }>("/api/playlists/create", { title, description, privacy }),
  editPlaylist: (playlistId: string, title: string, description: string) =>
    post("/api/playlists/edit", { playlistId, title, description }),
  deletePlaylist: (playlistId: string) => post("/api/playlists/delete", { playlistId }),
  addToPlaylist: (playlistId: string, videoIds: string[]) => post("/api/playlists/add", { playlistId, videoIds }),
  removeFromPlaylist: (playlistId: string, setVideoId: string, videoId: string) =>
    post("/api/playlists/remove", { playlistId, setVideoId, videoId }),
};

export function bestThumb(thumbs?: Thumbnail[]): string | undefined {
  if (!thumbs?.length) return undefined;
  return thumbs.reduce((a, b) => (b.Width > a.Width ? b : a)).URL;
}

/** Smallest thumbnail at least `px` wide (right-sized for a slot, retina-safe), else widest. */
export function thumbForWidth(thumbs: Thumbnail[] | undefined, px: number): string | undefined {
  if (!thumbs?.length) return undefined;
  const ok = thumbs.filter((t) => t.Width >= px).sort((a, b) => a.Width - b.Width);
  if (ok.length) return ok[0].URL;
  return bestThumb(thumbs);
}

export function thumbSizes(thumbs?: Thumbnail[]): string {
  return (thumbs ?? []).map((t) => `${t.Width}×${t.Height}`).join(", ");
}

export function itemKey(it: Item): string {
  return it.VideoID || it.BrowseID || it.PlaylistID || it.Title;
}

export function dedupeItems(items: Item[]): Item[] {
  const seen = new Set<string>();
  return items.filter((it) => {
    const k = itemKey(it);
    if (seen.has(k)) return false;
    seen.add(k);
    return true;
  });
}

export function normalizePlaylistIdSafe(it: Item): string {
  const id = it.PlaylistID || it.BrowseID || "";
  return id.startsWith("VL") ? id.slice(2) : id;
}
