import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useAuth } from "../hooks/useAuth";
import { API_BASE } from "../lib/config";
import type {
  LyricsDetail,
  LyricsMatch,
  LyricsSearchResponse,
  LyricsView,
  VideoResult,
} from "../lib/songSearchTypes";

type Props = {
  song: VideoResult;
  onClose: () => void;
};

export function LyricsModal({ song, onClose }: Props) {
  const { token, logout } = useAuth();
  const navigate = useNavigate();

  const [matches, setMatches] = useState<LyricsMatch[]>([]);
  const [matchesLoading, setMatchesLoading] = useState(false);
  const [matchesError, setMatchesError] = useState("");
  const [view, setView] = useState<LyricsView>({ status: "idle" });

  // Close on Escape
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  // Search lyrics for the selected song
  useEffect(() => {
    if (!token) return;
    const controller = new AbortController();
    let active = true;
    const q = `${song.Title} ${song.Artist}`.toLowerCase();
    setMatches([]);
    setMatchesError("");
    setMatchesLoading(true);
    setView({ status: "idle" });

    fetch(`${API_BASE}/lyrics/search?q=${encodeURIComponent(q)}`, {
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
          throw new Error(detail || `Could not search lyrics (${response.status}).`);
        }
        return (await response.json()) as LyricsSearchResponse;
      })
      .then((data) => {
        if (!active || !data) return;
        if (!Array.isArray(data.results)) {
          throw new Error("The server returned an unexpected lyrics response.");
        }
        setMatches(data.results);
      })
      .catch((cause: unknown) => {
        if (!active || (cause instanceof DOMException && cause.name === "AbortError")) return;
        setMatchesError(cause instanceof Error ? cause.message : "Could not search lyrics. Please try again.");
      })
      .finally(() => {
        if (active) setMatchesLoading(false);
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [logout, navigate, song, token]);

  // Load selected lyric detail
  useEffect(() => {
    if (!token || view.status !== "loading") return;
    const controller = new AbortController();
    let active = true;
    const match = view.match;

    fetch(`${API_BASE}/lyrics/${match.id}`, {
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
          throw new Error(detail || `Could not load lyrics (${response.status}).`);
        }
        return (await response.json()) as LyricsDetail;
      })
      .then((data) => {
        if (!active || !data) return;
        setView({ status: "ready", match, detail: data });
      })
      .catch((cause: unknown) => {
        if (!active || (cause instanceof DOMException && cause.name === "AbortError")) return;
        const message = cause instanceof Error ? cause.message : "Could not load lyrics. Please try again.";
        setView({ status: "error", match, message });
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [logout, navigate, token, view]);

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="Lyrics"
      onClick={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
      style={{
        position: "fixed",
        inset: 0,
        background: "rgba(0,0,0,0.6)",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        padding: 16,
        zIndex: 1000,
      }}
    >
      <div
        style={{
          width: "100%",
          maxWidth: 720,
          maxHeight: "85vh",
          overflow: "auto",
          background: "var(--surface, #1c1c1c)",
          color: "inherit",
          borderRadius: 16,
          padding: 24,
          display: "flex",
          flexDirection: "column",
          gap: 16,
        }}
      >
        <div className="library-title-row" style={{ margin: 0 }}>
          <div>
            <p className="upload-eyebrow">LYRICS</p>
            <h2>{song.Title}</h2>
            <p className="library-subtitle">by {song.Artist}</p>
          </div>
          <button className="library-clear" type="button" onClick={onClose}>
            Close
          </button>
        </div>

        {matchesLoading && <p className="library-subtitle">Searching lyrics…</p>}

        {!matchesLoading && matchesError && (
          <p className="library-subtitle" style={{ color: "tomato" }}>{matchesError}</p>
        )}

        {!matchesLoading && !matchesError && matches.length === 0 && view.status === "idle" && (
          <p className="library-subtitle">No lyrics matches found for this track.</p>
        )}

        {!matchesLoading && !matchesError && matches.length > 0 && view.status !== "ready" && (
          <div className="library-song-list">
            {matches.map((match, index) => {
              const isActive =
                (view.status === "loading" || view.status === "error") && view.match.id === match.id;
              return (
                <article
                  key={match.id}
                  className={`library-song-row${isActive ? " is-selected" : ""}`}
                  role="button"
                  tabIndex={0}
                  aria-pressed={isActive}
                  onClick={() => setView({ status: "loading", match })}
                  onKeyDown={(event) => {
                    if (event.key === "Enter" || event.key === " ") {
                      event.preventDefault();
                      setView({ status: "loading", match });
                    }
                  }}
                >
                  <div className="library-track">
                    <span className="library-track-index">{String(index + 1).padStart(2, "0")}</span>
                    <span className="library-art" aria-hidden="true">♪</span>
                    <div className="library-track-copy">
                      <strong>{match.name}</strong>
                      <small>{match.artist}</small>
                    </div>
                  </div>
                  <span className="library-album">{match.album_name || "—"}</span>
                  <span className="library-format">score {match.match_score.toFixed(2)}</span>
                  <span className="library-date">
                    {view.status === "loading" && view.match.id === match.id
                      ? "Loading…"
                      : view.status === "error" && view.match.id === match.id
                      ? "Retry"
                      : "View lyrics"}
                  </span>
                  <span className="library-duration">—</span>
                </article>
              );
            })}
          </div>
        )}

        {view.status === "error" && (
          <p className="library-subtitle" style={{ color: "tomato" }}>{view.message}</p>
        )}

        {view.status === "ready" && (
          <>
            <div className="library-title-row" style={{ margin: 0 }}>
              <div>
                <p className="upload-eyebrow">{view.detail.ArtistName}</p>
                <h3>{view.detail.TrackName}</h3>
                <p className="library-subtitle">
                  {view.detail.AlbumName || "Single"}
                  {view.detail.Instrumental ? " · Instrumental" : ""}
                </p>
              </div>
              <button
                className="library-clear"
                type="button"
                onClick={() => setView({ status: "idle" })}
              >
                Back to matches
              </button>
            </div>
            <div className="library-lyrics-panel">
              {(view.detail.PlainLyrics || "").trim() || "No lyrics available."}
            </div>
          </>
        )}
      </div>
    </div>
  );
}