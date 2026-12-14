package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"github.com/joho/godotenv"

	"github.com/sohamk4/music-server/internal/audioinfo"
	fsrepo "github.com/sohamk4/music-server/internal/filestorage/repository"
	"github.com/sohamk4/music-server/internal/jobs"
	"github.com/sohamk4/music-server/internal/mail"
	"github.com/sohamk4/music-server/internal/musicprovider"
	"github.com/sohamk4/music-server/internal/platform"
	songrepo "github.com/sohamk4/music-server/internal/song/repository"
	songsvc "github.com/sohamk4/music-server/internal/song/services"
	"github.com/sohamk4/music-server/internal/storage"
	"github.com/sohamk4/music-server/internal/worker"
)

func main() {
	_ = godotenv.Load()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	cfg, err := platform.LoadConfig()
	if err != nil {
		logger.Error("config", "err", err)
		os.Exit(1)
	}

	ctx := context.Background()

	db, closeDB, err := platform.NewDB(ctx, cfg.DBPath, logger)
	if err != nil {
		logger.Error("db", "err", err)
		os.Exit(1)
	}
	defer closeDB()

	if err := platform.RunMigrations(ctx, db, logger); err != nil {
		logger.Error("migrate", "err", err)
		os.Exit(1)
	}
	if err := platform.ApplySchema(ctx, db); err != nil {
		logger.Error("schema", "err", err)
		os.Exit(1)
	}

	if err := audioinfo.Init(); err != nil {
		logger.Error("ffprobe", "err", err)
		os.Exit(1)
	}

	provider, err := musicprovider.New(cfg.MusicGrpcAddr)
	if err != nil {
		logger.Error("music provider", "err", err)
		os.Exit(1)
	}
	defer provider.Close()

	store, err := storage.NewLocal(cfg.StorageRoot)
	if err != nil {
		logger.Error("storage", "err", err)
		os.Exit(1)
	}

	mailCfg := mail.Config{
		Host:     os.Getenv("SMTP_HOST"),
		Port:     587,
		Username: os.Getenv("EMAIL_USER"),
		Password: os.Getenv("EMAIL_PASSWORD"),
		From:     os.Getenv("EMAIL_USER"),
	}

	// ---- wiring (only what the worker needs) ----
	filestoreagerepo := fsrepo.NewFileStorageRepository(db)
	store.SetFilestorageRepo(filestoreagerepo)

	songRepo := songrepo.NewSongRepository(db)
	usersongRepo := songrepo.NewUserSongRepo(db)
	songSvc := songsvc.NewSongService(db, songRepo, usersongRepo, filestoreagerepo, store, mailCfg, provider)

	handler := worker.NewDownloadHandler(provider, store, songSvc, mailCfg, logger)

	// ---- asynq server ----
	asynqSrv := asynq.NewServer(cfg.RedisOpt(), asynq.Config{
		Concurrency:     1,
		ShutdownTimeout: 110 * time.Second,
		Queues:          map[string]int{jobs.QueueDownloads: 10},
		RetryDelayFunc:  asynq.DefaultRetryDelayFunc,
		LogLevel:        asynq.InfoLevel,
	})

	mux := asynq.NewServeMux()
	mux.HandleFunc(jobs.TypeDownloadYouTube, handler.ProcessTask)

	go func() {
		if err := asynqSrv.Run(mux); err != nil {
			logger.Error("worker exited", "err", err)
			os.Exit(1)
		}
	}()

	logger.Info("worker started", "redis", cfg.RedisAddr, "queue", jobs.QueueDownloads)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	sig := <-stop

	logger.Info("worker shutting down", "signal", sig.String())

	asynqSrv.Shutdown()

	logger.Info("worker stopped cleanly")
}
