package models

import "time"

type FileStorage struct {
	ID         int64     `json:"id"`
	StorageKey string    `json:"storage_key"`
	Kind       string    `json:"kind"` // audio | lyrics | artwork | other
	MimeType   string    `json:"mime_type"`
	SizeBytes  int64     `json:"size_bytes"`
	Checksum   string    `json:"-"`
	Backend    string    `json:"backend"` // local | s3 | minio
	CreatedAt  time.Time `json:"created_at"`
}

type FileStorageFilter struct {
	Kind     string // optional: "audio" | "lyrics" | "artwork" | "other"
	Backend  string // optional: "local" | "s3" | "minio"
	MimeType string // optional
}
