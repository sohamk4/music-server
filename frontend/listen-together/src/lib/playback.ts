import { type PlaybackState } from "./types";

export function computePositionSec(
  state: PlaybackState | null,
  nowMs: number,
): number {
  if (!state) return 0;
  if (!state.is_playing) {
    return Math.max(0, Number(state.paused_at_ms) || 0) / 1000;
  }
  const startedAt = Date.parse(state.started_at ?? "");
  const startOffsetMs = Number(state.start_offset_ms) || 0;
  if (!Number.isFinite(startedAt)) {
    return Math.max(0, startOffsetMs) / 1000;
  }
  const elapsed = Math.max(0, nowMs - startedAt);
  return Math.max(0, startOffsetMs + elapsed) / 1000;
}

export function formatPlayhead(sec: number): string {
  const m = String(Math.floor(sec / 60)).padStart(2, "0");
  const s = String(Math.floor(sec % 60)).padStart(2, "0");
  return `${m}:${s}`;
}