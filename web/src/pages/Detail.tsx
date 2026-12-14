import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { Bell, BellRing, ChevronRight, Disc3, Heart, ListMusic, Play, Podcast } from "lucide-react";
import { api, thumbForWidth, type ArtistPage, type DiscographyView, type EpisodePage as EpisodePageT, type Item, type Page } from "../api";
import { BulkAddBar, ErrorBox, ItemRow, LoadMoreButton, PageHeader, PageView, SectionView, Spinner, useAuth, useFetch, useSelection } from "../components";

export function Artist() {
  const { id } = useParams();
  const { data, error, loading, retry } = useFetch<ArtistPage>(() => api.artist(decodeURIComponent(id ?? "")), [id]);
  const { loggedIn, requireLogin } = useAuth();
  const [subscribed, setSubscribed] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);
  if (loading) return <Spinner label="Loading artist…" />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;
  const h = data.Header;
  const channelId = h?.ChannelID;
  const toggleSub = async () => {
    if (!requireLogin() || !channelId) return;
    setBusy(true);
    try {
      await api.subscribe([channelId], subscribed !== true);
      setSubscribed(subscribed !== true);
    } catch {
      /* keep state */
    } finally {
      setBusy(false);
    }
  };
  return (
    <div>
      <PageHeader page={data.Page} />
      {h && (
        <div className="toolbar">
          {channelId && (
            <button className="btn" onClick={toggleSub} disabled={busy}>
              {subscribed ? <BellRing size={16} /> : <Bell size={16} />}
              {subscribed === null ? "Subscribe" : subscribed ? "Subscribed" : "Subscribe"}
              {!loggedIn && <span className="muted"> (login)</span>}
            </button>
          )}
          <Link className="btn" to={`/browse/${encodeURIComponent("MPAD" + (id ?? ""))}`}>
            <Disc3 size={16} /> Full discography
          </Link>
        </div>
      )}
      {data.TopSongs && data.TopSongs.length > 0 && (
        <section className="section">
          <div className="section-head">
            <h2>Top songs</h2>
            {data.TopSongsViewAll?.BrowseID && (
              <Link className="more-link" to={`/browse/${encodeURIComponent(data.TopSongsViewAll.BrowseID)}${data.TopSongsViewAll.Params ? `?params=${encodeURIComponent(data.TopSongsViewAll.Params)}` : ""}`}>
                Show all <ChevronRight size={14} />
              </Link>
            )}
          </div>
          <div className="row-list">
            {data.TopSongs.map((it, i) => <ItemRow key={i} item={it} index={i} showIndex />)}
          </div>
          {data.Continuation && <ArtistTopMore token={data.Continuation} />}
        </section>
      )}
      {data.Sections?.map((s, i) => <SectionView key={i} section={s} />)}
      {data.Description && (
        <section className="section">
          <h2>About</h2>
          <p className="muted">{data.Description}</p>
        </section>
      )}
    </div>
  );
}

function ArtistTopMore({ token }: { token: string }) {
  const [items, setItems] = useState<Item[] | null>(null);
  if (items) return <div className="row-list">{items.map((it, i) => <ItemRow key={i} item={it} />)}{items.length === 0 && <p className="muted">Nothing more.</p>}</div>;
  return <button className="btn small" onClick={async () => setItems((await api.browseNext(token)).Items ?? [])}>Load more top songs</button>;
}

