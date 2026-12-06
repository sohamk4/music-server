package controller

import (
	"context"
	"errors"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	fsmodels "github.com/sohamk4/music-server/internal/filestorage/models" // fsmodels
	"github.com/sohamk4/music-server/internal/httpx"
	"github.com/sohamk4/music-server/internal/middleware"

	dto "github.com/sohamk4/music-server/internal/song/dto"
	"github.com/sohamk4/music-server/internal/song/models"
	songsvc "github.com/sohamk4/music-server/internal/song/services"
	storage "github.com/sohamk4/music-server/internal/storage"
)

type SongService interface {
	Create(ctx context.Context, userID int64, in dto.CreateSongInput, file dto.Fileinput, coverfile dto.CoverFileinput, clientIP net.IP) (*models.Song, error)
	Get(ctx context.Context, id int64) (*models.Song, error)
	GetWithAudio(ctx context.Context, id int64) (*models.Song, *fsmodels.FileStorage, error)
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context, in dto.ListSongsInput) ([]models.Song, int, error)
}

type SongController struct {
	svc     SongService
	storage *storage.Local
	log     *slog.Logger
}

const (
	maxUploadBytes = 50 << 20 // 50 MiB
	maxFormMemory  = 8 << 20  // 8 MiB in-memory before spill to temp file
	maxCoverBytes  = 10 << 20
)

func NewSongController(svc SongService, store *storage.Local, log *slog.Logger) *SongController {
	return &SongController{svc: svc, storage: store, log: log}
}

func (c *SongController) RegisterRoutes(r chi.Router) {
	r.Get("/songs", c.list)
	r.Get("/songs/{id}", c.get)
	r.Post("/songs", c.create)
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
