import { useEffect, useState } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import { Heart, MessageSquare, ThumbsUp } from "lucide-react";
import { api, dedupeItems, thumbForWidth, type Comment, type CommentsPage, type Item, type Page, type QueueItem, type WatchPage } from "../api";
import { BulkAddBar, ErrorBox, ItemRow, PageView, Spinner, useAuth, useFetch, useSelection } from "../components";

type Tab = "queue" | "lyrics" | "related" | "comments";

export function Watch() {
  const { videoId } = useParams();
  const [sp] = useSearchParams();
  const playlistId = sp.get("playlist") ?? undefined;
  const { data, error, loading, retry } = useFetch<WatchPage>(() => api.watch(decodeURIComponent(videoId ?? ""), playlistId), [videoId, playlistId]);
  const [tab, setTab] = useState<Tab>("queue");
  const [queue, setQueue] = useState<QueueItem[]>([]);
  const [queueToken, setQueueToken] = useState("");
  const [queueBusy, setQueueBusy] = useState(false);
  const { sel, toggleSel, clearSel } = useSelection();

  useEffect(() => {
    if (data) {
      setQueue(data.Queue ?? []);
      setQueueToken(data.QueueContinuation ?? "");
    }
  }, [data]);

  if (loading && !data) return <Spinner label="Loading watch…" />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;

  const loadQueueMore = async () => {
    if (!queueToken || queueBusy) return;
    setQueueBusy(true);
    try {
      const w = await api.watchNext(queueToken);
      setQueue((prev) => dedupeQueue([...prev, ...(w.Queue ?? [])]));
      setQueueToken(w.QueueContinuation ?? "");
    } finally {
      setQueueBusy(false);
    }
  };

  return (
    <div>
      <div className="watch-hero">
        {data.Thumbnails?.length ? <img className="watch-thumb" src={thumbForWidth(data.Thumbnails, 440)} alt="" /> : null}
        <div>
          <h1>{data.Title}</h1>
          <p className="muted">
            {data.Artists?.map((a) => a.Name).join(", ")}
            {data.Album ? ` • ${data.Album}` : ""}
            {data.Duration ? ` • ${data.Duration}` : ""}
          </p>
          <p className="muted small-text">
            videoId <code>{data.VideoID}</code> • playlist <code>{(data.PlaylistID ?? playlistId ?? "—").slice(0, 32)}</code>
            {data.IsInfinite ? " • infinite automix" : ""}
          </p>
          <p className="muted small-text">Metadata only — playback plugs into your player backend here.</p>
          <WatchLike videoId={data.VideoID} />
        </div>
      </div>

      <div className="tabs">
        <button className={tab === "queue" ? "tab active" : "tab"} onClick={() => setTab("queue")}>Up Next ({queue.length})</button>
        <button className={tab === "lyrics" ? "tab active" : "tab"} onClick={() => setTab("lyrics")} disabled={!data.LyricsBrowseID}>Lyrics</button>
        <button className={tab === "related" ? "tab active" : "tab"} onClick={() => setTab("related")} disabled={!data.RelatedBrowseID}>Related</button>
        <button className={tab === "comments" ? "tab active" : "tab"} onClick={() => setTab("comments")} disabled={!data.CommentsContinuation}>
          <MessageSquare size={14} /> Comments
        </button>
      </div>

      {tab === "queue" && (
        <div>
          <div className="row-list">
            {queue.map((q, i) => (
              <QueueRow key={q.VideoID + i} q={q} index={i} playlistId={data.PlaylistID}
                selectable selected={sel.has(q.VideoID)} onToggleSelect={() => toggleSel(q.VideoID)} />
            ))}
          </div>
          <BulkAddBar count={sel.size} videoIds={[...sel]} onClear={clearSel} />
          {queueToken && (
            <button className="btn" onClick={loadQueueMore} disabled={queueBusy}>
              {queueBusy ? "Loading…" : "Extend queue"}
            </button>
          )}
        </div>
      )}
      {tab === "lyrics" && data.LyricsBrowseID && <LyricsTab browseId={data.LyricsBrowseID} />}
      {tab === "related" && data.RelatedBrowseID && <RelatedTab browseId={data.RelatedBrowseID} />}
      {tab === "comments" && data.CommentsContinuation && <CommentsTab token={data.CommentsContinuation} />}
    </div>
  );
}

function dedupeQueue(items: QueueItem[]): QueueItem[] {
  const seen = new Set<string>();
  return items.filter((q) => {
    const k = q.VideoID || q.Title;
    if (seen.has(k)) return false;
    seen.add(k);
    return true;
  });
}

function WatchLike({ videoId }: { videoId: string }) {
  const { loggedIn, requireLogin } = useAuth();
  const [liked, setLiked] = useState(false);
  return (
    <button
      className="btn small"
      onClick={async () => {
        if (!requireLogin()) return;
        await api.rate(videoId, "", liked ? "indifferent" : "like").catch(() => {});
        setLiked(!liked);
      }}
    >
      <Heart size={14} fill={liked ? "currentColor" : "none"} /> {liked ? "Liked" : "Like"}{!loggedIn && " (login)"}
    </button>
  );
}

