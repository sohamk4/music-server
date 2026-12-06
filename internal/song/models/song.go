package models

import "time"

type Song struct {
	ID        int64
	Title     string
	Artist    string
	Album     string
	AlbumID   *int64
	Duration  int // seconds
	Format    string
	CreatedAt time.Time

	AudioKey     string
	AudioBackend string
	AudioFileID  int64

	CoverKey    string
	CoverFileID *int64
}
