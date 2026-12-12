import { useEffect, useMemo, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { useAuth } from "../hooks/useAuth";
import { API_BASE } from "../lib/config";
import { Header } from "../components/Header";
import { SongSearchResultList } from "../components/SongSearchResultList";
import { LyricsModal } from "../components/LyricsModal";
import type { VideoResult, VideoSearchResponse } from "../lib/songSearchTypes";

const DEFAULT_LIMIT = 5;
const MAX_LIMIT = 30;

export function SongSearchPage() {
  const { token, logout } = useAuth();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();

  const [searchDraft, setSearchDraft] = useState(searchParams.get("q") ?? "");
  const limitParam = Number(searchParams.get("limit"));
  const [limitDraft, setLimitDraft] = useState(
    Number.isInteger(limitParam) && limitParam > 0 ? limitParam : DEFAULT_LIMIT
  );

  const [results, setResults] = useState<VideoResult[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [selected, setSelected] = useState<VideoResult | null>(null);

  const queryString = searchParams.toString();
  const params = useMemo(() => new URLSearchParams(queryString), [queryString]);
  const query = params.get("q") ?? "";
  const limitRaw = Number(params.get("limit"));
  const limit =
    Number.isInteger(limitRaw) && limitRaw > 0
      ? Math.min(limitRaw, MAX_LIMIT)
      : DEFAULT_LIMIT;

  useEffect(() => {
    setSearchDraft(query);
  }, [query]);

  useEffect(() => {
    if (!token) {
      logout();
      navigate("/login", { replace: true });
    }
  }, [logout, navigate, token]);

  // Video search
  useEffect(() => {
    if (!token || !query) {
      setResults([]);
      setError("");
      setLoading(false);
      return;
    }
    const controller = new AbortController();
    let active = true;
    setLoading(true);
    setError("");

    fetch(`${API_BASE}/songs/search?q=${encodeURIComponent(query)}&limit=${limit}`, {
      headers: { Authorization: `Bearer ${token}` },
      signal: controller.signal,
    })
      .then(async (response) => {
        if (response.status === 401 || response.status === 403) {
          logout();
          navigate("/login", { replace: true });
          return null;
        }
        if (!response.ok) {
          let detail = "";
          try {
            const body = (await response.json()) as {
              detail?: string;
              message?: string;
              error?: string;
            };
            detail = body.detail ?? body.message ?? body.error ?? "";
          } catch {
            /* ignore */
          }
          throw new Error(detail || `Could not search songs (${response.status}).`);
        }
        return (await response.json()) as VideoSearchResponse;
      })
      .then((data) => {
        if (!active || !data) return;
        if (!Array.isArray(data.results)) {
          throw new Error("The server returned an unexpected search response.");
        }
        setResults(data.results);
      })
      .catch((cause: unknown) => {
        if (!active || (cause instanceof DOMException && cause.name === "AbortError")) return;
        setError(cause instanceof Error ? cause.message : "Could not search songs. Please try again.");
        setResults([]);
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [limit, logout, navigate, query, token]);

  function handleSearchSubmit(event: React.FormEvent) {
    event.preventDefault();
    const nextQuery = searchDraft.trim();
    const safeLimit = Math.min(Math.max(1, Math.floor(limitDraft) || DEFAULT_LIMIT), MAX_LIMIT);
    setSelected(null);
    const next = new URLSearchParams(searchParams);
    if (nextQuery) next.set("q", nextQuery);
    else next.delete("q");
    next.set("limit", String(safeLimit));
    setSearchParams(next);
  }

  function clearSearch() {
    setSearchDraft("");
    setLimitDraft(DEFAULT_LIMIT);
    setSelected(null);
    setSearchParams({});
  }

  return (
    <main className="library-page">
      <Header active="songsdiscovery" />

      <section className="library-content">
        <div className="library-title-row">
          <div>
            <p className="upload-eyebrow">FIND NEW MUSIC</p>
            <h1>Search Songs</h1>
            <p className="library-subtitle">
              Search the catalog, then pick a track to view lyrics.
            </p>
          </div>
          <div className="library-count">
            <strong>{results.length}</strong>
            <span>{results.length === 1 ? "RESULT" : "RESULTS"}</span>
          </div>
        </div>

        <form className="library-filters" aria-label="Search songs" onSubmit={handleSearchSubmit}>
          <label className="library-search">
            <span aria-hidden="true">⌕</span>
            <input
              type="search"
              value={searchDraft}
              onChange={(event) => setSearchDraft(event.target.value)}
              placeholder="Search songs, artists, albums…"
              aria-label="Search songs"
            />
          </label>
          <label className="library-filter-field">
            <span>LIMIT</span>
            <input
              type="number"
              min={1}
              max={MAX_LIMIT}
              value={limitDraft}
              onChange={(event) => setLimitDraft(Number(event.target.value) || DEFAULT_LIMIT)}
              aria-label="Result limit"
            />
          </label>
          <button className="library-upload-link" type="submit">
            Search
          </button>
          {(query || searchDraft) && (
            <button className="library-clear" type="button" onClick={clearSearch}>
              Clear
            </button>
          )}
        </form>

        <SongSearchResultList
          results={results}
          loading={loading}
          error={error}
          query={query}
          selectedId={selected?.VideoID ?? null}
          onSelect={setSelected}
        />
      </section>

      {selected && (
        <LyricsModal song={selected} onClose={() => setSelected(null)} />
      )}

      <footer className="upload-footer">
        <span>LISTEN TOGETHER</span>
        <span>GOOD MUSIC IS BETTER SHARED</span>
      </footer>
    </main>
  );
}