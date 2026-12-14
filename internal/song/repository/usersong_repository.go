package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/sohamk4/music-server/internal/platform"
	"github.com/sohamk4/music-server/internal/song/models"
)

var ErrUserSongNotFound = errors.New("user song not found")

type sqliteUserSongRepo struct {
	db *platform.DB
}

type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type UserSongRepo interface {
	Add(ctx context.Context, tx Querier, userID, songID int64, videoID string) error
	VideoIDExists(ctx context.Context, tx Querier, userID int64, videoID string) (bool, error)
	Remove(ctx context.Context, userID, songID int64) error
	Exists(ctx context.Context, userID, songID int64) (bool, error)
	SetFavorite(ctx context.Context, userID, songID int64, fav bool) error
	IsFavorite(ctx context.Context, userID, songID int64) (bool, error)
	ListByUser(ctx context.Context, userID int64, favoritesOnly bool, limit, offset int) ([]models.UserSongEntry, int, error)
	CountByUser(ctx context.Context, tx Querier, userID int64) (total int, favorites int, err error)
}

func NewUserSongRepo(db *platform.DB) UserSongRepo {
	return &sqliteUserSongRepo{db: db}
}

// ─────────────────────────────────────────────────────────────────────────────
// Writes
// ─────────────────────────────────────────────────────────────────────────────

func (r *sqliteUserSongRepo) Add(ctx context.Context, tx Querier, userID, songID int64, videoID string) error {
	exec := tx
	if exec == nil {
		exec = r.db
	}

	if videoID == "" {
		const q = `
			INSERT INTO user_songs (user_id, song_id)
			VALUES (?, ?)
			ON CONFLICT (user_id, song_id) DO NOTHING`
		if _, err := exec.ExecContext(ctx, q, userID, songID); err != nil {
			return fmt.Errorf("add user song: %w", err)
		}
		return nil
	}

	const q = `
		INSERT INTO user_songs (user_id, song_id, video_id)
		VALUES (?, ?, ?)
		ON CONFLICT (user_id, song_id) DO NOTHING`
	if _, err := exec.ExecContext(ctx, q, userID, songID, videoID); err != nil {
		return fmt.Errorf("add user song with video: %w", err)
	}
	return nil
}

