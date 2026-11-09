package models

import "time"

type Album struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Artist      string    `json:"artist"`
	CoverFileID *int64    `json:"-"`            // FK → file_storage.id (nullable)
	ReleaseYear *int      `json:"release_year"` // nullable
	CreatedAt   time.Time `json:"created_at"`
}
