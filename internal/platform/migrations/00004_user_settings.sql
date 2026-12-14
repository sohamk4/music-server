-- +goose Up
CREATE TABLE user_settings (
    user_id      INTEGER PRIMARY KEY,
    max_capacity INTEGER NOT NULL DEFAULT 2,
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

INSERT INTO user_settings (user_id) SELECT id FROM users;

UPDATE user_settings SET max_capacity = 10 WHERE user_id = 1;

ALTER TABLE user_songs DROP COLUMN max_capacity;

-- +goose Down
ALTER TABLE user_songs ADD COLUMN max_capacity INTEGER NOT NULL DEFAULT 0;
DROP TABLE IF EXISTS user_settings;