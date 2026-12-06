import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { useAuth } from "../hooks/useAuth";
import { API_BASE } from "../lib/config";
import type { Song, SongsResponse } from "../lib/types";

const PAGE_SIZE = 10;

function formatDuration(seconds: number) {
  const safeSeconds = Number.isFinite(seconds) ? Math.max(0, Math.floor(seconds)) : 0;
  return `${String(Math.floor(safeSeconds / 60)).padStart(2, "0")}:${String(safeSeconds % 60).padStart(2, "0")}`;
}

function formatDate(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "—" : new Intl.DateTimeFormat(undefined, { year: "numeric", month: "short", day: "numeric" }).format(date);
}

export function SongsPage() {
  const { token, logout } = useAuth();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [searchDraft, setSearchDraft] = useState(searchParams.get("q") ?? "");
  const [songs, setSongs] = useState<Song[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const queryString = searchParams.toString();
  const filters = useMemo(() => new URLSearchParams(queryString), [queryString]);
  const artist = filters.get("artist") ?? "";
  const album = filters.get("album") ?? "";
  const query = filters.get("q") ?? "";
  const limitValue = Number(filters.get("limit"));
  const limit = Number.isInteger(limitValue) && limitValue > 0 ? Math.min(limitValue, 100) : PAGE_SIZE;
  const offsetValue = Number(filters.get("offset"));
  const offset = Number.isInteger(offsetValue) && offsetValue >= 0 ? offsetValue : 0;
  const currentPage = Math.floor(offset / limit) + 1;
  const totalPages = Math.max(1, Math.ceil(total / limit));
  const hasFilters = Boolean(query || artist || album);

  useEffect(() => {
    setSearchDraft(query);
  }, [query]);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      const nextQuery = searchDraft.trim();
      if (nextQuery === query) return;
      const next = new URLSearchParams(searchParams);
      if (nextQuery) next.set("q", nextQuery);
      else next.delete("q");
      next.delete("offset");
      setSearchParams(next);
    }, 400);
    return () => window.clearTimeout(timer);
  }, [query, searchDraft, searchParams, setSearchParams]);

  useEffect(() => {
    if (!token) {
      logout();
      navigate("/login", { replace: true });
      return;
    }
    const controller = new AbortController();
    let active = true;
    const params = new URLSearchParams(queryString);
    params.set("limit", String(limit));
    params.set("offset", String(offset));
    setLoading(true);
    setError("");
    fetch(`${API_BASE}/songs?${params.toString()}`, {
      headers: { Authorization: `Bearer ${token}` },
      signal: controller.signal,
    }).then(async (response) => {
      if (response.status === 401 || response.status === 403) {
        logout();
        navigate("/login", { replace: true });
        return null;
      }
      if (!response.ok) {
        let detail = "";
        try {
          const body = await response.json() as { detail?: string; message?: string; error?: string };
          detail = body.detail ?? body.message ?? body.error ?? "";
        } catch { /* The API may return a non-JSON error body. */ }
        throw new Error(detail || `Could not load songs (${response.status}).`);
      }
      return await response.json() as SongsResponse;
    }).then((data) => {
      if (!active || !data) return;
      if (!Array.isArray(data.items) || typeof data.total !== "number") {
        throw new Error("The server returned an unexpected songs response.");
      }
      setSongs(data.items);
      setTotal(data.total);
    }).catch((cause: unknown) => {
      if (!active || (cause instanceof DOMException && cause.name === "AbortError")) return;
      setError(cause instanceof Error ? cause.message : "Could not load songs. Please try again.");
      setSongs([]);
      setTotal(0);
    }).finally(() => {
      if (active) setLoading(false);
    });
    return () => { active = false; controller.abort(); };
  }, [limit, logout, navigate, offset, queryString, token]);

  function updateFilter(key: "artist" | "album", value: string) {
    const next = new URLSearchParams(searchParams);
    const cleanValue = value.trim();
    if (cleanValue) next.set(key, cleanValue);
    else next.delete(key);
    next.delete("offset");
    setSearchParams(next);
  }

  function goToPage(page: number) {
    const next = new URLSearchParams(searchParams);
    next.set("limit", String(limit));
    next.set("offset", String((page - 1) * limit));
    setSearchParams(next);
  }

  function clearFilters() {
    setSearchDraft("");
    setSearchParams({});
  }

  return (
    <main className="library-page">
      <header className="library-header">
        <Link className="upload-brand" to="/listen">
          <img
            className="brand-mark"
            src="/favicon.png"
            alt="Music Player"
          />
          Listen Together
        </Link>
        <nav aria-label="Main navigation">
          <Link className="library-nav-link active" to="/songs">Music library</Link>
          <Link className="library-nav-link" to="/listen">Listening room</Link>
          <Link className="library-upload-link" to="/upload">＋ Upload music</Link>
          <button className="library-logout" type="button" onClick={() => { logout(); navigate("/login", { replace: true }); }}>Log out</button>
        </nav>
      </header>

      <section className="library-content">
        <div className="library-title-row">
          <div><p className="upload-eyebrow">YOUR COLLECTION</p><h1>Your Music Library</h1><p className="library-subtitle">All the tracks ready to play together.</p></div>
          <div className="library-count"><strong>{total}</strong><span>{total === 1 ? "TRACK" : "TRACKS"}</span></div>
        </div>

        <section className="library-filters" aria-label="Filter songs">
          <label className="library-search"><span aria-hidden="true">⌕</span><input type="search" value={searchDraft} onChange={(event) => setSearchDraft(event.target.value)} placeholder="Search songs, artists, albums…" aria-label="Search songs" /></label>
          <label className="library-filter-field"><span>ARTIST</span><input value={artist} onChange={(event) => updateFilter("artist", event.target.value)} placeholder="Any artist" /></label>
          <label className="library-filter-field"><span>ALBUM</span><input value={album} onChange={(event) => updateFilter("album", event.target.value)} placeholder="Any album" /></label>
          {hasFilters && <button className="library-clear" type="button" onClick={clearFilters}>Clear filters</button>}
        </section>

        <div className="library-song-list">
          {[...songs]
            .sort((a, b) => Number(a.id) - Number(b.id))
            .map((song, _) => (
              <article className="library-song-row" key={song.id}>
                <div className="library-track">
                  <span className="library-track-index">{String(song.id).padStart(2, "0")}</span>
                  <span className="library-art" aria-hidden="true">♫</span>
                  <div className="library-track-copy">
                    <strong>{song.title}</strong>
                    <small>{song.artist}</small>
                  </div>
                </div>
                <span className="library-album">{song.album?.trim() || "Single"}</span>
                <span className="library-format">{song.format?.toUpperCase() || "—"}</span>
                <time className="library-date" dateTime={song.created_at}>{formatDate(song.created_at)}</time>
                <span className="library-duration">{formatDuration(song.duration)}</span>
              </article>
            ))}
        </div>
        {!loading && !error && total > 0 && <footer className="library-pagination"><span>Showing {offset + 1}–{Math.min(offset + songs.length, total)} of {total} tracks</span><div><button type="button" onClick={() => goToPage(currentPage - 1)} disabled={offset === 0}>← Previous</button><span>Page <strong>{currentPage}</strong> of {totalPages}</span><button type="button" onClick={() => goToPage(currentPage + 1)} disabled={currentPage >= totalPages}>Next →</button></div></footer>}
      </section>
      <footer className="upload-footer"><span>LISTEN TOGETHER</span><span>GOOD MUSIC IS BETTER SHARED</span></footer>
    </main>
  );
}