export function Discography({ kind }: { kind: "album" | "playlist" }) {
  const { id } = useParams();
  const { data, error, loading, retry } = useFetch<DiscographyView>(
    () => (kind === "album" ? api.album(decodeURIComponent(id ?? "")) : api.playlist(decodeURIComponent(id ?? ""))),
    [id, kind],
  );
  const { loggedIn, requireLogin } = useAuth();
  const [tracks, setTracks] = useState<Item[] | null>(null);
  const { sel, toggleSel, clearSel } = useSelection();
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState<boolean | null>(null);
  if (loading) return <Spinner label={`Loading ${kind}…`} />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;

  const allTracks = tracks ?? data.Tracks ?? [];
  const isSaved = saved ?? data.Header?.Saved ?? false;
  // Save targets the playlist id: OLAK… for albums (from the header play
  // button), bare id (VL stripped) for playlists. Sending MPREb_… fails.
  const listId = data.Header?.PlayPlaylistID || (id ?? "").replace(/^VL/, "");
  const toggleSave = async () => {
    if (!requireLogin()) return;
    setBusy(true);
    try {
      await api.rate("", listId, isSaved ? "indifferent" : "like");
      setSaved(!isSaved);
    } catch {
      /* ignore */
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <PageHeader page={data.Page} />
      <div className="toolbar">
        <button className="btn" onClick={toggleSave} disabled={busy}>
          {isSaved ? "Saved to library" : "Save to library"}{!loggedIn && " (login)"}
        </button>
        <span className="muted">{allTracks.length} tracks{data.Continuation ? " + more" : ""}</span>
      </div>
      <div className="row-list">
        {allTracks.map((it, i) => (
          <ItemRow key={i} item={it} index={i} showIndex
            selectable={!!it.VideoID} selected={sel.has(it.VideoID ?? "")}
            onToggleSelect={() => toggleSel(it.VideoID ?? "")} />
        ))}
      </div>
      <BulkAddBar count={sel.size} videoIds={[...sel]} onClear={clearSel} />
      {data.Continuation && !tracks && (
        <LoadMoreButton
          hasMore
          loading={busy}
          onClick={async () => {
            setBusy(true);
            try {
              const p = await api.browseNext(data.Continuation!);
              setTracks([...allTracks, ...(p.Items ?? [])]);
            } finally {
              setBusy(false);
            }
          }}
        />
      )}
      {data.Sections?.map((s, i) => <SectionView key={i} section={s} />)}
    </div>
  );
}

export function PodcastShow() {
  const { id } = useParams();
  const { data, error, loading, retry } = useFetch<Page>(() => api.podcast(decodeURIComponent(id ?? "")), [id]);
  const { loggedIn, requireLogin } = useAuth();
  const [saved, setSaved] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);
  if (loading) return <Spinner label="Loading podcast…" />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;
  const showId = decodeURIComponent(id ?? "");
  const playlistId = showId.replace(/^MPSP/, "");
  const isSaved = saved ?? data.Header?.Saved ?? false;
  const toggleSave = async () => {
    if (!requireLogin()) return;
    setBusy(true);
    try {
      await api.rate("", playlistId, isSaved ? "indifferent" : "like");
      setSaved(!isSaved);
    } catch { /* keep state */ } finally { setBusy(false); }
  };
  return (
    <div>
      <div className="crumb"><Podcast size={14} /> Podcast show</div>
      <PageHeader page={data} />
      <div className="toolbar">
        <button className="btn" onClick={toggleSave} disabled={busy}>
          {isSaved ? "Saved to library" : "Save show to library"}{!loggedIn && " (login)"}
        </button>
      </div>
      <PageView page={data} />
    </div>
  );
}

export function Channel() {
  const { id } = useParams();
  const params = new URLSearchParams(window.location.hash.split("?")[1] ?? "").get("params") ?? undefined;
  const { data, error, loading, retry } = useFetch<Page>(() => api.channel(decodeURIComponent(id ?? ""), params), [id, params]);
  if (loading) return <Spinner label="Loading channel…" />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;
  return <PageView page={data} />;
}

export function PlaylistIcon() {
  return <ListMusic size={14} />;
}