func (r *sqliteUserSongRepo) Remove(ctx context.Context, userID, songID int64) error {
	const q = `DELETE FROM user_songs WHERE user_id = ? AND song_id = ?`
	res, err := r.db.ExecContext(ctx, q, userID, songID)
	if err != nil {
		return fmt.Errorf("remove user song: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("remove user song rows affected: %w", err)
	}
	if n == 0 {
		return ErrUserSongNotFound
	}
	return nil
}

func (r *sqliteUserSongRepo) SetFavorite(ctx context.Context, userID, songID int64, fav bool) error {
	const q = `UPDATE user_songs SET is_favorite = ? WHERE user_id = ? AND song_id = ?`
	v := 0
	if fav {
		v = 1
	}
	res, err := r.db.ExecContext(ctx, q, v, userID, songID)
	if err != nil {
		return fmt.Errorf("set favorite: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("set favorite rows affected: %w", err)
	}
	if n == 0 {
		return ErrUserSongNotFound
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Reads
// ─────────────────────────────────────────────────────────────────────────────

func (r *sqliteUserSongRepo) VideoIDExists(ctx context.Context, tx Querier, userID int64, videoID string) (bool, error) {
	if videoID == "" {
		return false, nil
	}
	exec := tx
	if exec == nil {
		exec = r.db
	}

	var (
		q    string
		args []any
	)
	if userID > 0 {
		q = `SELECT 1 FROM user_songs WHERE user_id = ? AND video_id = ? LIMIT 1`
		args = []any{userID, videoID}
	} else {
		q = `SELECT 1 FROM user_songs WHERE video_id = ? LIMIT 1`
		args = []any{videoID}
	}

	var one int
	err := exec.QueryRowContext(ctx, q, args...).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("check user_songs video_id: %w", err)
	}
	return true, nil
}

func (r *sqliteUserSongRepo) Exists(ctx context.Context, userID, songID int64) (bool, error) {
	const q = `SELECT 1 FROM user_songs WHERE user_id = ? AND song_id = ? LIMIT 1`
	var one int
	err := r.db.QueryRowContext(ctx, q, userID, songID).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("exists user song: %w", err)
	default:
		return true, nil
	}
}

func (r *sqliteUserSongRepo) IsFavorite(ctx context.Context, userID, songID int64) (bool, error) {
	const q = `SELECT is_favorite FROM user_songs WHERE user_id = ? AND song_id = ?`
	var fav int
	err := r.db.QueryRowContext(ctx, q, userID, songID).Scan(&fav)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, ErrUserSongNotFound
	case err != nil:
		return false, fmt.Errorf("is favorite: %w", err)
	default:
		return fav == 1, nil
	}
}

func (r *sqliteUserSongRepo) CountByUser(ctx context.Context, tx Querier, userID int64) (int, int, error) {
	const q = `
		SELECT
			COUNT(*),
			COALESCE(SUM(is_favorite), 0)
		FROM user_songs
		WHERE user_id = ?`
	var total, favs int
	exec := tx
	if exec == nil {
		exec = r.db
	}
	if err := exec.QueryRowContext(ctx, q, userID).Scan(&total, &favs); err != nil {
		return 0, 0, fmt.Errorf("count user songs: %w", err)
	}
	return total, favs, nil
}

func (r *sqliteUserSongRepo) ListByUser(
	ctx context.Context,
	userID int64,
	favoritesOnly bool,
	limit, offset int,
) ([]models.UserSongEntry, int, error) {

	var (
		where = []string{"us.user_id = ?"}
		args  = []any{userID}
	)
	if favoritesOnly {
		where = append(where, "us.is_favorite = 1")
	}
	whereSQL := "WHERE " + strings.Join(where, " AND ")

	const baseFrom = `
		FROM user_songs us
		JOIN      songs        s  ON s.id  = us.song_id
		JOIN      file_storage af ON af.id = s.audio_file_id
		LEFT JOIN file_storage cf ON cf.id = s.cover_file_id
		LEFT JOIN albums       al ON al.id = s.album_id
		LEFT JOIN file_storage ac ON ac.id = al.cover_file_id
	`

	// 1) total (same filters, no pagination)
	var total int
	countSQL := "SELECT COUNT(*) " + baseFrom + " " + whereSQL
	if err := r.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count user songs list: %w", err)
	}

	// 2) page — newest-added first, song id as tiebreaker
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
			af.storage_key,
			af.backend,
			s.audio_file_id,
			COALESCE(cf.storage_key, ac.storage_key, '') AS cover_key,
			s.cover_file_id,
			us.added_at,
			us.is_favorite
		` + baseFrom + whereSQL + `
		ORDER BY us.added_at DESC, us.song_id DESC
		LIMIT ? OFFSET ?`

	rows, err := r.db.QueryContext(ctx, pageSQL, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("query user songs: %w", err)
	}
	defer rows.Close()

	entries := make([]models.UserSongEntry, 0, limit)
	for rows.Next() {
		var (
			e       models.UserSongEntry
			albumID sql.NullInt64
			coverID sql.NullInt64
			isFav   int
		)
		if err := rows.Scan(
			&e.Song.ID, &e.Song.Title, &e.Song.Artist,
			&e.Song.Album, &albumID,
			&e.Song.Duration, &e.Song.Format,
			&e.Song.CreatedAt,
			&e.Song.AudioKey, &e.Song.AudioBackend,
			&e.Song.AudioFileID,
			&e.Song.CoverKey,
			&coverID,
			&e.AddedAt,
			&isFav,
		); err != nil {
			return nil, 0, fmt.Errorf("scan user song: %w", err)
		}
		if albumID.Valid {
			v := albumID.Int64
			e.Song.AlbumID = &v
		}
		if coverID.Valid {
			v := coverID.Int64
			e.Song.CoverFileID = &v
		}
		e.IsFavorite = isFav == 1
		e.SongID = e.Song.ID
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate user songs: %w", err)
	}

	return entries, total, nil
}
