export function formatDuration(seconds: number, fallback = "—") {
  if (!Number.isFinite(seconds)) return fallback;
  const safeSeconds = Math.max(0, Math.floor(seconds));
  return `${String(Math.floor(safeSeconds / 60)).padStart(2, "0")}:${String(safeSeconds % 60).padStart(2, "0")}`;
}