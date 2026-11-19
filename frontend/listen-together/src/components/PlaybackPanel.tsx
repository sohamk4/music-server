import { useEffect, useRef, useState } from "react";

type Props = {
  disabled: boolean;
  currentSongId: number | null;
  onPlay: (songId: number) => void;
  onPause: () => void;
  onResume: () => void;
  onSeek: (offsetMs: number) => void;
};

export function PlaybackPanel(p: Props) {
  const [songId, setSongId] = useState(String(p.currentSongId ?? 1));
  const [seekMs, setSeekMs] = useState(0);
  const lastServerId = useRef<number | null>(p.currentSongId);

  // Only overwrite the input when the *server* tells us a different song
  // is playing — not on every render.
  useEffect(() => {
    if (p.currentSongId !== null && p.currentSongId !== lastServerId.current) {
      lastServerId.current = p.currentSongId;
      setSongId(String(p.currentSongId));
    }
  }, [p.currentSongId]);

  return (
    <>
      <div className="row">
        <input
          type="number" min={1} value={songId}
          onChange={(e) => setSongId(e.target.value)}
        />
        <button
          disabled={p.disabled}
          onClick={() => {
            const n = Number(songId);
            if (Number.isInteger(n) && n > 0) p.onPlay(n);
          }}
        >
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