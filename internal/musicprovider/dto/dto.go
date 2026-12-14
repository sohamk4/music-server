package dto

type Song struct {
	VideoID      string
	Title        string
	Artist       string
	AlbumName    string
	AlbumID      string
	DurationSec  int32
	DurationStr  string
	ViewCount    int64
	ViewCountStr string
	Thumbnail    string
	Link         string
	IsExplicit   bool
	Year         int32
}

type Lyrics struct {
	ID           int64
	TrackName    string
	ArtistName   string
	AlbumName    string
	PlainLyrics  string
	SyncedLyrics string
	Duration     float64
	Instrumental bool
}

type LyricsSearchResult struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Artist     string  `json:"artist"`
	AlbumName  string  `json:"album_name,omitempty"`
	MatchScore float64 `json:"match_score"`
}

type SearchLyricsResponse struct {
	Query   string               `json:"query"`
	Count   int                  `json:"count"`
	Results []LyricsSearchResult `json:"results"`
}

type AudioMeta struct {
	Filename string
	Title    string
	Mime     string
	Size     int64
}
