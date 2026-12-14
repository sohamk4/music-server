package models

import "time"

type UserSongEntry struct {
	SongID     int64
	VideoID string
	AddedAt    time.Time
	IsFavorite bool
	Song       Song
}
