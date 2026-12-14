package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/sohamk4/music-server/internal/platform"
	"github.com/sohamk4/music-server/internal/song/models"
)

var ErrInvalidCapacity = errors.New("max_capacity must be >= 0")

type UserSettingRepo interface {
	GetSettings(ctx context.Context, userID int64) (*models.UserSettings, error)
	GetMaxCapacity(ctx context.Context, userID int64) (int, error)
	SetMaxCapacity(ctx context.Context, userID int64, max int) error
}

type sqliteUserSettingRepo struct {
	db *platform.DB
}

func NewUserSettingRepo(db *platform.DB) UserSettingRepo {
	return &sqliteUserSettingRepo{db: db}
}

func (r *sqliteUserSettingRepo) GetSettings(ctx context.Context, userID int64) (*models.UserSettings, error) {
	const q = `
		SELECT user_id, max_capacity, created_at, updated_at
		FROM user_settings
		WHERE user_id = ?`
	var s models.UserSettings
	err := r.db.QueryRowContext(ctx, q, userID).Scan(
		&s.UserID, &s.MaxCapacity, &s.CreatedAt, &s.UpdatedAt,
	)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return &models.UserSettings{UserID: userID, MaxCapacity: 2}, nil
	case err != nil:
		return nil, fmt.Errorf("get user_settings: %w", err)
	}
	return &s, nil
}

func (r *sqliteUserSettingRepo) GetMaxCapacity(ctx context.Context, userID int64) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT max_capacity FROM user_settings WHERE user_id = ?`, userID,
	).Scan(&n)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 2, nil
	case err != nil:
		return 0, fmt.Errorf("get max_capacity: %w", err)
	}
	return n, nil
}

func (r *sqliteUserSettingRepo) SetMaxCapacity(ctx context.Context, userID int64, max int) error {
	if max < 0 {
		return ErrInvalidCapacity
	}
	const q = `
		INSERT INTO user_settings (user_id, max_capacity, updated_at)
		VALUES (?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(user_id) DO UPDATE SET
			max_capacity = excluded.max_capacity,
			updated_at   = CURRENT_TIMESTAMP`
	if _, err := r.db.ExecContext(ctx, q, userID, max); err != nil {
		return fmt.Errorf("set max_capacity: %w", err)
	}
	return nil
}
