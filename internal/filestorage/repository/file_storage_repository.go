package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/sohamk4/music-server/internal/platform"

	"github.com/sohamk4/music-server/internal/filestorage/models"
)

var (
	ErrNotFound            = errors.New("file_storage not found")
	ErrDuplicateStorageKey = errors.New("storage_key already exists")
)

type FileStorageRepository interface {
	Create(ctx context.Context, f *models.FileStorage) (*models.FileStorage, error)
	CreateTx(ctx context.Context, tx *sql.Tx, f *models.FileStorage) (*models.FileStorage, error)
	FindByID(ctx context.Context, id int64) (*models.FileStorage, error)
	FindByStorageKey(ctx context.Context, key string) (*models.FileStorage, error)
	Delete(ctx context.Context, id int64) error
}

type sqliteFileStorageRepo struct {
	db *platform.DB
}

func NewFileStorageRepository(db *platform.DB) FileStorageRepository {
	return &sqliteFileStorageRepo{db: db}
}

func (r *sqliteFileStorageRepo) Create(ctx context.Context, f *models.FileStorage) (*models.FileStorage, error) {
	return r.insert(ctx, r.db, f)
}

func (r *sqliteFileStorageRepo) CreateTx(ctx context.Context, tx *sql.Tx, f *models.FileStorage) (*models.FileStorage, error) {
	return r.insert(ctx, tx, f)
}

// insert accepts a querier so it works both inside and outside a transaction.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (r *sqliteFileStorageRepo) insert(ctx context.Context, q querier, f *models.FileStorage) (*models.FileStorage, error) {
	const sql = `
		INSERT INTO file_storage (storage_key, kind, mime_type, size_bytes, checksum, backend)
		VALUES (?, ?, ?, ?, ?, ?)
		RETURNING id, storage_key, kind, mime_type, size_bytes, checksum, backend, created_at`

	var out models.FileStorage
	err := q.QueryRowContext(ctx, sql,
		f.StorageKey, f.Kind, f.MimeType, f.SizeBytes, f.Checksum, f.Backend,
	).Scan(
		&out.ID, &out.StorageKey, &out.Kind, &out.MimeType,
		&out.SizeBytes, &out.Checksum, &out.Backend, &out.CreatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicateStorageKey
		}
		return nil, fmt.Errorf("insert file_storage: %w", err)
	}
	return &out, nil
}

func (r *sqliteFileStorageRepo) FindByID(ctx context.Context, id int64) (*models.FileStorage, error) {
	const q = `SELECT id, storage_key, kind, mime_type, size_bytes, checksum, backend, created_at
	           FROM file_storage WHERE id = ?`
	var f models.FileStorage
	err := r.db.QueryRowContext(ctx, q, id).Scan(
		&f.ID, &f.StorageKey, &f.Kind, &f.MimeType,
		&f.SizeBytes, &f.Checksum, &f.Backend, &f.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find file_storage: %w", err)
	}
	return &f, nil
}

func (r *sqliteFileStorageRepo) FindByStorageKey(ctx context.Context, key string) (*models.FileStorage, error) {
	const q = `SELECT id, storage_key, kind, mime_type, size_bytes, checksum, backend, created_at
	           FROM file_storage WHERE storage_key = ?`
	var f models.FileStorage
	err := r.db.QueryRowContext(ctx, q, key).Scan(
		&f.ID, &f.StorageKey, &f.Kind, &f.MimeType,
		&f.SizeBytes, &f.Checksum, &f.Backend, &f.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find file_storage: %w", err)
	}
	return &f, nil
}

func (r *sqliteFileStorageRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM file_storage WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete file_storage: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return contains(msg, "UNIQUE constraint failed")
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
