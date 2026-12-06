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
	FindByAudioFileID(ctx context.Context, tx Querier, audioFileID int64) (*models.Song, error)
	FindByID(ctx context.Context, id int64) (*models.Song, error)
	FindWithAudio(ctx context.Context, id int64) (*models.Song, *fsmodels.FileStorage, error)
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context, artist, album, search string, limit, offset int) ([]models.Song, int, error)
}

type sqliteSongRepo struct {
	db *platform.DB
}

func NewSongRepository(db *platform.DB) SongRepository {
	return &sqliteSongRepo{db: db}
}

func (r *sqliteSongRepo) FindByAudioFileID(ctx context.Context, tx Querier, audioFileID int64) (*models.Song, error) {
	const q = `
		SELECT id, title, artist, album, album_id, audio_file_id, cover_file_id,
		       duration, format, created_at
		FROM songs
		WHERE audio_file_id = ?
		LIMIT 1`
	var s models.Song
	var albumID, coverID sql.NullInt64
	exec := tx
	if exec == nil {
		exec = r.db
	}
	err := exec.QueryRowContext(ctx, q, audioFileID).Scan(
		&s.ID, &s.Title, &s.Artist, &s.Album, &albumID,
		&s.AudioFileID, &coverID,
		&s.Duration, &s.Format, &s.CreatedAt,
	)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("find song by audio_file_id: %w", err)
	}
	if albumID.Valid {
		v := albumID.Int64
		s.AlbumID = &v
	}
	if coverID.Valid {
		v := coverID.Int64
		s.CoverFileID = &v
	}
	return &s, nil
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

func (r *sqliteSongRepo) List(
	ctx context.Context,
	artist, album, search string,
	limit, offset int,
) ([]models.Song, int, error) {

	var (
		where []string
		args  []any
	)

	if artist != "" {
		where = append(where, "s.artist = ?")
		args = append(args, artist)
	}
	if album != "" {
		where = append(where, "(s.album = ? OR al.title = ?)")
		args = append(args, album, album)
	}
	if search != "" {
		like := "%" + search + "%"
		where = append(where,
			"(s.title LIKE ? OR s.artist LIKE ? OR s.album LIKE ? OR al.title LIKE ?)")
		args = append(args, like, like, like, like)
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = "WHERE " + strings.Join(where, " AND ")
	}

	const baseFrom = `
		FROM songs s
		JOIN      file_storage af ON af.id = s.audio_file_id
		LEFT JOIN file_storage cf ON cf.id = s.cover_file_id
		LEFT JOIN albums       al ON al.id = s.album_id
		LEFT JOIN file_storage ac ON ac.id = al.cover_file_id
	`

	// 1) total
	var total int
	countSQL := "SELECT COUNT(*) " + baseFrom + " " + whereSQL
	if err := r.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count songs: %w", err)
	}

	pageArgs := append(append([]any{}, args...), limit, offset)
	pageSQL := `
		SELECT
			s.id,
			s.title,
			COALESCE(s.artist, ''),
			COALESCE(s.album, al.title, ''),
			s.album_id,
			COALESCE(s.duration, 0),
			COALESCE(s.format, ''),
			s.created_at,
			af.storage_key,                 -- ← was af.path
			af.backend,                     -- ← new: how to open the key
			s.audio_file_id,
			COALESCE(cf.storage_key, ac.storage_key, '') AS cover_key,
			s.cover_file_id,
			al.cover_file_id                AS album_cover_file_id
		` + baseFrom + whereSQL + `
		ORDER BY s.created_at DESC, s.id DESC
		LIMIT ? OFFSET ?`

	rows, err := r.db.QueryContext(ctx, pageSQL, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("query songs: %w", err)
	}
	defer rows.Close()

	songs := make([]models.Song, 0, limit)
	for rows.Next() {
		var (
			s            models.Song
			albumID      sql.NullInt64
			coverID      sql.NullInt64
			albumCoverID sql.NullInt64
		)
		if err := rows.Scan(
			&s.ID, &s.Title, &s.Artist,
			&s.Album, &albumID,
			&s.Duration, &s.Format,
			&s.CreatedAt,
			&s.AudioKey, &s.AudioBackend,
			&s.AudioFileID,
			&s.CoverKey,
			&coverID,
			&albumCoverID,
		); err != nil {
			return nil, 0, fmt.Errorf("scan song: %w", err)
		}
		if albumID.Valid {
			v := albumID.Int64
			s.AlbumID = &v
		}
		if coverID.Valid {
			v := coverID.Int64
			s.CoverFileID = &v
		}
		songs = append(songs, s)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate songs: %w", err)
	}

	return songs, total, nil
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
