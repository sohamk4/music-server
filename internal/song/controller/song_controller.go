package controller

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	fsmodels "github.com/sohamk4/music-server/internal/filestorage/models" // fsmodels

	dto "github.com/sohamk4/music-server/internal/song/dto"
	"github.com/sohamk4/music-server/internal/song/models"
	songsvc "github.com/sohamk4/music-server/internal/song/services"
	storage "github.com/sohamk4/music-server/internal/storage"
)

type SongService interface {
	Create(ctx context.Context, in dto.CreateSongInput) (*models.Song, error)
	Get(ctx context.Context, id int64) (*models.Song, error)
	GetWithAudio(ctx context.Context, id int64) (*models.Song, *fsmodels.FileStorage, error)
	Delete(ctx context.Context, id int64) error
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
	// r.Get("/songs", c.list)
	r.Get("/songs/{id}", c.get)
	r.Post("/songs", c.create)
	// r.Patch("/songs/{id}", c.update)
	r.Delete("/songs/{id}", c.delete)
}

// ---- Handlers ----

// func (c *SongController) list(w http.ResponseWriter, r *http.Request) {
// 	q := r.URL.Query()
// 	limit, _ := strconv.Atoi(q.Get("limit"))
// 	offset, _ := strconv.Atoi(q.Get("offset"))

// 	songs, total, err := c.svc.List(r.Context(), songsvc.ListSongsInput{
// 		Artist: q.Get("artist"),
// 		Album:  q.Get("album"),
// 		Search: q.Get("q"),
// 		Limit:  limit,
// 		Offset: offset,
// 	})
// 	if err != nil {
// 		c.log.Error("list songs", "err", err)
// 		writeErr(w, http.StatusInternalServerError, "could not list songs")
// 		return
// 	}

// 	items := make([]songdto.SongResponse, 0, len(songs))
// 	for _, s := range songs {
// 		items = append(items, toResponse(s))
// 	}
// 	writeJSON(w, http.StatusOK, songdto.ListSongsResponse{Items: items, Total: total})
// }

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
	// ---- 1. Parse ----
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+maxCoverBytes+1<<20)
	if err := r.ParseMultipartForm(maxFormMemory); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid multipart form")
		return
	}
	defer r.MultipartForm.RemoveAll()

	req := dto.CreateSongRequest{
		Title:    strings.TrimSpace(r.FormValue("title")),
		Artist:   strings.TrimSpace(r.FormValue("artist")),
		Album:    strings.TrimSpace(r.FormValue("album")),
		Format:   strings.TrimSpace(r.FormValue("format")),
		Duration: atoiSafe(r.FormValue("duration")),
	}
	if err := req.Validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	// ---- audio ----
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

	// ---- 2. Save audio ----
	relPath, err := storage.BuildRelPath("audio", req.Album, req.Artist, req.Title, ext)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	saved, err := c.storage.Save(r.Context(), file, relPath)
	if err != nil {
		if errors.Is(err, storage.ErrPathExists) {
			writeErr(w, http.StatusConflict, "a file already exists for this album/title")
			return
		}
		c.log.Error("save audio", "err", err, "path", relPath)
		writeErr(w, http.StatusBadRequest, "could not save audio")
		return
	}

	// ---- 3. Optional cover ----
	var coverInput *dto.CreateCoverInput
	var savedCoverPath string

	if coverFile, coverHeader, cerr := r.FormFile("cover"); cerr == nil {
		defer coverFile.Close()

		if coverHeader.Size <= 0 {
			_ = c.storage.Delete(saved.RelPath)
			writeErr(w, http.StatusBadRequest, "empty cover file")
			return
		}
		if coverHeader.Size > maxCoverBytes {
			_ = c.storage.Delete(saved.RelPath)
			writeErr(w, http.StatusRequestEntityTooLarge, "cover too large")
			return
		}

		imgExt := strings.ToLower(filepath.Ext(coverHeader.Filename))
		if !isAllowedImageExt(imgExt) {
			_ = c.storage.Delete(saved.RelPath)
			writeErr(w, http.StatusBadRequest, "cover must be jpg/png/webp/gif")
			return
		}

		coverRel, err := storage.BuildRelPath("artwork", req.Album, req.Artist, "cover", imgExt)
		if err != nil {
			_ = c.storage.Delete(saved.RelPath)
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}

		savedCover, err := c.storage.Save(r.Context(), coverFile, coverRel)
		if err != nil {
			_ = c.storage.Delete(saved.RelPath)
			if errors.Is(err, storage.ErrPathExists) {
				writeErr(w, http.StatusConflict, "a cover already exists for this album/title")
				return
			}
			c.log.Error("save cover", "err", err, "path", coverRel)
			writeErr(w, http.StatusBadRequest, "could not save cover")
			return
		}
		savedCoverPath = savedCover.RelPath

		coverInput = &dto.CreateCoverInput{
			StorageKey: savedCover.RelPath,
			SizeBytes:  savedCover.Size,
			Checksum:   savedCover.Checksum,
			MimeType:   mimeForImageFormat(imgExt),
			Backend:    "local",
		}
	} else if !errors.Is(cerr, http.ErrMissingFile) {
		_ = c.storage.Delete(saved.RelPath)
		writeErr(w, http.StatusBadRequest, "invalid cover field")
		return
	}

	// ---- 4. Persist (audio + song + optional cover in one tx) ----
	song, err := c.svc.Create(r.Context(), dto.CreateSongInput{
		Title:      req.Title,
		Artist:     req.Artist,
		Album:      req.Album,
		Duration:   req.Duration,
		Format:     req.Format,
		StorageKey: saved.RelPath,
		SizeBytes:  saved.Size,
		Checksum:   saved.Checksum,
		MimeType:   mimeForAudioFormat(req.Format),
		Backend:    "local",
		Cover:      coverInput,
	})
	if err != nil {
		// Roll back BOTH files. DB is clean (tx rolled back).
		if delErr := c.storage.Delete(saved.RelPath); delErr != nil {
			c.log.Error("rollback audio delete failed", "path", saved.RelPath, "err", delErr)
		}
		if savedCoverPath != "" {
			if delErr := c.storage.Delete(savedCoverPath); delErr != nil {
				c.log.Error("rollback cover delete failed", "path", savedCoverPath, "err", delErr)
			}
		}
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
