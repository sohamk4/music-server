-- +goose Up
ALTER TABLE user_songs ADD COLUMN max_capacity INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE user_songs DROP COLUMN max_capacity;