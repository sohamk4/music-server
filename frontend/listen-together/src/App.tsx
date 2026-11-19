import { useCallback, useEffect, useRef, useState } from "react";
import { AudioPlayer, streamUrl } from "./components/AudioPlayer";
import { ConnectionBar } from "./components/ConnectionBar";
import { PlaybackPanel } from "./components/PlaybackPanel";
import { Chat, type ChatEntry } from "./components/Chat";
import { useClockSync } from "./hooks/useClockSync";
import { useRoomSocket } from "./hooks/useRoomSocket";
import { computePositionSec, formatPlayhead } from "./lib/playback";
import { DRIFT_THRESHOLD_SEC, SYNC_INTERVAL_MS } from "./lib/config";
import type { PlaybackState } from "./lib/types";

const HTML_MEDIA_HAVE_METADATA = 1;

export default function App() {
  const [room, setRoom] = useState("general");
  const [logs, setLogs] = useState<ChatEntry[]>([]);
  const [current, setCurrent] = useState<PlaybackState | null>(null);
  const [joined, setJoined] = useState(false);
  const [showJoin, setShowJoin] = useState(false);
  const [playhead, setPlayhead] = useState("—");
  const [clockLabel, setClockLabel] = useState("—");

  const { offsetMs, updateFromServerNow, serverNowMs } = useClockSync();
  const playerRef = useRef<HTMLAudioElement>(null);
  const currentSongRef = useRef<number | null>(null);

  const pushLog = useCallback((text: string, kind: ChatEntry["kind"] = "user") => {
    setLogs((prev) => [...prev, { id: Date.now() + Math.random(), kind, text }]);
  }, []);

  // -- Server-driven state -> <audio> ---------------------------------
  const applyPlayback = useCallback(
    (state: PlaybackState) => {
      updateFromServerNow(state.server_now);
      setCurrent(state);
      const el = playerRef.current;
      if (!el) return;

      if (state.song_id == null) {
        el.pause();
        el.removeAttribute("src");
        el.load();
        currentSongRef.current = null;
        return;
      }

      const id = Number(state.song_id);
      const changed = id !== currentSongRef.current;
      if (changed) {
        currentSongRef.current = id;
        el.pause();
        el.src = streamUrl(id);
        el.load();
      }

      const targetSec = computePositionSec(state, serverNowMs());

      if (!state.is_playing) {
        el.pause();
        el.currentTime = targetSec;
        return;
      }

      const drift = Math.abs((el.currentTime || 0) - targetSec);
      if (changed || el.paused || drift > DRIFT_THRESHOLD_SEC) {
        try { el.currentTime = targetSec; } catch {}
      }

      if (joined) {
        el.play().catch(() => setShowJoin(true));
      } else {
        setShowJoin(true);
      }
    },
    [joined, serverNowMs, updateFromServerNow],
  );

  // -- WebSocket hook -------------------------------------------------
  const { status, connect, disconnect, send } = useRoomSocket({
    onPlayback: applyPlayback,
    onChat: (msg) => {
      let sender = msg.name || "User";
      let content = msg.content ?? msg.message ?? "";
      if (typeof msg.message === "string") {
        try {
          const parsed = JSON.parse(msg.message);
          sender = parsed.name ?? sender;
          content = parsed.content ?? content;
        } catch {}
      }
      pushLog(`${sender}: ${content}`);
    },
    onSysLog: (text) => pushLog(text, "sys"),
    onErrorLog: (text) => pushLog(text, "err"),
  });

  // -- Drift correction + playhead ticker -----------------------------
  useEffect(() => {
    const tick = setInterval(() => {
      if (!current) { setPlayhead("—"); return; }
      const sec = computePositionSec(current, serverNowMs());
      setPlayhead(formatPlayhead(sec));

      if (joined && current.is_playing && playerRef.current
          && !playerRef.current.paused
          && playerRef.current.readyState >= HTML_MEDIA_HAVE_METADATA) {
        const target = sec;
        const drift = playerRef.current.currentTime - target;
        if (Math.abs(drift) > DRIFT_THRESHOLD_SEC) {
          try { playerRef.current.currentTime = target; } catch {}
        }
      }
    }, SYNC_INTERVAL_MS);

    const fast = setInterval(() => {
      if (!current) return;
      setPlayhead(formatPlayhead(computePositionSec(current, serverNowMs())));
    }, 500);

    return () => { clearInterval(tick); clearInterval(fast); };
  }, [current, joined, serverNowMs]);

  useEffect(() => {
    setClockLabel(`${offsetMs >= 0 ? "+" : ""}${Math.round(offsetMs)} ms`);
  }, [offsetMs]);

  // -- User actions ---------------------------------------------------
  const onPlay = (songId: number) => {
    if (!Number.isInteger(songId) || songId <= 0) return;
    setJoined(true);
    setShowJoin(false);
    const el = playerRef.current;
    if (el) {
      if (currentSongRef.current !== songId) {
        currentSongRef.current = songId;
        el.src = streamUrl(songId);
        el.load();
      }
      el.play().catch(() => setShowJoin(true));
    }
    send({ type: "play", song_id: songId });
  };

  const onJoin = async () => {
    setJoined(true);
    setShowJoin(false);
    const el = playerRef.current;
    if (!el || !current) return;
    el.currentTime = computePositionSec(current, serverNowMs());
    if (current.is_playing) {
      try { await el.play(); }
      catch (e) {
        setShowJoin(true);
        pushLog(`Playback failed: ${(e as Error).message}`, "err");
      }
    }
  };

  const connected = status === "connected";

  return (
    <main className="app">
      <h1>🎵 Listen Together</h1>

      <ConnectionBar
        room={room}
        onRoomChange={setRoom}
        status={status}
        onConnect={() => connect(room)}
        onDisconnect={disconnect}
      />

      <div id="status" className={connected ? "connected" : "disconnected"}>
        {status}
      </div>
      <div>Clock offset: <span className="mono">{clockLabel}</span></div>
      <div>Server playhead: <span className="mono">{playhead}</span></div>

      {showJoin && (
        <button id="join-btn" className="visible" onClick={onJoin}>
          ▶ Join listening
        </button>
      )}

      <AudioPlayer
        ref={playerRef}
        onError={(text) => pushLog(text, "err")}
      />

      <PlaybackPanel
        disabled={!connected}
        currentSongId={current?.song_id ?? null}
        onPlay={onPlay}
        onPause={() => send({ type: "pause" })}
        onResume={() => {
          setJoined(true);
          send({ type: "resume" });
          if (current?.is_playing) {
            const el = playerRef.current;
            if (el) {
              el.currentTime = computePositionSec(current, serverNowMs());
              el.play().catch(() => setShowJoin(true));
            }
          }
        }}
        onSeek={(offsetMs) => send({ type: "seek", offset_ms: offsetMs })}
      />

      <Chat
        entries={logs}
        disabled={!connected}
        onSend={(text) => send({ type: "chat", content: text })}
      />
    </main>
  );
}