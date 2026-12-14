import { useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { KeyRound, Plus, Trash2 } from "lucide-react";
import { api, normalizePlaylistIdSafe, type AccountInfo, type Item, type LibraryPage } from "../api";
import { BulkAddBar, ErrorBox, ItemRow, Spinner, useAuth, useFetch, useSelection } from "../components";

const SECTIONS = [
  { key: "landing", label: "Overview" },
  { key: "playlists", label: "Playlists" },
  { key: "songs", label: "Liked songs" },
  { key: "albums", label: "Liked albums" },
  { key: "artists", label: "Library artists" },
  { key: "subscriptions", label: "Subscriptions" },
  { key: "history", label: "History" },
  { key: "uploads-songs", label: "Uploads · songs" },
  { key: "uploads-albums", label: "Uploads · albums" },
  { key: "downloads", label: "Downloads" },
];

export function Library() {
  const [sp, setSp] = useSearchParams();
  const section = sp.get("section") ?? "playlists";
  const { loggedIn, refresh } = useAuth();
  const [cookieHeader, setCookieHeader] = useState("");
  const [cookiesText, setCookiesText] = useState("");
  const [loginError, setLoginError] = useState("");
  const [loginBusy, setLoginBusy] = useState(false);
  const [account, setAccount] = useState<AccountInfo | null>(null);

  const { data, error, loading, retry } = useFetch<LibraryPage>(
    () => api.library(section),
    [section, loggedIn],
  );

  const doLogin = async () => {
    setLoginBusy(true);
    setLoginError("");
    try {
      await api.login(cookieHeader, cookiesText);
      await refresh();
      const acc = await api.account().catch(() => null);
      setAccount(acc);
      retry();
    } catch (e) {
      setLoginError(e instanceof Error ? e.message : "login failed");
    } finally {
      setLoginBusy(false);
    }
  };

  return (
    <div>
      <h1 className="page-title">Your library</h1>

      {!loggedIn ? (
        <div className="login-card">
          <h2><KeyRound size={18} /> Connect your account</h2>
          <p className="muted">
            Sign in at <code>music.youtube.com</code> in your browser, then paste credentials.
            Either the raw <code>Cookie:</code> header value from devtools, or a full
            Netscape <code>cookies.txt</code> export. Stored only in this server's memory.
          </p>
          <label className="field">
            Cookie header
            <textarea
              rows={3}
              placeholder="SAPISID=…; SID=…; __Secure-3PAPISID=…"
              value={cookieHeader}
              onChange={(e) => setCookieHeader(e.target.value)}
            />
          </label>
          <label className="field">
            …or cookies.txt contents
            <textarea
              rows={4}
              placeholder={".youtube.com\tTRUE\t/\tTRUE\t…\tSAPISID\t…"}
              value={cookiesText}
              onChange={(e) => setCookiesText(e.target.value)}
            />
          </label>
          {loginError && <p className="form-error">{loginError}</p>}
          <button className="btn-accent" onClick={doLogin} disabled={loginBusy || (!cookieHeader && !cookiesText)}>
            {loginBusy ? "Connecting…" : "Connect"}
          </button>
          <p className="muted small-text">
            Tip: the Go server also reads <code>YTM_COOKIE</code> / <code>YTM_COOKIE_FILE</code> at startup.
            Library browsing below will prompt for login until connected.
          </p>
        </div>
      ) : (
        <div className="account-bar">
          <span className="logged-in-dot" /> Logged in
          {account?.Name && <strong>{account.Name}</strong>}
          {account?.ChannelHandle && <span className="muted">{account.ChannelHandle}</span>}
          {account?.Email && <span className="muted">{account.Email}</span>}
          <button className="btn small" onClick={async () => { setAccount(await api.account().catch(() => null)); }}>
            Refresh account info
          </button>
        </div>
      )}

      <div className="tabs wrap">
        {SECTIONS.map((s) => (
          <button
            key={s.key}
            className={section === s.key ? "tab active" : "tab"}
            onClick={() => setSp({ section: s.key })}
          >
            {s.label}
          </button>
        ))}
      </div>

      {section === "playlists" && loggedIn && <CreatePlaylistForm onCreated={retry} />}

      {loading && !data ? (
        <Spinner label="Loading library…" />
      ) : error ? (
        <ErrorBox error={error} onRetry={retry} />
      ) : data ? (
        <LibraryItems section={section} items={data.Items ?? []} loggedIn={loggedIn} onChanged={retry} />
      ) : null}
    </div>
  );
}

function CreatePlaylistForm({ onCreated }: { onCreated: () => void }) {
  const [title, setTitle] = useState("");
  const [desc, setDesc] = useState("");
  const [privacy, setPrivacy] = useState("PRIVATE");
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);
  const create = async () => {
    setBusy(true);
    setMsg("");
    try {
      const r = await api.createPlaylist(title, desc, privacy);
      setMsg(`Created ${r.playlistId}`);
      setTitle("");
      setDesc("");
      onCreated();
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "failed");
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="create-box">
      <strong><Plus size={14} /> New playlist</strong>
      <input placeholder="Title" value={title} onChange={(e) => setTitle(e.target.value)} />
      <input placeholder="Description (optional)" value={desc} onChange={(e) => setDesc(e.target.value)} />
      <select value={privacy} onChange={(e) => setPrivacy(e.target.value)}>
        <option>PRIVATE</option>
        <option>UNLISTED</option>
        <option>PUBLIC</option>
      </select>
      <button className="btn small" onClick={create} disabled={busy || !title}>
        {busy ? "Creating…" : "Create"}
      </button>
      {msg && <span className="muted">{msg}</span>}
    </div>
  );
}

function LibraryItems({ section, items, loggedIn, onChanged }: { section: string; items: Item[]; loggedIn: boolean; onChanged: () => void }) {
  const [msg, setMsg] = useState("");
  const { sel, toggleSel, clearSel } = useSelection();
  if (!items.length) return <p className="muted">Nothing here yet.</p>;
  const isPlaylist = section === "playlists";
  const del = async (it: Item) => {
    const pid = normalizePlaylistIdSafe(it);
    if (!confirm(`Delete playlist “${it.Title}”?`)) return;
    try {
      await api.deletePlaylist(pid);
      setMsg(`Deleted ${it.Title}`);
      onChanged();
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "delete failed");
    }
  };
  return (
    <div>
      {msg && <p className="muted">{msg}</p>}
      <div className="row-list">
        {items.map((it, i) => (
          <div key={i} className="lib-row">
            <div className="lib-row-main">
              <ItemRow item={it} index={i} selectable={!!it.VideoID} selected={sel.has(it.VideoID ?? "")}
                onToggleSelect={() => toggleSel(it.VideoID ?? "")} />
            </div>
            {isPlaylist && loggedIn && (
              <span className="lib-actions">
                <button className="icon-btn danger" title="Delete playlist" onClick={() => del(it)}>
                  <Trash2 size={16} />
                </button>
              </span>
            )}
          </div>
        ))}
      </div>
      {section === "playlists" && (
        <p className="muted small-text">Open a playlist to remove/reorder tracks. Create above; delete via the trash icon.</p>
      )}
      <BulkAddBar count={sel.size} videoIds={[...sel]} onClear={clearSel} />
      <p className="muted small-text">{items.length} items · section “{section}” — tick songs to bulk-add them to a playlist.</p>
      <Link to="/library" className="hidden-link" aria-hidden />
    </div>
  );
}