// EpisodePage — /episode/:videoId (web: /podcast/<videoId>, browse MPED…)
export function EpisodePage() {
  const { id } = useParams();
  const epId = decodeURIComponent(id ?? "").replace(/^MPED/, "");
  const { data, error, loading, retry } = useFetch<EpisodePageT>(() => api.episode(epId), [epId]);
  const { loggedIn, requireLogin } = useAuth();
  const [liked, setLiked] = useState(false);
  const [busy, setBusy] = useState(false);
  if (loading) return <Spinner label="Loading episode…" />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;
  const h = data.Header;
  const watchHref = `/watch/${data.VideoID}${data.ShowPlaylistID ? `?playlist=${encodeURIComponent(data.ShowPlaylistID)}` : ""}`;
  const toggleLike = async () => {
    if (!requireLogin()) return;
    setBusy(true);
    try {
      await api.rate(data.VideoID, "", liked ? "indifferent" : "like");
      setLiked(!liked);
    } catch { /* keep state */ } finally { setBusy(false); }
  };
  return (
    <div>
      <div className="crumb">
        <Podcast size={14} /> Podcast episode
        {data.ShowBrowseID && (
          <> · <Link to={`/podcast/${encodeURIComponent(data.ShowBrowseID)}`} className="crumb-link">{data.ShowName}</Link></>
        )}
      </div>
      <div className="watch-hero">
        {h?.Thumbnails?.length ? <img className="watch-thumb" src={thumbForWidth(h.Thumbnails, 440)} alt="" /> : null}
        <div>
          <h1>{h?.Title}</h1>
          <p className="muted">
            {[data.Subtitle, data.DurationText].filter(Boolean).join(" • ")}
          </p>
          {data.ProgressPct !== undefined && data.ProgressPct > 0 && (
            <div className="progress-track" title={`${data.ProgressPct}% played`}>
              <div className="progress-fill" style={{ width: `${Math.min(100, data.ProgressPct)}%` }} />
            </div>
          )}
          <div className="toolbar">
            <Link className="btn-accent" to={watchHref}><Play size={16} fill="currentColor" /> Open in queue</Link>
            <button className="btn" onClick={toggleLike} disabled={busy}>
              <Heart size={15} fill={liked ? "currentColor" : "none"} /> {liked ? "Liked" : "Like"}{!loggedIn && " (login)"}
            </button>
            {data.ShowBrowseID && (
              <Link className="btn" to={`/podcast/${encodeURIComponent(data.ShowBrowseID)}`}>
                <ListMusic size={15} /> All episodes
              </Link>
            )}
          </div>
          <p className="muted small-text">
            videoId <code>{data.VideoID}</code> • browseId <code>{data.BrowseID}</code>
            {data.ShowPlaylistID ? <> • show playlist <code>{data.ShowPlaylistID.slice(0, 28)}…</code></> : null}
          </p>
        </div>
      </div>

      {data.Chapters && data.Chapters.length > 0 && (
        <section className="section">
          <h2>Chapters ({data.Chapters.length})</h2>
          <div className="chapter-list">
            {data.Chapters.map((ch, i) => (
              <Link key={i} className="chapter-row" to={watchHref}>
                <span className="chapter-time">{ch.TimeText}</span>
                <span>{ch.Title || "—"}</span>
              </Link>
            ))}
          </div>
        </section>
      )}

      {data.Description && (
        <section className="section">
          <h2>Description</h2>
          <DescriptionText text={data.Description} />
        </section>
      )}

      {data.ShowBrowseID && <MoreEpisodes showId={data.ShowBrowseID} currentVideoId={data.VideoID} />}
    </div>
  );
}

function DescriptionText({ text }: { text: string }) {
  // Render plain text with bare URLs linkified (description runs are
  // flattened to text by the lib's Description field).
  const parts = text.split(/(https?:\/\/[^\s)]+)/g);
  return (
    <div className="episode-desc">
      {parts.map((part, i) =>
        /^https?:\/\//.test(part) ? (
          <a key={i} href={part} target="_blank" rel="noreferrer" className="ext-link">{part}</a>
        ) : (
          <span key={i}>{part}</span>
        ),
      )}
    </div>
  );
}

function MoreEpisodes({ showId, currentVideoId }: { showId: string; currentVideoId: string }) {
  const { data } = useFetch<Page>(() => api.podcast(showId), [showId]);
  const items = (data?.Items ?? []).filter((it) => it.VideoID !== currentVideoId);
  if (!items.length) return null;
  return (
    <section className="section">
      <h2>More episodes</h2>
      <div className="row-list">
        {items.slice(0, 10).map((it, i) => <ItemRow key={i} item={it} index={i} />)}
      </div>
    </section>
  );
}
