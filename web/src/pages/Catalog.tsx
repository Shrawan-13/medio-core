import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { api, type ChartsPage, type Page } from "../api";
import { ErrorBox, ItemCard, PageHeader, SectionView, Spinner, useFetch } from "../components";

export function Charts() {
  const [country, setCountry] = useState<string | undefined>(undefined);
  const { data, error, loading, retry } = useFetch<ChartsPage>(() => api.charts(country), [country]);
  if (loading && !data) return <Spinner label="Loading charts…" />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;
  const page = data.Page;
  return (
    <div>
      <PageHeader page={page} />
      <div className="toolbar">
        <label>
          Country{" "}
          <select value={country ?? data.Countries?.find((c) => c.Selected)?.Code ?? ""} onChange={(e) => setCountry(e.target.value || undefined)}>
            <option value="">Auto ({data.SelectedCountry ?? "region"})</option>
            {data.Countries?.map((c) => (
              <option key={c.Code || c.Label} value={c.Code}>
                {c.Label}{c.Code ? ` (${c.Code})` : ""}
              </option>
            ))}
          </select>
        </label>
        <span className="muted">{data.Countries?.length ?? 0} countries</span>
      </div>
      {page.Sections?.map((s, i) => <SectionView key={i} section={s} />)}
    </div>
  );
}

export function Moods() {
  const { data, error, loading, retry } = useFetch<Page>(() => api.moods(), []);
  if (loading) return <Spinner label="Loading moods & genres…" />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;
  return (
    <div>
      <PageHeader page={data} />
      {data.Sections?.map((s, i) => (
        <section key={i} className="section">
          {s.Title && <h2>{s.Title}</h2>}
          <div className="tile-grid">
            {(s.Items ?? []).map((it, j) => (
              <Link key={j} className="tile" to={`/mood?params=${encodeURIComponent(it.BrowseParams ?? "")}`}>
                {it.Title}
                <span className="tile-sub">{it.Subtitle ?? ""}</span>
              </Link>
            ))}
          </div>
        </section>
      ))}
      {(!data.Sections || data.Sections.length === 0) && data.Items?.length ? (
        <div className="tile-grid">
          {data.Items.map((it, j) => (
            <Link key={j} className="tile" to={`/mood?params=${encodeURIComponent(it.BrowseParams ?? "")}`}>{it.Title}</Link>
          ))}
        </div>
      ) : null}
    </div>
  );
}

export function MoodCategory() {
  const params = new URLSearchParams(window.location.hash.split("?")[1] ?? "").get("params") ?? "";
  const { data, error, loading, retry } = useFetch<Page>(() => api.mood(params), [params]);
  if (loading) return <Spinner label="Loading category…" />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;
  return (
    <div>
      <PageHeader page={data} />
      {data.Sections?.map((s, i) => <SectionView key={i} section={s} />)}
      {data.Continuation && <MoodMore token={data.Continuation} />}
    </div>
  );
}

function MoodMore({ token }: { token: string }) {
  const [page, setPage] = useState<Page | null>(null);
  if (page) return <>{page.Sections?.map((s, i) => <SectionView key={i} section={s} />)}</>;
  return (
    <button className="btn" onClick={async () => setPage(await api.browseNext(token))}>
      Load more
    </button>
  );
}

export { ItemCard };
