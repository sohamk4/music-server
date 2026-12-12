export type VideoResult = {
  VideoID: string;
  Title: string;
  Artist: string;
  AlbumName: string;
  AlbumID: string;
  DurationSec: number;
  DurationStr: string;
  ViewCount: number;
  ViewCountStr: string;
  Thumbnail: string;
  Link: string;
  IsExplicit: boolean;
  Year: number;
};

export type VideoSearchResponse = {
  query: string;
  results: VideoResult[];
};

export type LyricsMatch = {
  id: number;
  name: string;
  artist: string;
  album_name: string;
  match_score: number;
};

export type LyricsSearchResponse = {
  query: string;
  count: number;
  results: LyricsMatch[];
};

export type LyricsDetail = {
  ID: number;
  TrackName: string;
  ArtistName: string;
  AlbumName: string;
  PlainLyrics: string;
  SyncedLyrics: string;
  Duration: number;
  Instrumental: boolean;
};

export type LyricsView =
  | { status: "idle" }
  | { status: "loading"; match: LyricsMatch }
  | { status: "ready"; match: LyricsMatch; detail: LyricsDetail }
  | { status: "error"; match: LyricsMatch; message: string };