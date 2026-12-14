package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/hibiken/asynq"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	fsmodels "github.com/sohamk4/music-server/internal/filestorage/models" // fsmodels
	"github.com/sohamk4/music-server/internal/httpx"
	"github.com/sohamk4/music-server/internal/jobs"
	"github.com/sohamk4/music-server/internal/middleware"
	"github.com/sohamk4/music-server/internal/musicprovider"

	musicpbdto "github.com/sohamk4/music-server/internal/musicprovider/dto"
	dto "github.com/sohamk4/music-server/internal/song/dto"
	"github.com/sohamk4/music-server/internal/song/models"
	songrepo "github.com/sohamk4/music-server/internal/song/repository"
	songsvc "github.com/sohamk4/music-server/internal/song/services"
	storage "github.com/sohamk4/music-server/internal/storage"
	"github.com/sohamk4/music-server/internal/user/repository"
)

type SongService interface {
	Create(ctx context.Context, userID int64, in dto.CreateSongInput, file dto.Fileinput, coverfile dto.CoverFileinput, clientIP net.IP) (*models.Song, error)
	Get(ctx context.Context, id int64) (*models.Song, error)
	GetWithAudio(ctx context.Context, id int64) (*models.Song, *fsmodels.FileStorage, error)
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context, in dto.ListSongsInput) ([]models.Song, int, error)
	SearchRemote(ctx context.Context, query string, limit int32) ([]musicpbdto.Song, error)
	GetRemoteSong(ctx context.Context, videoID string) (*musicpbdto.Song, error)
	SearchLyrics(ctx context.Context, query string) ([]musicpbdto.LyricsSearchResult, error)
	GetLyric(ctx context.Context, id int64) (*musicpbdto.Lyrics, error)
}

type SongRepository interface {
}
type SongController struct {
	svc             SongService
	songrepo        SongRepository
	provider        *musicprovider.Provider
	storage         *storage.Local
	queue           *asynq.Client
	userRepo        repository.UserRepository
	usersettingRepo repository.UserSettingRepo
	usersongRepo    songrepo.UserSongRepo
	log             *slog.Logger
}

const (
	maxUploadBytes = 50 << 20
	maxFormMemory  = 8 << 20
	maxCoverBytes  = 10 << 20
)

func NewSongController(svc SongService, store *storage.Local, log *slog.Logger, provider *musicprovider.Provider, q *asynq.Client, userRepo repository.UserRepository, songrepo SongRepository, usersongrepo songrepo.UserSongRepo, usersettingrepo repository.UserSettingRepo) *SongController {
	return &SongController{svc: svc, provider: provider, storage: store, log: log, queue: q, userRepo: userRepo, songrepo: songrepo, usersongRepo: usersongrepo, usersettingRepo: usersettingrepo}
}

func (c *SongController) RegisterRoutes(r chi.Router) {
	r.Get("/songs", c.list)
	r.Get("/songs/search", c.SearchRemote)
	r.Get("/lyrics/search", c.SearchLyrics)
	r.Get("/lyrics/{id}", c.GetLyric)
	r.Get("/songs/{id}", c.get)
	r.Post("/songs", c.create)
	r.Post("/songs/download", c.EnqueueDownload)
	// r.Patch("/songs/{id}", c.update)
	r.Delete("/songs/{id}", c.delete)
}

// ---- Handlers ----

func parseOptionalInt(v string) (int, bool) {
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	return n, err == nil
}

