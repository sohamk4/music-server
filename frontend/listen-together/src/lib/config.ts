// Same-origin in dev (vite proxy) and prod (nginx).
export const API_BASE = "/api/v1";
export const STREAM_BASE = `${API_BASE}/songs`;
export const WS_PATH = "/ws/";

export const DRIFT_THRESHOLD_SEC = 0.2;
export const SYNC_INTERVAL_MS = 2000;