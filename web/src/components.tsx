import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Heart, Plus, ListPlus, Play, AlertCircle, Loader2, ChevronRight, ExternalLink } from "lucide-react";
import { api, bestThumb, categoryNames, thumbForWidth, thumbSizes, type Item, type Section, type Page, ApiError } from "./api";

// ---------- auth context ----------
const AuthCtx = createContext<{ loggedIn: boolean; refresh: () => Promise<void>; requireLogin: () => boolean }>({
  loggedIn: false,
  refresh: async () => {},
  requireLogin: () => false,
});
export const useAuth = () => useContext(AuthCtx);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [loggedIn, setLoggedIn] = useState(false);
  const refresh = useCallback(async () => {
    try {
      const s = await api.authStatus();
      setLoggedIn(s.loggedIn);
    } catch {
      setLoggedIn(false);
    }
  }, []);
  useEffect(() => {
    refresh();
  }, [refresh]);
  const requireLogin = useCallback(() => {
    if (!loggedIn) {
      window.location.hash = "#/library";
      return false;
    }
    return true;
  }, [loggedIn]);
  return <AuthCtx.Provider value={{ loggedIn, refresh, requireLogin }}>{children}</AuthCtx.Provider>;
}

// ---------- generic states ----------
export function Spinner({ label = "Loading…" }: { label?: string }) {
  return (
    <div className="state">
      <Loader2 className="spin" size={28} /> <span>{label}</span>
    </div>
  );
}

export function ErrorBox({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const isAuth = error instanceof ApiError && error.status === 401;
  const msg = error instanceof Error ? error.message : String(error);
  return (
    <div className="state error">
      <AlertCircle size={28} />
      <div>
        {isAuth ? (
          <>
            <p><strong>Login required.</strong> This section needs your YouTube Music cookies.</p>
            <Link to="/library" className="btn-accent small">Connect account</Link>
          </>
        ) : (
          <>
            <p>{msg}</p>
            {onRetry && (
              <button className="btn small" onClick={onRetry}>Retry</button>
            )}
          </>
        )}
      </div>
    </div>
  );
}

export function useFetch<T>(fn: () => Promise<T>, deps: unknown[]) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [loading, setLoading] = useState(true);
  const [reloadKey, setReloadKey] = useState(0);
  useEffect(() => {
    let alive = true;
    setLoading(true);
    setError(null);
    fn()
      .then((d) => alive && setData(d))
      .catch((e) => alive && setError(e))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, reloadKey]);
  return { data, error, loading, retry: () => setReloadKey((k) => k + 1) };
}

// ---------- item rendering ----------
export function Thumb({ item, size = 56 }: { item: Item; size?: number }) {
  // Right-sized pick (2x for retina) — not always the widest original.
  const url = thumbForWidth(item.Thumbnails, size * 2);
  const title = item.Thumbnails?.length ? `${item.Thumbnails.length} sizes: ${thumbSizes(item.Thumbnails)}` : undefined;
  if (!url) return <div className="thumb placeholder" style={{ width: size, height: size }} title={title} />;
  return <img className="thumb" src={url} alt="" loading="lazy" title={title} style={{ width: size, height: size }} />;
}

export function itemTarget(it: Item): string | null {
  // Podcast episodes have their own page (/podcast/<videoId> on the web
  // client = browse MPED<videoId>); prefer it over the watch page.
  const epId = it.BrowseID?.startsWith("MPED") ? it.BrowseID.slice(4) : it.Category === 6 ? it.VideoID : undefined;
  if (epId) return `/episode/${epId}`;
  if (it.VideoID) return `/watch/${it.VideoID}${it.PlaylistID ? `?playlist=${encodeURIComponent(it.PlaylistID)}` : ""}`;
  if (it.BrowseID) {
    const id = it.BrowseID;
    const q = it.BrowseParams ? `?params=${encodeURIComponent(it.BrowseParams)}` : "";
    switch (it.Category) {
      case 3: return `/album/${id}`;
      case 4: return `/artist/${id}`;
      case 5: return `/playlist/${id}`;
      case 7: return `/podcast/${id}`;
      default:
        if (id.startsWith("MPRE")) return `/album/${id}`;
        if (id.startsWith("MPSP")) return `/podcast/${id}`;
        if (id.startsWith("VL") || id.startsWith("OLAK") || id.startsWith("PL")) return `/playlist/${id}`;
        if (id.startsWith("UC")) return `/artist/${id}${q}`;
        return `/browse/${encodeURIComponent(id)}${q}`;
    }
  }
  if (it.PlaylistID) return `/playlist/${it.PlaylistID}`;
  return null;
}

