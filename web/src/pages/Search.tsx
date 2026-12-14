import { useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { api, dedupeItems, type Item, type SearchPage } from "../api";
import { BulkAddBar, ChipsRow, ErrorBox, ItemRow, LoadMoreButton, Spinner, useSelection } from "../components";

const FILTERS: { key: string; label: string }[] = [
  { key: "", label: "All" },
  { key: "songs", label: "Songs" },
  { key: "videos", label: "Videos" },
  { key: "albums", label: "Albums" },
  { key: "artists", label: "Artists" },
  { key: "featured", label: "Featured playlists" },
  { key: "community", label: "Community playlists" },
  { key: "profiles", label: "Profiles" },
  { key: "episodes", label: "Episodes" },
  { key: "podcasts", label: "Podcasts" },
];

export function Search() {
  const [sp] = useSearchParams();
  const q = sp.get("q") ?? "";
  const [filter, setFilter] = useState("");
  const [data, setData] = useState<SearchPage | null>(null);
  const [items, setItems] = useState<Item[]>([]);
  const [token, setToken] = useState("");
  const [itct, setItct] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [loading, setLoading] = useState(false);
  const { sel, toggleSel, clearSel } = useSelection();

  const run = async (f: string) => {
    setFilter(f);
    setLoading(true);
    setError(null);
    try {
      const r = await api.search(q, f || undefined);
      setData(r);
      setItems(r.Items ?? []);
      setToken(r.Continuation ?? "");
      setItct(r.ContinuationItct ?? "");
    } catch (e) {
      setError(e);
    } finally {
      setLoading(false);
    }
  };

  // initial load
  const [started, setStarted] = useState(false);
  if (q && !started) {
    setStarted(true);
    run("");
  }

  const loadMore = async () => {
    if (!token) return;
    setLoading(true);
    try {
      const r = await api.searchNext(token, itct);
      setItems((prev) => dedupeItems([...prev, ...(r.Items ?? [])]));
      setToken(r.Continuation ?? "");
      setItct(r.ContinuationItct ?? "");
    } catch (e) {
      setError(e);
    } finally {
      setLoading(false);
    }
  };

  const chips = useMemo(() => {
    const fromResp = data?.Filters?.map((c) => ({ Label: c.Label, Selected: FILTERS.find((f) => f.key === filter)?.label === c.Label }));
    return fromResp?.length ? fromResp : FILTERS.map((f) => ({ Label: f.label, Selected: f.key === filter }));
  }, [data, filter]);

  const pick = (label: string) => {
    const f = FILTERS.find((x) => x.label === label);
    if (f) run(f.key);
    else {
      // label from server chips (localized) — map by known english labels only
      run("");
    }
  };

  if (!q) return <p className="muted">Type in the search box above.</p>;
  if (error && !data) return <ErrorBox error={error} onRetry={() => run(filter)} />;

  return (
    <div>
      <h1 className="page-title">Results for “{q}”</h1>
      <ChipsRow chips={chips} onPick={pick} activeLabel={FILTERS.find((f) => f.key === filter)?.label} />
      {loading && items.length === 0 ? (
        <Spinner label="Searching…" />
      ) : (
        <>
          {data?.TopResult && filter === "" && (
            <div className="top-result">
              <h2>Top result</h2>
              <TopResultRow item={data.TopResult} />
            </div>
          )}
          <div className="row-list">
            {items.map((it, i) => (
              <ItemRow key={i} item={it} index={i}
                selectable={!!it.VideoID} selected={sel.has(it.VideoID ?? "")}
                onToggleSelect={() => toggleSel(it.VideoID ?? "")} />
            ))}
          </div>
          {items.length === 0 && <p className="muted">No results.</p>}
          <LoadMoreButton hasMore={!!token} loading={loading} onClick={loadMore} />
          <BulkAddBar count={sel.size} videoIds={[...sel]} onClear={clearSel} />
        </>
      )}
    </div>
  );
}

function TopResultRow({ item }: { item: Item }) {
  return (
    <div className="top-card">
      <ItemRow item={item} />
    </div>
  );
}