func (c *SongController) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	limit, ok := parseOptionalInt(q.Get("limit"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid limit")
		return
	}
	offset, ok := parseOptionalInt(q.Get("offset"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid offset")
		return
	}

	songs, total, err := c.svc.List(r.Context(), dto.ListSongsInput{
		Artist: q.Get("artist"),
		Album:  q.Get("album"),
		Search: q.Get("q"),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		c.log.Error("list songs", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not list songs")
		return
	}

	items := make([]dto.SongResponse, 0, len(songs))
	for _, s := range songs {
		items = append(items, toResponse(s))
	}
	writeJSON(w, http.StatusOK, dto.ListSongsResponse{Items: items, Total: total})
}

func (c *SongController) get(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	s, err := c.svc.Get(r.Context(), id)
	if err != nil {
		c.handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResponse(*s))
}

func (c *SongController) create(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	clientIP := httpx.ClientIP(r)

	// ---- 1. Parse ----
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+maxCoverBytes+1<<20)
	if err := r.ParseMultipartForm(maxFormMemory); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid multipart form")
		return
	}
	defer r.MultipartForm.RemoveAll()

	req := dto.CreateSongRequest{
		Title:  strings.TrimSpace(r.FormValue("title")),
		Artist: strings.TrimSpace(r.FormValue("artist")),
		Album:  strings.TrimSpace(r.FormValue("album")),
		Format: strings.TrimSpace(r.FormValue("format")),
	}
	if err := req.Validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "file field is required")
		return
	}
	defer file.Close()

	if header.Size <= 0 {
		writeErr(w, http.StatusBadRequest, "empty file")
		return
	}
	if header.Size > maxUploadBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, "file too large")
		return
	}

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext == "" {
		writeErr(w, http.StatusBadRequest, "file must have an extension")
		return
	}
	if req.Format == "" {
		req.Format = strings.TrimPrefix(ext, ".")
	}

	var (
		coverFile   multipart.File
		coverHeader *multipart.FileHeader
		imgExt      string
	)

	if cf, ch, cerr := r.FormFile("cover"); cerr == nil {
		coverFile = cf
		coverHeader = ch
		defer coverFile.Close()

		if coverHeader.Size <= 0 {
			writeErr(w, http.StatusBadRequest, "empty cover file")
			return
		}
		if coverHeader.Size > maxCoverBytes {
			writeErr(w, http.StatusRequestEntityTooLarge, "cover too large")
			return
		}

		imgExt = strings.ToLower(filepath.Ext(coverHeader.Filename))
		if !isAllowedImageExt(imgExt) {
			writeErr(w, http.StatusBadRequest, "cover must be jpg/png/webp/gif")
			return
		}
	} else if !errors.Is(cerr, http.ErrMissingFile) {
		writeErr(w, http.StatusBadRequest, "invalid cover field")
		return
	}
	// ---- 4. Persist (audio + song + optional cover in one tx) ----
	song, err := c.svc.Create(r.Context(), userID, dto.CreateSongInput{
		Title:  req.Title,
		Artist: req.Artist,
		Album:  req.Album,
		Format: req.Format,
	}, dto.Fileinput{
		File: file,
		Ext:  ext,
	}, dto.CoverFileinput{
		Fileinput: dto.Fileinput{
			File: coverFile,
			Ext:  imgExt,
		},
	}, clientIP)
	if err != nil {
		// fmt.Println(saved)
		// // Roll back BOTH files. DB is clean (tx rolled back).
		// if delErr := c.storage.Delete(r.Context(), saved.RelPath); delErr != nil {
		// 	c.log.Error("rollback audio delete failed", "path", saved.RelPath, "err", delErr)
		// }
		// if savedCoverPath != "" {
		// 	if delErr := c.storage.Delete(r.Context(), savedCoverPath); delErr != nil {
		// 		c.log.Error("rollback cover delete failed", "path", savedCoverPath, "err", delErr)
		// 	}
		// }
		c.handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toResponse(*song))
}

func (c *SongController) EnqueueDownload(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	user, _ := c.userRepo.FindByID(r.Context(), userID)

	var req dto.DownloadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.VideoID == "" {
		writeErr(w, http.StatusBadRequest, "video_id is required")
		return
	}
	exist, err := c.usersongRepo.VideoIDExists(r.Context(), nil, 0, req.VideoID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("check video_id: %w", err))
		return
	}
	if exist {
		writeErr(w, http.StatusBadRequest, "Video ID is Already donwloaded")
		return
	}

	total, _, err := c.usersongRepo.CountByUser(r.Context(), nil, userID)

	if err != nil {
		c.log.Error("Count user_song", "err", err, "video_id", req.VideoID)
		writeErr(w, http.StatusInternalServerError, fmt.Sprintf("Count by user = %s", err))
		return
	}

	maxCap, err := c.usersettingRepo.GetMaxCapacity(r.Context(), userID)

	if maxCap > 0 && total >= maxCap {
		writeErr(w, http.StatusInternalServerError, fmt.Sprintf("%w: user %d at capacity (%d/%d)", songsvc.ErrLimitReached, userID, total, maxCap))
		return
	}

	task, err := jobs.NewDownloadTask(jobs.DownloadPayload{
		UserID:    userID,
		VideoID:   req.VideoID,
		Title:     req.Title,
		Artist:    req.Artist,
		AlbumName: req.AlbumName,
		Thumbnail: req.Thumbnail,
		Email:     user.Email,
		ClientIP:  string(httpx.ClientIP(r)),
		QueuedAt:  time.Now(),
	})
	if err != nil {
		c.log.Error("build task", "err", err)
		writeErr(w, http.StatusInternalServerError, "enqueue failed")
		return
	}

	info, err := c.queue.Enqueue(task)
	if errors.Is(err, asynq.ErrDuplicateTask) {
		writeJSON(w, http.StatusAccepted, map[string]any{
			"status":  "already_queued",
			"message": "This download is already in progress. You'll get an email when it's done.",
		})
		return
	}
	if err != nil {
		c.log.Error("enqueue download", "err", err)
		writeErr(w, http.StatusServiceUnavailable, "queue unavailable")
		return
	}

	c.log.Info("download enqueued", "job_id", info.ID, "video_id", req.VideoID, "user_id", userID)

	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":  "queued",
		"job_id":  info.ID,
		"message": "Queued. An email will be sent to you when the download completes.",
	})
}

