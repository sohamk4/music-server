package platform

import (
	"context"
	"fmt"
)

const schema = `
CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT NOT NULL UNIQUE,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at    DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS file_storage (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    storage_key TEXT    NOT NULL UNIQUE,
    kind        TEXT    NOT NULL CHECK (kind IN ('audio','lyrics','artwork','other')),
    mime_type   TEXT    NOT NULL DEFAULT '',
    size_bytes  INTEGER NOT NULL DEFAULT 0,
    checksum    TEXT    NOT NULL DEFAULT '',
    backend     TEXT    NOT NULL DEFAULT 'local' CHECK (backend IN ('local','s3','minio')),
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_file_storage_kind     ON file_storage(kind);
CREATE INDEX IF NOT EXISTS idx_file_storage_checksum ON file_storage(checksum) WHERE checksum <> '';

-- Albums get their own table so an album cover can be attached to the album
-- (one cover shared by all tracks) and referenced by songs.
CREATE TABLE IF NOT EXISTS albums (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    title            TEXT    NOT NULL,
    artist           TEXT,
    cover_file_id    INTEGER,
    release_year     INTEGER,
    created_at       DATETIME DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (cover_file_id) REFERENCES file_storage(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_albums_artist       ON albums(artist);
CREATE INDEX IF NOT EXISTS idx_albums_cover_file   ON albums(cover_file_id);

CREATE TABLE IF NOT EXISTS songs (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    title          TEXT    NOT NULL,
    artist         TEXT,
    album_id       INTEGER,
    album          TEXT,                 -- denormalized album title (kept for compatibility)
    audio_file_id  INTEGER NOT NULL,
    cover_file_id  INTEGER,              -- per-track cover override (single, EP, etc.)
    duration       INTEGER DEFAULT 0,
    format         TEXT,
    created_at     DATETIME DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (audio_file_id) REFERENCES file_storage(id) ON DELETE RESTRICT,
    FOREIGN KEY (album_id)      REFERENCES albums(id)       ON DELETE SET NULL,
    FOREIGN KEY (cover_file_id) REFERENCES file_storage(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_songs_audio_file ON songs(audio_file_id);
CREATE INDEX IF NOT EXISTS idx_songs_artist     ON songs(artist);
CREATE INDEX IF NOT EXISTS idx_songs_album      ON songs(album);
CREATE INDEX IF NOT EXISTS idx_songs_album_id   ON songs(album_id);
CREATE INDEX IF NOT EXISTS idx_songs_cover_file ON songs(cover_file_id);

CREATE TABLE IF NOT EXISTS song_lyrics (
    song_id   INTEGER NOT NULL,
    file_id   INTEGER NOT NULL,
    kind      TEXT    NOT NULL CHECK (kind IN ('plain','lrc','translation')),
    lang      TEXT    NOT NULL DEFAULT '' CHECK (lang = '' OR length(lang) BETWEEN 2 AND 8),
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (song_id, file_id),
    FOREIGN KEY (song_id) REFERENCES songs(id)        ON DELETE CASCADE,
    FOREIGN KEY (file_id) REFERENCES file_storage(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_song_lyrics_file ON song_lyrics(file_id);
CREATE INDEX IF NOT EXISTS idx_song_lyrics_kind ON song_lyrics(kind);

CREATE TABLE IF NOT EXISTS user_songs (
    user_id     INTEGER NOT NULL,
    song_id     INTEGER NOT NULL,
    added_at    DATETIME DEFAULT CURRENT_TIMESTAMP,
    is_favorite INTEGER NOT NULL DEFAULT 0 CHECK (is_favorite IN (0,1)),
    PRIMARY KEY (user_id, song_id),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (song_id) REFERENCES songs(id) ON DELETE CASCADE
);

-- Index to quickly find artwork by backend/mime when serving covers.
CREATE INDEX IF NOT EXISTS idx_file_storage_artwork
    ON file_storage(mime_type)
    WHERE kind = 'artwork';


CREATE TABLE IF NOT EXISTS room_playback (
    room_name        TEXT PRIMARY KEY,
    song_id          INTEGER NOT NULL,
    started_at       TEXT NOT NULL,            -- RFC3339 UTC
    start_offset_ms  INTEGER NOT NULL DEFAULT 0,
    is_playing       INTEGER NOT NULL DEFAULT 1,
    updated_at       TEXT NOT NULL
);
`

// ApplySchema creates all tables if they don't exist.
// Safe to call on every start (idempotent).
func ApplySchema(ctx context.Context, db *DB) error {
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}
