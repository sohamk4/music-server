package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/sohamk4/music-server/internal/mail"
	"github.com/sohamk4/music-server/internal/platform"

	"github.com/sohamk4/music-server/internal/user/repository"
	"github.com/sohamk4/music-server/internal/user/services"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed failed:", err)
		os.Exit(1)
	}
}

func run() error {
	_ = godotenv.Load()

	username := flag.String("username", envOr("APP_USERNAME", "admin"), "username")
	email := flag.String("email", envOr("APP_EMAIL", "admin@local.test"), "email")
	password := flag.String("password", envOr("APP_PASSWORD", "adminadmin"), "password (min 8)")
	flag.Parse()

	if len(*password) < 8 {
		return errors.New("seed password must be at least 8 characters")
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	cfg, err := platform.LoadConfig()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, closeDB, err := platform.NewDB(ctx, cfg.DBPath, logger)
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	defer closeDB()

	if err := platform.RunMigrations(ctx, db, logger); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	mailCfg := mail.Config{
		Host:     os.Getenv("SMTP_HOST"),
		Port:     587,
		Username: os.Getenv("EMAIL_USER"),
		Password: os.Getenv("EMAIL_PASSWORD"),
		From:     os.Getenv("EMAIL_USER"),
	}
	repo := repository.NewUserRepository(db)
	svc := services.NewUserService(repo, cfg, mailCfg)

	if existing, err := repo.FindByUsername(ctx, *username); err == nil {
		logger.Info("user already exists, skipping",
			"id", existing.ID, "username", existing.Username)
		return nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("check existing user: %w", err)
	}

	u, err := svc.Register(ctx, *username, *email, *password)
	if err != nil {
		if errors.Is(err, services.ErrUsernameTaken) || errors.Is(err, services.ErrEmailTaken) {
			logger.Info("user already exists (concurrent), skipping", "username", *username)
			return nil
		}
		return fmt.Errorf("register seed user: %w", err)
	}

	logger.Info("user created", "id", u.ID, "username", u.Username, "email", u.Email)
	return nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
