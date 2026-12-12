import { formatDuration } from "../lib/songSearchFormat";
import type { VideoResult } from "../lib/songSearchTypes";

type Props = {
  results: VideoResult[];
  loading: boolean;
  error: string;
  query: string;
  selectedId: string | null;
  onSelect: (song: VideoResult) => void;
};

export function SongSearchResultList({ results, loading, error, query, selectedId, onSelect }: Props) {
  if (loading) {
    return (
      <div className="library-song-list">
        {Array.from({ length: 6 }).map((_, index) => (
          <article className="library-song-row" key={index} aria-hidden="true">
            <div className="library-track">
              <span className="library-track-index">{String(index + 1).padStart(2, "0")}</span>
              <span className="library-art">♫</span>
              <div className="library-track-copy">
                <strong>Loading…</strong>
                <small>&nbsp;</small>
              </div>
            </div>
            <span className="library-album">—</span>
            <span className="library-format">—</span>
            <span className="library-date">—</span>
            <span className="library-duration">—</span>
          </article>
        ))}
      </div>
    );
  }

  if (error) {
    return (
      <div className="library-song-list">
        <article className="library-song-row">
          <div className="library-track">
            <span className="library-art" aria-hidden="true">!</span>
            <div className="library-track-copy">
              <strong>Search failed</strong>
              <small>{error}</small>
            </div>
          </div>
        </article>
      </div>
    );
  }

  if (!query) {
    return (
      <div className="library-song-list">
        <article className="library-song-row">
          <div className="library-track">
            <span className="library-art" aria-hidden="true">⌕</span>
            <div className="library-track-copy">
              <strong>Start typing to search</strong>
              <small>Find songs, artists, and albums to view lyrics.</small>
            </div>
          </div>
        </article>
      </div>
    );
  }

  if (results.length === 0) {
    return (
      <div className="library-song-list">
        <article className="library-song-row">
          <div className="library-track">
            <span className="library-art" aria-hidden="true">♫</span>
            <div className="library-track-copy">
              <strong>No results for “{query}”</strong>
              <small>Try a different spelling or a broader search term.</small>
            </div>
          </div>
        </article>
      </div>
    );
  }

  return (
    <div className="library-song-list">
      {results.map((song, index) => {
        const isSelected = selectedId === song.VideoID;
        return (
          <article
            key={song.VideoID}
            className={`library-song-row${isSelected ? " is-selected" : ""}`}
            role="button"
            tabIndex={0}
            aria-pressed={isSelected}
            onClick={() => onSelect(song)}
            onKeyDown={(event) => {
              if (event.key === "Enter" || event.key === " ") {
                event.preventDefault();
                onSelect(song);
              }
            }}
          >
            <div className="library-track">
              <span className="library-track-index">{String(index + 1).padStart(2, "0")}</span>
              <img
                className="library-art"
                src={song.Thumbnail}
                alt=""
                loading="lazy"
                referrerPolicy="no-referrer"
              />
              <div className="library-track-copy">
                <strong>
                  {song.Title}
                  {song.IsExplicit && (
                    <span className="library-explicit" title="Explicit">E</span>
                  )}
                </strong>
                <small>{song.Artist}</small>
              </div>
            </div>
            <span className="library-album">{song.AlbumName?.trim() || "Single"}</span>
            <span className="library-format">{song.ViewCountStr} views</span>
            <span className="library-date">{isSelected ? "Selected" : "View lyrics"}</span>
            <span className="library-duration">
              {song.DurationStr || formatDuration(song.DurationSec)}
            </span>
          </article>
        );
      })}
    </div>
  );
}