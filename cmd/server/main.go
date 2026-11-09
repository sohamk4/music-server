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
	"github.com/sohamk4/music-server/internal/platform"
	"github.com/sohamk4/music-server/internal/storage"

	usercontroller "github.com/sohamk4/music-server/internal/user/controller"
	userrepo "github.com/sohamk4/music-server/internal/user/repository"
	usersvc "github.com/sohamk4/music-server/internal/user/services"

	songcontroller "github.com/sohamk4/music-server/internal/song/controller"
	songrepo "github.com/sohamk4/music-server/internal/song/repository"
	songsvc "github.com/sohamk4/music-server/internal/song/services"

	fsrepo "github.com/sohamk4/music-server/internal/filestorage/repository"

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

	// 👇 schema lives here — every server start ensures tables exist
	if err := platform.ApplySchema(ctx, db); err != nil {
		logger.Error("schema", "err", err)
		os.Exit(1)
	}

	store, err := storage.NewLocal("data")
	if err != nil {
		logger.Error("storage", "err", err)
		os.Exit(1)
	}

	// ---- wiring ----
	userRepo := userrepo.NewUserRepository(db)
	userSvc := usersvc.NewUserService(userRepo, cfg)
	authCtrl := usercontroller.NewAuthController(userSvc, logger)

	filestoreagerepo := fsrepo.NewFileStorageRepository(db)

	songRepo := songrepo.NewSongRepository(db)
	songSvc := songsvc.NewSongService(db, songRepo, filestoreagerepo, store)
	songCtrl := songcontroller.NewSongController(songSvc, store, logger)
	streamCtrl := songcontroller.NewStreamController(songSvc, logger)

	roomSvc := wes.NewRoomService(userRepo)

	// 2. PlaybackStore + PlaybackService, giving it the room broadcaster
	playbackStore := wes.NewMemPlaybackStore()
	playbackSvc := wes.NewPlaybackService(playbackStore, roomSvc)

	// 3. Break the cycle: give RoomService the playback service
	roomSvc.SetPlaybackService(playbackSvc)

	r := chi.NewRouter()
	r.Use(chimw.RequestID, chimw.RealIP, chimw.Logger, chimw.Recoverer)
	r.Route("/ws", func(r chi.Router) {
		r.Get("/", roomSvc.HandleRoom)
	})
	r.Group(func(r chi.Router) {
		r.Use(chimw.Timeout(30 * time.Second))
		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
		r.Route("/api/v1", func(r chi.Router) {
			r.Post("/register", authCtrl.Register)
			r.Post("/login", authCtrl.Login)
			songCtrl.RegisterRoutes(r)
			streamCtrl.RegisterRoutes(r)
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
