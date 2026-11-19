import { useState } from "react";

type Props = {
  disabled: boolean;
  currentSongId: number | null;
  onPlay: (songId: number) => void;
  onPause: () => void;
  onResume: () => void;
  onSeek: (offsetMs: number) => void;
};

export function PlaybackPanel(p: Props) {
  const [songId, setSongId] = useState(
    String(p.currentSongId ?? 1),
  );
  const [seekMs, setSeekMs] = useState(0);

  // Keep the input in sync when the server changes the song.
  if (p.currentSongId !== null && Number(songId) !== p.currentSongId) {
    setSongId(String(p.currentSongId));
  }

  return (
    <>
      <div className="row">
        <input
          type="number" min={1} value={songId}
          onChange={(e) => setSongId(e.target.value)}
        />
        <button disabled={p.disabled} onClick={() => p.onPlay(Number(songId))}>
          Play
        </button>
        <button disabled={p.disabled} onClick={p.onPause}>Pause</button>
        <button disabled={p.disabled} onClick={p.onResume}>Resume</button>
      </div>
      <div className="row">
        <input
          type="number" min={0} step={1000} value={seekMs}
          onChange={(e) => setSeekMs(Number(e.target.value))}
        />
        <button disabled={p.disabled} onClick={() => p.onSeek(seekMs)}>
          Seek
        </button>
      </div>
    </>
  );
}