package models

import "time"

type Song struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Artist      string    `json:"artist"`
	AlbumID     *int64    `json:"-"`        // FK → albums.id (nullable)
	Album       string    `json:"album"`    // denormalized album title
	AudioFileID int64     `json:"-"`        // FK → file_storage.id
	CoverFileID *int64    `json:"-"`        // FK → file_storage.id (nullable, per-track override)
	Duration    int       `json:"duration"` // seconds
	Format      string    `json:"format"`
	CreatedAt   time.Time `json:"created_at"`
}