export function subtitleOf(it: Item): string {
  const bits: string[] = [];
  if (it.Artists?.length) bits.push(it.Artists.map((a) => a.Name).join(", "));
  if (it.Album?.Name) bits.push(it.Album.Name);
  if (it.Year) bits.push(it.Year);
  if (it.Info) bits.push(it.Info);
  if (!bits.length && it.Subtitle) return it.Subtitle;
  return bits.join(" • ");
}

export function LikeButton({ item }: { item: Item }) {
  const { loggedIn, requireLogin } = useAuth();
  const [state, setState] = useState<"none" | "liked" | "busy">("none");
  if (!item.VideoID) return null;
  const toggle = async () => {
    if (!requireLogin()) return;
    setState("busy");
    try {
      await api.rate(item.VideoID!, "", state === "liked" ? "indifferent" : "like");
      setState(state === "liked" ? "none" : "liked");
    } catch {
      setState("none");
    }
  };
  return (
    <button
      className={`icon-btn ${state === "liked" ? "active" : ""}`}
      title={loggedIn ? (state === "liked" ? "Remove like" : "Like") : "Log in to like"}
      onClick={toggle}
      disabled={state === "busy"}
    >
      <Heart size={16} fill={state === "liked" ? "currentColor" : "none"} />
    </button>
  );
}

export function AddToPlaylistButton({ item }: { item: Item }) {
  const { loggedIn, requireLogin } = useAuth();
  const [open, setOpen] = useState(false);
  const [playlists, setPlaylists] = useState<Item[] | null>(null);
  const [msg, setMsg] = useState("");
  if (!item.VideoID) return null;
  const openMenu = async () => {
    if (!requireLogin()) return;
    setOpen(true);
    setMsg("");
    try {
      const lp = await api.library("playlists");
      setPlaylists(lp.Items ?? []);
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "failed to load playlists");
    }
  };
  const add = async (pid: string) => {
    try {
      await api.addToPlaylist(pid, [item.VideoID!]);
      setMsg("Added ✓");
      setTimeout(() => setOpen(false), 600);
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "failed");
    }
  };
  return (
    <span className="menu-wrap">
      <button className="icon-btn" title={loggedIn ? "Add to playlist" : "Log in to add to playlist"} onClick={openMenu}>
        <ListPlus size={16} />
      </button>
      {open && (
        <span className="dropdown" onMouseLeave={() => setOpen(false)}>
          <span className="dropdown-title">Add to playlist</span>
          {msg && <span className="dropdown-msg">{msg}</span>}
          {!playlists && !msg && <span className="dropdown-msg">loading…</span>}
          {playlists?.map((p) => (
            <button key={p.BrowseID || p.PlaylistID || p.Title} className="dropdown-item" onClick={() => add(normalizePlaylistId(p))}>
              {p.Title}
            </button>
          ))}
          {playlists?.length === 0 && <span className="dropdown-msg">No playlists yet — create one in Library.</span>}
        </span>
      )}
    </span>
  );
}

export function normalizePlaylistId(it: Item): string {
  const id = it.PlaylistID || it.BrowseID || "";
  return id.startsWith("VL") ? id.slice(2) : id;
}

export function ItemCard({ item }: { item: Item }) {
  const target = itemTarget(item);
  const inner = (
    <>
      <div className="card-thumb">
        <Thumb item={item} size={180} />
        <span className="card-play"><Play size={20} fill="currentColor" /></span>
      </div>
      <div className="card-title" title={item.Title}>{item.Title}</div>
      <div className="card-sub" title={subtitleOf(item)}>{subtitleOf(item) || categoryNames[item.Category]}</div>
      {item.Badges?.map((b, i) => <span key={i} className="badge">{b}</span>)}
    </>
  );
  return target ? <Link className="card" to={target}>{inner}</Link> : <div className="card">{inner}</div>;
}

