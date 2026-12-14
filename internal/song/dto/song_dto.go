package dto

import (
	"io"
	"time"
)

// ---- Requests ----

type CreateSongRequest struct {
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	FilePath string `json:"file_path"`
	Format   string `json:"format"`
}

type UpdateSongRequest struct {
	Title    *string `json:"title,omitempty"`
	Artist   *string `json:"artist,omitempty"`
	Album    *string `json:"album,omitempty"`
	Duration *int    `json:"duration,omitempty"`
	Format   *string `json:"format,omitempty"`
}

// ---- Responses ----

type SongResponse struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Artist    string    `json:"artist"`
	Album     string    `json:"album"`
	Duration  int       `json:"duration"`
	Format    string    `json:"format"`
	CreatedAt time.Time `json:"created_at"`
	StreamURL string    `json:"stream_url,omitempty"` // filled by controller
}

type ListSongsResponse struct {
	Items []SongResponse `json:"items"`
	Total int            `json:"total"`
}

type CreateSongInput struct {
	Title    string
	Artist   string
	Album    string
	Duration int
	Format   string
	VideoID  string
}

type File interface {
	io.Reader
	io.ReaderAt
	io.Seeker
	io.Closer
}
type Fileinput struct {
	File File
	Ext  string
}

type CoverFileinput struct {
	Fileinput
}

type CreateCoverInput struct {
	StorageKey string
	SizeBytes  int64
	Checksum   string
	MimeType   string
	Backend    string
}

type UpdateSongInput struct {
	Title    *string
	Artist   *string
	Album    *string
	Duration *int
	Format   *string
}

type ListSongsInput struct {
	Artist string
	Album  string
	Search string
	Limit  int
	Offset int
}

type DownloadRequest struct {
	VideoID   string `json:"video_id"`
	Title     string `json:"title"`
	Artist    string `json:"artist"`
	AlbumName string `json:"album_name"`
	Thumbnail string `json:"thumbnail"`
}

// ---- Validation ----

func (r CreateSongRequest) Validate() error {
	if len(r.Title) == 0 || len(r.Title) > 200 {
		return ErrValidation("title must be 1–200 characters")
	}
	return nil
}

type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

func ErrValidation(msg string) ValidationError { return ValidationError{Msg: msg} }