function QueueRow({ q, index, playlistId, selectable, selected, onToggleSelect }: { q: QueueItem; index: number; playlistId?: string; selectable?: boolean; selected?: boolean; onToggleSelect?: () => void }) {
  const item: Item = {
    Category: 1,
    Title: q.Title,
    VideoID: q.VideoID,
    PlaylistID: q.WatchPlaylistID || playlistId,
    Artists: q.Artists,
    Album: q.Album ? { Name: q.Album, ID: q.AlbumID ?? "" } : null,
    Duration: q.Duration,
    Thumbnails: q.Thumbnails,
    Explicit: q.Explicit,
    SetVideoID: q.PlaylistSetVideoID,
  };
  return (
    <div className={q.Selected ? "row selected" : ""}>
      <ItemRow item={item} index={index} showIndex selectable={selectable} selected={selected} onToggleSelect={onToggleSelect} />
      {q.Selected && <span className="badge playing">now</span>}
    </div>
  );
}

function LyricsTab({ browseId }: { browseId: string }) {
  const { data, error, loading, retry } = useFetch(() => api.lyrics(browseId), [browseId]);
  if (loading) return <Spinner label="Loading lyrics…" />;
  if (error) {
    return (
      <div className="state">
        <p className="muted">Lyrics unavailable ({error instanceof Error ? error.message : "error"}). Anonymous requests usually have no lyrics — log in and retry.</p>
        <button className="btn small" onClick={retry}>Retry</button>
      </div>
    );
  }
  if (!data) return null;
  return (
    <div className="lyrics">
      {(data.Lines ?? []).map((l, i) => <p key={i}>{l}</p>)}
    </div>
  );
}

function RelatedTab({ browseId }: { browseId: string }) {
  const { data, error, loading, retry } = useFetch<Page>(() => api.browse(browseId), [browseId]);
  if (loading) return <Spinner label="Loading related…" />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;
  return <PageView page={data} />;
}

function CommentsTab({ token }: { token: string }) {
  const [sortToken, setSortToken] = useState(token);
  const [page, setPage] = useState<CommentsPage | null>(null);
  const [comments, setComments] = useState<Comment[]>([]);
  const [error, setError] = useState<unknown>(null);
  const [loading, setLoading] = useState(true);

  const load = async (tok: string, append: boolean) => {
    setLoading(true);
    try {
      const r = await api.comments(tok);
      setPage(r);
      setComments((prev) => (append ? dedupeComments([...prev, ...(r.Comments ?? [])]) : (r.Comments ?? [])));
      setError(null);
    } catch (e) {
      setError(e);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load(sortToken, false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sortToken]);

  if (loading && comments.length === 0) return <Spinner label="Loading comments…" />;
  if (error && comments.length === 0) return <ErrorBox error={error} onRetry={() => load(sortToken, false)} />;
  return (
    <div>
      <div className="toolbar">
        {page?.Count && <h2>{page.Count} Comments</h2>}
        {page?.SortFilters && page.SortFilters.length > 0 && (
          <span className="sort-filters">
            {page.SortFilters.map((f) => (
              <button
                key={f.Title}
                className={`chip ${f.Selected || f.ContinuationToken === sortToken ? "active" : ""}`}
                onClick={() => f.ContinuationToken && setSortToken(f.ContinuationToken)}
              >
                {f.Title}
              </button>
            ))}
          </span>
        )}
      </div>
      <div className="comment-list">
        {comments.map((c, i) => <CommentView key={c.CommentID || i} c={c} />)}
      </div>
      {page?.Continuation && (
        <button className="btn" onClick={() => load(page.Continuation!, true)} disabled={loading}>
          {loading ? "Loading…" : "Load more comments"}
        </button>
      )}
    </div>
  );
}

function dedupeComments(cs: Comment[]): Comment[] {
  const seen = new Set<string>();
  return cs.filter((c) => {
    const k = c.CommentID || c.Content || "";
    if (seen.has(k)) return false;
    seen.add(k);
    return true;
  });
}

function CommentView({ c }: { c: Comment }) {
  const [replies, setReplies] = useState<Comment[] | null>(null);
  const [busy, setBusy] = useState(false);
  const loadReplies = async () => {
    if (!c.RepliesContinuation) return;
    setBusy(true);
    try {
      const r = await api.comments(c.RepliesContinuation);
      setReplies(r.Comments ?? []);
    } catch {
      setReplies([]);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="comment">
      {c.Author?.Avatar ? <img className="avatar" src={c.Author.Avatar} alt="" /> : <div className="avatar placeholder" />}
      <div>
        <div className="comment-head">
          <strong>@{c.Author?.Name ?? "unknown"}</strong>
          <span className="muted">{c.PublishedTime}</span>
          {c.Author?.IsVerified && <span className="badge">verified</span>}
          {c.Author?.IsCreator && <span className="badge">creator</span>}
          {c.Author?.IsArtist && <span className="badge">artist</span>}
        </div>
        <p className="comment-body">{c.Content}</p>
        <div className="comment-meta">
          {c.LikeCount && <span><ThumbsUp size={12} /> {c.LikeCount}</span>}
          {c.RepliesContinuation && !replies && (
            <button className="linklike" onClick={loadReplies} disabled={busy}>
              {busy ? "Loading replies…" : `${c.ReplyCount ? `${c.ReplyCount} replies` : "Show replies"}`}
            </button>
          )}
        </div>
        {replies && (
          <div className="replies">
            {replies.map((rc, i) => <CommentView key={rc.CommentID || i} c={rc} />)}
            {replies.length === 0 && <p className="muted">No replies.</p>}
          </div>
        )}
      </div>
    </div>
  );
}
