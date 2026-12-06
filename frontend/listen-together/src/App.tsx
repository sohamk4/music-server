import { useCallback, useEffect, useRef, useState } from "react";
import { BrowserRouter, Link, Navigate, Route, Routes, useNavigate } from "react-router-dom";
import { AudioPlayer, streamUrl } from "./components/AudioPlayer";
import { ConnectionBar } from "./components/ConnectionBar";
import { PlaybackPanel } from "./components/PlaybackPanel";
import { Chat, type ChatEntry } from "./components/Chat";
import { useClockSync } from "./hooks/useClockSync";
import { useRoomSocket } from "./hooks/useRoomSocket";
import { computePositionSec, formatPlayhead } from "./lib/playback";
import { DRIFT_THRESHOLD_SEC, SYNC_INTERVAL_MS } from "./lib/config";
import type { PlaybackState } from "./lib/types";
import { AuthPage } from "./components/AuthPages";
import { ProtectedRoute } from "./components/ProtectedRoute";
import { AuthProvider } from "./context/AuthContext";
import { useAuth } from "./hooks/useAuth";
import { UploadPage } from "./components/UploadPage";
import { SongsPage } from "./components/SongsPage";

const HTML_MEDIA_HAVE_METADATA = 1;

function ListenRoom() {
  const { logout, token } = useAuth();
  const navigate = useNavigate();
  const [room, setRoom] = useState("general");
  const [logs, setLogs] = useState<ChatEntry[]>([]);
  const [current, setCurrent] = useState<PlaybackState | null>(null);
  const [joined, setJoined] = useState(false);
  const [showJoin, setShowJoin] = useState(false);
  const [playhead, setPlayhead] = useState("â€”");
  const [clockLabel, setClockLabel] = useState("â€”");

  const { offsetMs, updateFromServerNow, serverNowMs } = useClockSync();
  const playerRef = useRef<HTMLAudioElement>(null);
  const currentSongRef = useRef<number | null>(null);
  const streamUrlRef = useRef<string | null>(null);
  const streamRequestRef = useRef(0);
  const playbackRef = useRef<PlaybackState | null>(null);
  const joinedRef = useRef(false);

  const pushLog = useCallback((text: string, kind: ChatEntry["kind"] = "user") => {
    setLogs((prev) => [...prev, { id: Date.now() + Math.random(), kind, text }]);
  }, []);

  const loadSong = useCallback(async (songId: number) => {
    const requestId = ++streamRequestRef.current;
    try {
      const response = await fetch(streamUrl(songId), {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      });
      if (requestId !== streamRequestRef.current) return;
      if (response.status === 401 || response.status === 403) {
        logout();
        navigate("/login", { replace: true });
        return;
      }
      if (!response.ok) throw new Error(`Stream request failed (${response.status}).`);
      const audioBlob = await response.blob();
      if (requestId !== streamRequestRef.current) return;
      const el = playerRef.current;
      if (!el) return;
      if (streamUrlRef.current) URL.revokeObjectURL(streamUrlRef.current);
      const objectUrl = URL.createObjectURL(audioBlob);
      streamUrlRef.current = objectUrl;
      el.src = objectUrl;
      el.addEventListener("loadedmetadata", () => {
        if (requestId !== streamRequestRef.current) return;
        const playback = playbackRef.current;
        if (playback?.song_id == null || Number(playback.song_id) !== songId) return;
        el.currentTime = computePositionSec(playback, serverNowMs());
        if (joinedRef.current && playback.is_playing) {
          el.play().catch(() => setShowJoin(true));
        } else if (playback.is_playing) {
          setShowJoin(true);
        }
      }, { once: true });
      el.load();
    } catch (cause) {
      if (requestId === streamRequestRef.current) {
        pushLog(`Stream failed: ${cause instanceof Error ? cause.message : "Request error"}`, "err");
      }
    }
  }, [logout, navigate, pushLog, serverNowMs, token]);

  useEffect(() => () => {
    streamRequestRef.current += 1;
    if (streamUrlRef.current) URL.revokeObjectURL(streamUrlRef.current);
  }, []);

  // -- Server-driven state -> <audio> ---------------------------------
  const applyPlayback = useCallback(
    (state: PlaybackState) => {
      updateFromServerNow(state.server_now);
      setCurrent(state);
      playbackRef.current = state;
      const el = playerRef.current;
      if (!el) return;

      if (state.song_id == null) {
        streamRequestRef.current += 1;
        el.pause();
        el.removeAttribute("src");
        el.load();
        if (streamUrlRef.current) URL.revokeObjectURL(streamUrlRef.current);
        streamUrlRef.current = null;
        currentSongRef.current = null;
        return;
      }

      const id = Number(state.song_id);
      const changed = id !== currentSongRef.current;
      if (changed) {
        currentSongRef.current = id;
        el.pause();
        void loadSong(id);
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
    [joined, loadSong, serverNowMs, updateFromServerNow],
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
      if (!current) { setPlayhead("â€”"); return; }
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
    joinedRef.current = true;
    setShowJoin(false);
    const el = playerRef.current;
    if (el) {
      if (currentSongRef.current !== songId) {
        currentSongRef.current = songId;
        void loadSong(songId);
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
    joinedRef.current = true;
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
    <main className="listening-page">
      <header className="listen-header library-header">
        <Link className="upload-brand" to="/listen">
          <img
            className="brand-mark"
            src="/favicon.png"
            alt="Music Player"
          />
          Listen Together
        </Link>
        <nav aria-label="Main navigation">
          <Link className="library-nav-link" to="/songs">Music library</Link>
          <Link className="library-nav-link active" to="/listen">Listening room</Link>
          <Link className="library-upload-link" to="/upload">＋ Upload music</Link>
          <button className="library-logout" type="button" onClick={() => { logout(); navigate("/login", { replace: true }); }}>Log out</button>
        </nav>
      </header>

      <section className="listening-content">
        <div className="listening-title-row"><div><p className="upload-eyebrow">SYNCHRONIZED LISTENING</p><h1>Listen together.</h1><p className="library-subtitle">Meet in a room and share the same moment in music.</p></div><span className={`room-status ${status}`}><i />{status}</span></div>
        <div className="listening-grid"><div className="listening-main-column"><section className="listening-card room-card">
          <div className="listening-card-heading"><div><p className="listening-card-kicker">YOUR SESSION</p><h2>Listening room</h2><p>Enter a room name to join friends or start a room of your own.</p></div>
          <img
            className="brand-mark"
            src="/favicon.png"
            alt="Music Player"
          />
          </div>
      <ConnectionBar
        room={room}
        onRoomChange={setRoom}
        status={status}
        onConnect={() => connect(room)}
        onDisconnect={disconnect}
      />
          <div className="room-meta"><span>{connected ? "Room is live" : "Ready when you are"}</span><span>Clock sync <strong>{clockLabel}</strong></span></div>
        </section>

      <section className="listening-card player-card">
        <div className="listening-card-heading player-heading"><div><p className="listening-card-kicker">NOW PLAYING</p><h2>{current?.song_id != null ? `Track ${current.song_id}` : "Choose a track"}</h2><p>{current?.is_playing ? "Playing in sync with your room" : "Playback controls are shared with everyone"}</p></div><span className={`playing-art${current?.is_playing ? " is-playing" : ""}`} aria-hidden="true"><i /><i /><i /><i /><i /></span></div>
      <div id="status" className={connected ? "connected" : "disconnected"}>
        {status}
      </div>
      <div>Clock offset: <span className="mono">{clockLabel}</span></div>
      <div>Server playhead: <span className="mono">{playhead}</span></div>

      {showJoin && (
        <button id="join-btn" className="visible" onClick={onJoin}>
          <img
            className="brand-mark"
            src="/favicon.png"
            alt="Music Player"
          /> Join listening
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
          joinedRef.current = true;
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
        <div className="playback-readouts"><span>SERVER PLAYHEAD <strong>{playhead}</strong></span><span>ROOM <strong>{room || "â€”"}</strong></span></div>
      </section></div>

      <section className="listening-card chat-card"><div className="listening-card-heading"><div><p className="listening-card-kicker">IN THE ROOM</p><h2>Conversation</h2><p>Send a note to everyone listening.</p></div><span className="chat-count">{logs.length}</span></div>
      <Chat
        entries={logs}
        disabled={!connected}
        onSend={(text) => send({ type: "chat", content: text })}
      />
      {!connected && <p className="chat-hint">Connect to a room to start chatting.</p>}
      </section></div>
      </section>
      <footer className="upload-footer"><span>LISTEN TOGETHER</span><span>GOOD MUSIC IS BETTER SHARED</span></footer>
    </main>
  );
}

function PublicOnly({ page }: { page: "login" | "register" }) {
  const { isAuthenticated } = useAuth();
  return isAuthenticated ? <Navigate to="/listen" replace /> : <AuthPage page={page} />;
}

function AppRoutes() {
  const { isAuthenticated } = useAuth();
  return (
    <Routes>
      <Route path="/login" element={<PublicOnly page="login" />} />
      <Route path="/register" element={<PublicOnly page="register" />} />
      <Route element={<ProtectedRoute />}><Route path="/listen" element={<ListenRoom />} /></Route>
      <Route element={<ProtectedRoute />}><Route path="/upload" element={<UploadPage />} /></Route>
      <Route element={<ProtectedRoute />}><Route path="/songs" element={<SongsPage />} /></Route>
      <Route path="/" element={<Navigate to={isAuthenticated ? "/listen" : "/login"} replace />} />
      <Route path="*" element={<Navigate to={isAuthenticated ? "/listen" : "/login"} replace />} />
    </Routes>
  );
}

export default function App() {
  return <AuthProvider><BrowserRouter><AppRoutes /></BrowserRouter></AuthProvider>;
}
