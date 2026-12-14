-- +goose Up

ALTER TABLE user_songs ADD COLUMN video_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_user_songs_video_id
    ON user_songs(video_id) WHERE video_id <> '';

-- +goose Down
DROP INDEX IF EXISTS idx_user_songs_video_id;
ALTER TABLE user_songs DROP COLUMN video_id;