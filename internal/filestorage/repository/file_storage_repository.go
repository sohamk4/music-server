package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/sohamk4/music-server/internal/platform"

	"github.com/sohamk4/music-server/internal/filestorage/models"
)

var (
	ErrNotFound            = errors.New("file_storage not found")
	ErrDuplicateStorageKey = errors.New("storage_key already exists")
)

type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type FileStorageRepository interface {
	Create(ctx context.Context, f *models.FileStorage) (*models.FileStorage, error)
	CreateTx(ctx context.Context, tx *sql.Tx, f *models.FileStorage) (*models.FileStorage, error)
	FindByID(ctx context.Context, id int64) (*models.FileStorage, error)
	FindByStorageKey(ctx context.Context, tx Querier, key string) (*models.FileStorage, error)
	Delete(ctx context.Context, tx Querier, id int64) error
	FindByChecksum(ctx context.Context, tx Querier, checksum string, filter models.FileStorageFilter) (*models.FileStorage, error)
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

func (r *sqliteFileStorageRepo) insert(ctx context.Context, q Querier, f *models.FileStorage) (*models.FileStorage, error) {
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

func (r *sqliteFileStorageRepo) FindByChecksum(
	ctx context.Context,
	tx Querier,
	checksum string,
	filter models.FileStorageFilter,
) (*models.FileStorage, error) {

	// Guard: empty checksum is "not computed" — never dedupe on it.
	// Also avoids the partial-index predicate `checksum <> ''` excluding
	// every row (which would silently return no match — confusing).
	if checksum == "" {
		return nil, nil
	}

	var (
		where = []string{"checksum = ?"}
		args  = []any{checksum}
	)
	if filter.Kind != "" {
		where = append(where, "kind = ?")
		args = append(args, filter.Kind)
	}
	if filter.Backend != "" {
		where = append(where, "backend = ?")
		args = append(args, filter.Backend)
	}
	if filter.MimeType != "" {
		where = append(where, "mime_type = ?")
		args = append(args, filter.MimeType)
	}

	whereSQL := "WHERE " + strings.Join(where, " AND ")

	// Prefer the most recent row: if duplicates already exist (from before
	// dedupe was enforced, or a race), the newest is the one whose stored
	// bytes are most likely still present. `id DESC` matches insertion order
	// because `id INTEGER PRIMARY KEY AUTOINCREMENT` is monotonic.
	q := `
		SELECT id, storage_key, kind, mime_type, size_bytes, checksum, backend, created_at
		FROM file_storage
		` + whereSQL + `
		ORDER BY id DESC
		LIMIT 1`

	q2 := tx
	if q2 == nil {
		q2 = r.db
	}

	var fs models.FileStorage
	err := q2.QueryRowContext(ctx, q, args...).Scan(
		&fs.ID, &fs.StorageKey, &fs.Kind, &fs.MimeType,
		&fs.SizeBytes, &fs.Checksum, &fs.Backend, &fs.CreatedAt,
	)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil // no dedupe hit — expected, not an error
	case err != nil:
		return nil, fmt.Errorf("find file by checksum: %w", err)
	default:
		return &fs, nil
	}
}

func (r *sqliteFileStorageRepo) FindByStorageKey(ctx context.Context, tx Querier, key string) (*models.FileStorage, error) {
	const q = `SELECT id, storage_key, kind, mime_type, size_bytes, checksum, backend, created_at
	           FROM file_storage WHERE storage_key = ?`
	var f models.FileStorage
	exec := tx
	if exec == nil {
		exec = r.db
	}
	err := exec.QueryRowContext(ctx, q, key).Scan(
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

func (r *sqliteFileStorageRepo) Delete(ctx context.Context, tx Querier, id int64) error {
	exec := tx
	if exec == nil {
		exec = r.db
	}
	res, err := exec.ExecContext(ctx, `DELETE FROM file_storage WHERE id = ?`, id)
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
