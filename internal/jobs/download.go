package jobs

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
)

const (
	TypeDownloadYouTube = "song:download_youtube"
	QueueDownloads      = "downloads"
)

// DownloadPayload
type DownloadPayload struct {
	UserID    int64     `json:"user_id"`
	VideoID   string    `json:"video_id"`
	Title     string    `json:"title"`
	Artist    string    `json:"artist"`
	AlbumName string    `json:"album_name"`
	Thumbnail string    `json:"thumbnail"`
	ClientIP  string    `json:"client_ip"`
	Email     string    `json:"email"`
	QueuedAt  time.Time `json:"queued_at"`
}

func NewDownloadTask(p DownloadPayload) (*asynq.Task, error) {
	body, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("marshal payload: %w", err)
	}
	return asynq.NewTask(
		TypeDownloadYouTube,
		body,
		asynq.Queue(QueueDownloads),
		asynq.MaxRetry(0),
		asynq.Timeout(10*time.Minute),
		asynq.Deadline(time.Now().Add(30*time.Minute)),
		asynq.Unique(24*time.Hour),
	), nil
}