// func (c *SongController) update(w http.ResponseWriter, r *http.Request) {
// 	id, err := parseID(r)
// 	if err != nil {
// 		writeErr(w, http.StatusBadRequest, "invalid id")
// 		return
// 	}

// 	var req songdto.UpdateSongRequest
// 	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
// 		writeErr(w, http.StatusBadRequest, "invalid JSON body")
// 		return
// 	}

// 	s, err := c.svc.Update(r.Context(), id, songsvc.UpdateSongInput{
// 		Title:    req.Title,
// 		Artist:   req.Artist,
// 		Album:    req.Album,
// 		Duration: req.Duration,
// 		Format:   req.Format,
// 	})
// 	if err != nil {
// 		c.handleServiceErr(w, err)
// 		return
// 	}
// 	writeJSON(w, http.StatusOK, toResponse(*s))
// }

func (c *SongController) delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := c.svc.Delete(r.Context(), id); err != nil {
		c.handleServiceErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- helpers ----

func (c *SongController) handleServiceErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, songsvc.ErrNotFound):
		writeErr(w, http.StatusNotFound, "song not found")
	case errors.Is(err, songsvc.ErrDuplicateSong):
		writeErr(w, http.StatusConflict, "song with this file already exists")
	case errors.Is(err, songsvc.ErrInvalidInput):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		c.log.Error("song handler", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal error")
	}
}

func (c *SongController) SearchRemote(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	if query == "" {
		writeErr(w, http.StatusBadRequest, "q is required")
		return
	}
	limit := int32(10)
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n >= 1 && n <= 30 {
			limit = int32(n)
		}
	}

	songs, err := c.svc.SearchRemote(r.Context(), query, limit)
	if err != nil {
		c.log.Error("remote search failed", "err", err)
		writeErr(w, http.StatusBadGateway, "upstream music provider unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"query":   query,
		"results": songs,
	})
}

func (c *SongController) GetLyric(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid lyric id")
		return
	}
	lyric, err := c.svc.GetLyric(r.Context(), id)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			writeErr(w, http.StatusNotFound, "lyric not found")
			return
		}
		c.log.Error("get lyric failed", "err", err)
		writeErr(w, http.StatusBadGateway, "lyric provider error")
		return
	}
	writeJSON(w, http.StatusOK, lyric)
}

func (c *SongController) SearchLyrics(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	if query == "" {
		writeErr(w, http.StatusBadRequest, "query parameter 'q' is required")
		return
	}
	if len(query) > 200 {
		writeErr(w, http.StatusBadRequest, "'q' must be <= 200 characters")
		return
	}

	results, err := c.svc.SearchLyrics(r.Context(), query)
	if err != nil {
		switch status.Code(err) {
		case codes.NotFound:
			writeErr(w, http.StatusNotFound, "no lyrics found")
		case codes.InvalidArgument:
			writeErr(w, http.StatusBadRequest, "invalid query")
		case codes.Unavailable:
			c.log.Warn("lyrics provider unavailable", "err", err)
			writeErr(w, http.StatusServiceUnavailable, "lyrics provider temporarily unavailable")
		case codes.DeadlineExceeded:
			c.log.Warn("lyrics provider timeout", "err", err)
			writeErr(w, http.StatusGatewayTimeout, "lyrics provider timed out")
		default:
			c.log.Error("search lyrics failed", "err", err, "query", query)
			writeErr(w, http.StatusBadGateway, "upstream error")
		}
		return
	}

	writeJSON(w, http.StatusOK, musicpbdto.SearchLyricsResponse{
		Query:   query,
		Count:   len(results),
		Results: results,
	})
}
