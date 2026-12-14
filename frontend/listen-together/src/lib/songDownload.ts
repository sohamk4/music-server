import { API_BASE } from "./config";
import type { VideoResult } from "./songSearchTypes";

export type SongDownloadResponse = {
  job_id: string;
  message: string;
  status: string;
};

export class SongDownloadError extends Error {
  readonly status?: number;

  constructor(message: string, status?: number) {
    super(message);
    this.name = "SongDownloadError";
    this.status = status;
  }
}

export async function requestSongDownload(song: VideoResult, token: string): Promise<SongDownloadResponse> {
  let response: Response;
  try {
    response = await fetch(`${API_BASE}/songs/download`, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
        Accept: "application/json",
      },
      body: JSON.stringify({
        video_id: song.VideoID,
        title: song.Title,
        artist: song.Artist,
        album_name: song.AlbumName,
        thumbnail: song.Thumbnail,
      }),
    });
  } catch {
    throw new SongDownloadError("Could not reach the server. Check your connection and try again.");
  }

  const data: unknown = await response.json().catch(() => null);
  if (!response.ok) {
    const payload = data && typeof data === "object" ? data as Record<string, unknown> : {};
    const detail = payload.detail ?? payload.message ?? payload.error;
    throw new SongDownloadError(
      typeof detail === "string" ? detail : `Download request failed (${response.status}). Please try again.`,
      response.status,
    );
  }
  if (!data || typeof data !== "object") {
    throw new SongDownloadError("The server returned an unexpected download response.");
  }
  return data as SongDownloadResponse;
}
