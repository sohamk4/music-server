package models

import "time"

type UserSongEntry struct {
	SongID     int64
	AddedAt    time.Time
	IsFavorite bool
	Song       Song
}
