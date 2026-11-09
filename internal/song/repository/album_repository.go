package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/sohamk4/music-server/internal/platform"
	"github.com/sohamk4/music-server/internal/song/models"
)

var ErrAlbumNotFound = errors.New("album not found")

type AlbumRepo interface {
	CreateAlbum(ctx context.Context, a *models.Album) (*models.Album, error)
	CreateTx(ctx context.Context, tx *sql.Tx, a *models.Album) (*models.Album, error)
	GetByIDTx(ctx context.Context, tx *sql.Tx, id int64) (*models.Album, error)
}

type sqliteAlbumRepo struct {
	db *platform.DB
}

func NewAlbumRepo(db *platform.DB) AlbumRepo { return &sqliteAlbumRepo{db: db} }

func (r *sqliteAlbumRepo) CreateAlbum(ctx context.Context, a *models.Album) (*models.Album, error) {
	const q = `
		INSERT INTO albums (title, artist, cover_file_id, release_year)
		VALUES ($1, $2, $3, $4)
		RETURNING id, title, artist, cover_file_id, release_year, created_at
	`

	var out models.Album
	err := r.db.QueryRowContext(ctx, q,
		a.Title,
		a.Artist,
		a.CoverFileID, // *int64  → NULL if nil
		a.ReleaseYear, // *int   → NULL if nil
	).Scan(
		&out.ID,
		&out.Title,
		&out.Artist,
		&out.CoverFileID,
		&out.ReleaseYear,
		&out.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create album: %w", err)
	}

	return &out, nil
}
func (r *sqliteAlbumRepo) CreateTx(ctx context.Context, tx *sql.Tx, a *models.Album) (*models.Album, error) {
	const q = `
        INSERT INTO albums (title, artist, release_year)
        VALUES (?, ?, ?)
        RETURNING id, title, artist, cover_file_id, release_year, created_at`

	var out models.Album
	err := tx.QueryRowContext(ctx, q, a.Title, a.Artist, a.ReleaseYear).Scan(
		&out.ID, &out.Title, &out.Artist,
		&out.CoverFileID, &out.ReleaseYear, &out.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert album: %w", err)
	}
	return &out, nil
}

func (r *sqliteAlbumRepo) GetByIDTx(ctx context.Context, tx *sql.Tx, id int64) (*models.Album, error) {
	const q = `
        SELECT id, title, artist, cover_file_id, release_year, created_at
        FROM albums WHERE id = ?`
	var a models.Album
	err := tx.QueryRowContext(ctx, q, id).Scan(
		&a.ID, &a.Title, &a.Artist, &a.CoverFileID, &a.ReleaseYear, &a.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAlbumNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get album %d: %w", id, err)
	}
	return &a, nil
}
