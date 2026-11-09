package platform

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	DBPath    string
	JWTSecret []byte
	JWTExpiry time.Duration
	HTTPAddr  string
}

func LoadConfig() (Config, error) {
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		return Config{}, fmt.Errorf("JWT_SECRET must be at least 32 chars")
	}

	expiry := 24 * time.Hour
	if v := os.Getenv("JWT_EXPIRY"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("JWT_EXPIRY: %w", err)
		}
		expiry = d
	}

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "data/music.db"
	}

	return Config{
		DBPath:    dbPath,
		JWTSecret: []byte(secret),
		JWTExpiry: expiry,
		HTTPAddr:  addr,
	}, nil
}
