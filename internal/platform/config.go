package platform

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hibiken/asynq"
)

type Config struct {
	DBPath         string
	JWTSecret      []byte
	JWTExpiry      time.Duration
	HTTPAddr       string
	StorageRoot    string
	AppUsername    string
	RedisAddr      string
	RedisPassword  string
	RedisDB        int
	MusicGrpcAddr  string
	AllowedOrigins []string
}

func (c Config) RedisOpt() asynq.RedisClientOpt {
	return asynq.RedisClientOpt{
		Addr:     c.RedisAddr,
		Password: c.RedisPassword,
		DB:       c.RedisDB,
	}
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

	addr := getenv("HTTP_ADDR", ":8080")
	dbPath := getenv("DB_PATH", "data/music.db")
	storageRoot := getenv("MUSIC_DIR", "/data")
	appUsername := getenv("APP_USERNAME", "admin")
	musicGrpcAddr := getenv("MUSIC_GRPC_ADDR", "127.0.0.1:50051")

	redisAddr := getenv("REDIS_ADDR", "127.0.0.1:6379")

	redisPassword, err := loadSecret("REDIS_PASSWORD", "REDIS_PASSWORD_FILE")
	if err != nil {
		return Config{}, fmt.Errorf("redis password: %w", err)
	}

	redisDB := 0
	if v := os.Getenv("REDIS_DB"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("REDIS_DB: %w", err)
		}
		redisDB = n
	}

	raw := getenv("ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:3000")
	origins := strings.Split(raw, ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}
	cleaned := origins[:0]
	for _, o := range origins {
		if o != "" {
			cleaned = append(cleaned, o)
		}
	}

	return Config{
		DBPath:         dbPath,
		JWTSecret:      []byte(secret),
		JWTExpiry:      expiry,
		HTTPAddr:       addr,
		StorageRoot:    storageRoot,
		AppUsername:    appUsername,
		MusicGrpcAddr:  musicGrpcAddr,
		RedisAddr:      redisAddr,
		RedisPassword:  redisPassword,
		RedisDB:        redisDB,
		AllowedOrigins: cleaned,
	}, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// loadSecret prefers <fileEnvKey> (a path to a secret file, e.g. /run/secrets/x)
func loadSecret(envKey, fileEnvKey string) (string, error) {
	if path := os.Getenv(fileEnvKey); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read %s from %q: %w", envKey, path, err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	return os.Getenv(envKey), nil
}