export function ItemRow({ item, index, showIndex, selectable, selected, onToggleSelect }: {
  item: Item; index?: number; showIndex?: boolean;
  selectable?: boolean; selected?: boolean; onToggleSelect?: () => void;
}) {
  const target = itemTarget(item);
  const title = target ? <Link to={target} className="row-title">{item.Title}</Link> : <span className="row-title">{item.Title}</span>;
  return (
    <div className={`row${selected ? " selected" : ""}`}>
      {selectable && (
        <input type="checkbox" className="row-check" checked={!!selected} onChange={onToggleSelect} aria-label="Select" />
      )}
      {showIndex && <span className="row-index">{item.Rank || item.TrackNumber || (index !== undefined ? index + 1 : "")}</span>}
      <Thumb item={item} size={40} />
      <div className="row-main">
        {title}
        <div className="row-sub">{subtitleOf(item)}</div>
      </div>
      {item.Explicit && <span className="badge">E</span>}
      {item.Duration && <span className="row-dur">{item.Duration}</span>}
      <LikeButton item={item} />
      <AddToPlaylistButton item={item} />
    </div>
  );
}

export function SectionView({ section }: { section: Section }) {
  const items = section.Items ?? [];
  if (!items.length && !section.Title) return null;
  return (
    <section className="section">
      <div className="section-head">
        <h2>{section.Title || section.Renderer}</h2>
        {section.ViewAll?.BrowseID && (
          <Link className="more-link" to={`/browse/${encodeURIComponent(section.ViewAll.BrowseID)}${section.ViewAll.Params ? `?params=${encodeURIComponent(section.ViewAll.Params)}` : ""}`}>
            More <ChevronRight size={14} />
          </Link>
        )}
      </div>
      {section.Description && <p className="muted">{section.Description}</p>}
      <div className="card-row">
        {items.map((it, i) => <ItemCard key={i} item={it} />)}
      </div>
      {section.Continuation && (
        <ContinuationList token={section.Continuation} title={section.Title} />
      )}
    </section>
  );
}

// ContinuationList loads more items for a shelf (browse body/token style).
export function ContinuationList({ token, title }: { token: string; title?: string }) {
  const [items, setItems] = useState<Item[] | null>(null);
  return (
    <div>
      {!items && (
        <button
          className="btn small"
          onClick={async () => {
            try {
              const p = await api.browseNext(token);
              setItems(p.Items ?? []);
            } catch {
              setItems([]);
            }
          }}
        >
          Load more{title ? ` from “${title}”` : ""}
        </button>
      )}
      {items && (
        <div className="row-list">
          {items.map((it, i) => <ItemRow key={i} item={it} />)}
          {items.length === 0 && <p className="muted">Nothing more.</p>}
        </div>
      )}
    </div>
  );
}

export function ChipsRow({ chips, onPick, activeLabel }: { chips: { Label: string; Selected?: boolean }[]; onPick: (label: string) => void; activeLabel?: string }) {
  return (
    <div className="chips">
      {chips.map((c) => (
        <button key={c.Label} className={`chip ${(activeLabel ?? "") === c.Label || c.Selected ? "active" : ""}`} onClick={() => onPick(c.Label)}>
          {c.Label}
        </button>
      ))}
    </div>
  );
}

export function PageHeader({ page }: { page: Page }) {
  const h = page.Header;
  if (!h?.Title) return null;
  return (
    <div className="page-header">
      {h.Thumbnails?.length ? <img className="header-thumb" src={bestThumb(h.Thumbnails)} alt="" /> : null}
      <div>
        <h1>{h.Title}</h1>
        {(h.Artists?.length || h.Stats || h.Subtitle) && (
          <p className="muted">{h.Artists?.map((a) => a.Name).join(", ")}{h.Stats ? ` • ${h.Stats}` : h.Subtitle ? ` • ${h.Subtitle}` : ""}</p>
        )}
        {h.SubscriberCount && <p className="muted">{h.SubscriberCount} subscribers{h.MonthlyAudience ? ` • ${h.MonthlyAudience}` : ""}</p>}
        {h.Description && <p className="muted desc">{h.Description}</p>}
        <div className="header-actions">
          {h.Saved && <span className="muted small-text">Saved to library</span>}
          {(h.PlayPlaylistID || h.PlayVideoID) && (
            <span className="muted small-text"><ExternalLink size={12} /> play context: {(h.PlayPlaylistID || h.PlayVideoID || "").slice(0, 24)}… (metadata only)</span>
          )}
        </div>
      </div>
    </div>
  );
}

