package models

type UserSong struct {
	UserID     int64  `json:"user_id"`
	SongID     int64  `json:"song_id"`
	AddedAt    string `json:"added_at"`
	IsFavorite bool   `json:"is_favorite"`
}
