package models

import "time"

type UserSettings struct {
	UserID      int64
	MaxCapacity int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