export function PageView({ page }: { page: Page }) {
  return (
    <>
      <PageHeader page={page} />
      {page.Sections?.map((s, i) => <SectionView key={i} section={s} />)}
      {(!page.Sections || page.Sections.length === 0) && page.Items?.length ? (
        <div className="row-list">{page.Items.map((it, i) => <ItemRow key={i} item={it} />)}</div>
      ) : null}
    </>
  );
}

export function useLoadMore<T>(initial: T[] | undefined, nextToken: string | undefined, fetchMore: (token: string) => Promise<{ items: T[]; token?: string }>) {
  const [items, setItems] = useState<T[]>(initial ?? []);
  const [token, setToken] = useState(nextToken ?? "");
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    setItems(initial ?? []);
    setToken(nextToken ?? "");
  }, [initial, nextToken]);
  const loadMore = useCallback(async () => {
    if (!token || loading) return;
    setLoading(true);
    try {
      const r = await fetchMore(token);
      setItems((prev) => {
        const seen = new Set(prev.map((x) => JSON.stringify(x).slice(0, 200)));
        return [...prev, ...r.items.filter((x) => !seen.has(JSON.stringify(x).slice(0, 200)))];
      });
      setToken(r.token ?? "");
    } finally {
      setLoading(false);
    }
  }, [token, loading, fetchMore]);
  return { items, token, loading, loadMore, setItems };
}

export function LoadMoreButton({ hasMore, loading, onClick }: { hasMore: boolean; loading: boolean; onClick: () => void }) {
  if (!hasMore) return null;
  return (
    <button className="btn" onClick={onClick} disabled={loading}>
      {loading ? "Loading…" : "Load more"}
    </button>
  );
}

// ---------- multi-select bulk add-to-playlist ----------
export function useSelection() {
  const [sel, setSel] = useState<Set<string>>(new Set());
  const toggleSel = useCallback((id: string) => {
    setSel((prev) => {
      const n = new Set(prev);
      if (n.has(id)) n.delete(id); else n.add(id);
      return n;
    });
  }, []);
  const clearSel = useCallback(() => setSel(new Set()), []);
  return { sel, toggleSel, clearSel };
}

export function BulkAddBar({ count, videoIds, onClear }: { count: number; videoIds: string[]; onClear: () => void }) {
  const [open, setOpen] = useState(false);
  const [playlists, setPlaylists] = useState<Item[] | null>(null);
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);
  const { requireLogin } = useAuth();
  if (count === 0) return null;
  const load = async () => {
    if (!requireLogin()) return;
    setOpen(true);
    setMsg("");
    setPlaylists(null);
    try {
      setPlaylists((await api.library("playlists")).Items ?? []);
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "failed to load playlists");
    }
  };
  const add = async (pid: string) => {
    setBusy(true);
    setMsg("");
    try {
      await api.addToPlaylist(pid, videoIds);
      setMsg(`Added ${videoIds.length} song${videoIds.length === 1 ? "" : "s"} ✓`);
      onClear();
      setTimeout(() => setOpen(false), 700);
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "add failed");
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <div className="bulk-bar">
        <strong>{count} selected</strong>
        <button className="btn-accent small" onClick={load}><ListPlus size={15} /> Add to playlist</button>
        <button className="btn small" onClick={onClear}>Clear</button>
      </div>
      {open && (
        <div className="modal-backdrop" onClick={() => setOpen(false)}>
          <div className="modal" onClick={(e) => e.stopPropagation()}>
            <h3>Add {videoIds.length} song{videoIds.length === 1 ? "" : "s"} to playlist</h3>
            {msg && <p className="muted">{msg}</p>}
            {!playlists && !msg && <p className="muted">Loading playlists…</p>}
            <div className="modal-list">
              {playlists?.map((p) => (
                <button key={p.BrowseID || p.PlaylistID || p.Title} className="dropdown-item" disabled={busy} onClick={() => add(normalizePlaylistId(p))}>
                  {p.Title} <span className="muted">· {p.Info ?? ""}</span>
                </button>
              ))}
              {playlists?.length === 0 && <p className="muted">No playlists yet — create one in Library first.</p>}
            </div>
            <button className="btn small" onClick={() => setOpen(false)}>Cancel</button>
          </div>
        </div>
      )}
    </>
  );
}
