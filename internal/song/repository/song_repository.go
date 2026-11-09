package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	fsmodels "github.com/sohamk4/music-server/internal/filestorage/models" // fsmodels
	"github.com/sohamk4/music-server/internal/song/models"

	"github.com/sohamk4/music-server/internal/platform"
)

var (
	ErrNotFound         = errors.New("song not found")
	ErrDuplicateAudio   = errors.New("this audio file is already used by another song")
	ErrInvalidAudioFile = errors.New("audio_file_id does not reference a file_storage row")
)

type SongRepository interface {
	CreateTx(ctx context.Context, tx *sql.Tx, s *models.Song) (*models.Song, error)
	FindByID(ctx context.Context, id int64) (*models.Song, error)
	FindWithAudio(ctx context.Context, id int64) (*models.Song, *fsmodels.FileStorage, error)
	Delete(ctx context.Context, id int64) error
}

type sqliteSongRepo struct {
	db *platform.DB
}

func NewSongRepository(db *platform.DB) SongRepository {
	return &sqliteSongRepo{db: db}
}

func (r *sqliteSongRepo) CreateTx(ctx context.Context, tx *sql.Tx, s *models.Song) (*models.Song, error) {
	const q = `
        INSERT INTO songs (title, artist, album, audio_file_id, cover_file_id, duration, format)
        VALUES (?, ?, ?, ?, ?, ?, ?)
        RETURNING id, title, artist, album, audio_file_id, cover_file_id, duration, format, created_at`

	var out models.Song
	err := tx.QueryRowContext(ctx, q,
		s.Title, s.Artist, s.Album, s.AudioFileID, s.CoverFileID, s.Duration, s.Format,
	).Scan(
		&out.ID, &out.Title, &out.Artist, &out.Album,
		&out.AudioFileID, &out.CoverFileID,
		&out.Duration, &out.Format, &out.CreatedAt,
	)
	if err != nil {
		if isFkViolation(err) {
			// Either audio_file_id or cover_file_id didn't resolve.
			// If you want to distinguish, check separately, but in practice
			// the caller always creates the cover *after* audio, so this
			// almost always means audio.
			return nil, ErrInvalidAudioFile
		}
		return nil, fmt.Errorf("insert song: %w", err)
	}
	return &out, nil
}

func (r *sqliteSongRepo) FindByID(ctx context.Context, id int64) (*models.Song, error) {
	const q = `SELECT id, title, artist, album, audio_file_id, duration, format, created_at
	           FROM songs WHERE id = ?`
	var s models.Song
	err := r.db.QueryRowContext(ctx, q, id).Scan(
		&s.ID, &s.Title, &s.Artist, &s.Album,
		&s.AudioFileID, &s.Duration, &s.Format, &s.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find song: %w", err)
	}
	return &s, nil
}

func (r *sqliteSongRepo) FindWithAudio(ctx context.Context, id int64) (*models.Song, *fsmodels.FileStorage, error) {
	const q = `
		SELECT s.id, s.title, s.artist, s.album, s.audio_file_id, s.duration, s.format, s.created_at,
		       fs.id, fs.storage_key, fs.kind, fs.mime_type, fs.size_bytes, fs.checksum, fs.backend, fs.created_at
		FROM songs s
		JOIN file_storage fs ON fs.id = s.audio_file_id
		WHERE s.id = ?`

	var (
		s  models.Song
		fs fsmodels.FileStorage
	)
	err := r.db.QueryRowContext(ctx, q, id).Scan(
		&s.ID, &s.Title, &s.Artist, &s.Album, &s.AudioFileID, &s.Duration, &s.Format, &s.CreatedAt,
		&fs.ID, &fs.StorageKey, &fs.Kind, &fs.MimeType, &fs.SizeBytes, &fs.Checksum, &fs.Backend, &fs.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("find song with audio: %w", err)
	}
	return &s, &fs, nil
}

func (r *sqliteSongRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM songs WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete song: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func isFkViolation(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "FOREIGN KEY constraint failed")
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}
