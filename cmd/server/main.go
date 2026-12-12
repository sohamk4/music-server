package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"
	"github.com/sohamk4/music-server/internal/audioinfo"
	"github.com/sohamk4/music-server/internal/mail"
	"github.com/sohamk4/music-server/internal/middleware"
	"github.com/sohamk4/music-server/internal/middleware/ratelimit"
	"github.com/sohamk4/music-server/internal/platform"
	"github.com/sohamk4/music-server/internal/storage"
	"github.com/sohamk4/music-server/internal/websocket/wsticket"
	"golang.org/x/time/rate"

	usercontroller "github.com/sohamk4/music-server/internal/user/controller"
	userrepo "github.com/sohamk4/music-server/internal/user/repository"
	usersvc "github.com/sohamk4/music-server/internal/user/services"

	songcontroller "github.com/sohamk4/music-server/internal/song/controller"
	songrepo "github.com/sohamk4/music-server/internal/song/repository"
	songsvc "github.com/sohamk4/music-server/internal/song/services"

	fsrepo "github.com/sohamk4/music-server/internal/filestorage/repository"

	musicprovider "github.com/sohamk4/music-server/internal/musicprovider"
	wes "github.com/sohamk4/music-server/internal/playback/services"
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

	provider, err := musicprovider.New(cfg.MusicGrpcAddr)
	if err != nil {
		logger.Error("music provider:", err)
	}
	defer provider.Close()

	// server start ensures tables exist
	if err := platform.ApplySchema(ctx, db); err != nil {
		logger.Error("schema", "err", err)
		os.Exit(1)
	}

	if err := audioinfo.Init(); err != nil {
		logger.Error("ffprobe error", err)
		os.Exit(1)
	}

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

	// ---- wiring ----
	tickets := wsticket.NewStore(30 * time.Second)
	userRepo := userrepo.NewUserRepository(db)
	userSvc := usersvc.NewUserService(userRepo, cfg, mailCfg)
	authCtrl := usercontroller.NewAuthController(userSvc, logger, tickets)

	filestoreagerepo := fsrepo.NewFileStorageRepository(db)
	store.SetFilestorageRepo(filestoreagerepo)

	songRepo := songrepo.NewSongRepository(db)
	usersongRepo := songrepo.NewUserSongRepo(db)
	songSvc := songsvc.NewSongService(db, songRepo, usersongRepo, filestoreagerepo, store, mailCfg, provider)
	songCtrl := songcontroller.NewSongController(songSvc, store, logger)
	streamCtrl := songcontroller.NewStreamController(songSvc, logger)

	roomSvc := wes.NewRoomService(userRepo, tickets)

	playbackStore := wes.NewMemPlaybackStore()
	playbackSvc := wes.NewPlaybackService(playbackStore, roomSvc)

	roomSvc.SetPlaybackService(playbackSvc)

	r := chi.NewRouter()
	r.Use(chimw.RequestID, chimw.Logger, chimw.Recoverer)

	r.Route("/ws", func(r chi.Router) {
		r.Get("/", roomSvc.HandleRoom)
	})

	r.Group(func(r chi.Router) {
		r.Use(chimw.Timeout(30 * time.Second))

		// Created ONCE. One goroutine each. Shared by the middleware closures below.
		// ~1 request per 2s sustained, burst of 10, evict idle keys after 10m.
		ipAuthLimiter := ratelimit.NewKeyedLimiter(
			rate.Every(2*time.Second), 10, 10*time.Minute,
		)

		// Per-user throttle for authenticated API routes (separate key namespace + map).
		userLimiter := ratelimit.NewKeyedLimiter(
			rate.Every(time.Second), 20, 10*time.Minute,
		)

		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("ok"))
		})

		r.Route("/api/v1", func(r chi.Router) {
			// ── unauthenticated: IP-limited
			r.Group(func(r chi.Router) {
				r.Use(middleware.RateLimitByIP(ipAuthLimiter))
				r.Post("/register", authCtrl.Register)
				r.Post("/login", authCtrl.Login)
			})

			// ── authenticated: user-limited
			r.Group(func(r chi.Router) {
				r.Use(middleware.RequireAuthWS(userSvc))
				r.Use(middleware.RateLimitByUser(userLimiter))
				songCtrl.RegisterRoutes(r)
				streamCtrl.RegisterRoutes(r)

				// /ws-ticket: authenticated + the SAME shared IP bucket.
				// A single client gets 10 auth-ish requests per ~10s across
				r.Group(func(r chi.Router) {
					r.Use(middleware.RateLimitByIP(ipAuthLimiter))
					r.Post("/ws-ticket", authCtrl.IssueWSTicket)
				})
			})
		})
	})
	_ = chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		logger.Info("route", "method", method, "path", route)
		return nil
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-stop:
		logger.Info("shutting down", "signal", sig.String())
	case err := <-errCh:
		logger.Error("server", "err", err)
	}

	roomSvc.Shutdown()

	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		logger.Error("graceful shutdown failed, forcing close", "err", err)
		_ = srv.Close()
	}
}
