-- +goose Up
ALTER TABLE songs ADD COLUMN video_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_songs_video_id ON songs(video_id) WHERE video_id <> '';

-- +goose Down
DROP INDEX IF EXISTS idx_songs_video_id;
ALTER TABLE songs DROP COLUMN video_id;