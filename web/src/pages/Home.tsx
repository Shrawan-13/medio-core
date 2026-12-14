import { useState } from "react";
import { useParams } from "react-router-dom";
import { api, type Page } from "../api";
import { ChipsRow, ErrorBox, PageView, Spinner, useFetch } from "../components";

export function Home() {
  const [params, setParams] = useState<string | undefined>(undefined);
  const [label, setLabel] = useState<string>("");
  const { data, error, loading, retry } = useFetch<Page>(() => api.home(params), [params]);
  if (loading && !data) return <Spinner label="Loading home…" />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;

  const pick = (l: string) => {
    const chip = data.Chips?.find((c) => c.Label === l);
    setLabel(l);
    setParams(chip?.BrowseParams || undefined);
  };

  return (
    <div>
      {data.Chips && data.Chips.length > 0 && (
        <ChipsRow chips={data.Chips} onPick={pick} activeLabel={label} />
      )}
      <PageView page={data} />
      {data.Continuation && (
        <HomeMore token={data.Continuation} />
      )}
    </div>
  );
}

function HomeMore({ token }: { token: string }) {
  const [page, setPage] = useState<Page | null>(null);
  const [busy, setBusy] = useState(false);
  if (page) return <PageView page={page} />;
  return (
    <button
      className="btn"
      disabled={busy}
      onClick={async () => {
        setBusy(true);
        try {
          setPage(await api.browseNext(token));
        } catch {
          setBusy(false);
        }
      }}
    >
      {busy ? "Loading…" : "Load more sections"}
    </button>
  );
}

export function GenericPage({ kind }: { kind: "explore" | "new-releases" | "podcasts" }) {
  const { data, error, loading, retry } = useFetch<Page>(
    () => (kind === "explore" ? api.explore() : kind === "new-releases" ? api.newReleases() : api.podcasts()),
    [kind],
  );
  if (loading) return <Spinner label={`Loading ${kind}…`} />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;
  return <PageView page={data} />;
}

export function BrowseRoute() {
  const { id } = useParams();
  const params = new URLSearchParams(window.location.hash.split("?")[1] ?? "").get("params") ?? undefined;
  const { data, error, loading, retry } = useFetch<Page>(() => api.browse(decodeURIComponent(id ?? ""), params), [id, params]);
  if (loading) return <Spinner />;
  if (error) return <ErrorBox error={error} onRetry={retry} />;
  if (!data) return null;
  return <PageView page={data} />;
}
