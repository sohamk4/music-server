export type PlaybackState = {
  type: "playback";
  song_id: number | null;
  is_playing: boolean;
  started_at?: string;        // RFC3339
  start_offset_ms?: number;
  paused_at_ms?: number;
  server_now?: string;        // RFC3339
};

export interface Song {
  id: number;
  title: string;
  artist: string;
  album: string;
  duration: number;
  format: string;
  created_at: string;
}

export interface SongsResponse {
  items: Song[];
  total: number;
}

export type ChatMessage = {
  type: "chat";
  name?: string;
  content?: string;
  message?: string;           // older JSON-in-string format
};

export type ServerError = { type: "error"; error?: string };

export type InboundMessage = PlaybackState | ChatMessage | ServerError | { type: string };

export type OutboundMessage =
  | { type: "state" }
  | { type: "play"; song_id: number }
  | { type: "pause" }
  | { type: "resume" }
  | { type: "seek"; offset_ms: number }
  | { type: "chat"; content: string };
