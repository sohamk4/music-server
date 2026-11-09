package controller

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/sohamk4/music-server/internal/storage"

	songmodels "github.com/sohamk4/music-server/internal/song/models"
	songsvc "github.com/sohamk4/music-server/internal/song/services"
)

// Narrow interface — only what streaming needs.
type AudioOpener interface {
	OpenAudio(ctx context.Context, songID int64) (*storage.Object, *songmodels.Song, error)
}

type StreamController struct {
	svc AudioOpener
	log *slog.Logger
}

func NewStreamController(svc AudioOpener, log *slog.Logger) *StreamController {
	return &StreamController{svc: svc, log: log}
}

func (c *StreamController) RegisterRoutes(r chi.Router) {
	r.Get("/songs/{id}/stream", c.stream)
}

func (c *StreamController) stream(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid song id")
		return
	}
	// c.log.Info("stream request",
	// 	"song_id", id,
	// 	"range", r.Header.Get("Range"), // ← HERE
	// 	"if_none_match", r.Header.Get("If-None-Match"), // ← cache check
	// 	"user_agent", r.Header.Get("User-Agent"), // ← which browser
	// 	"referer", r.Header.Get("Referer"),
	// )

	obj, song, err := c.svc.OpenAudio(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, songsvc.ErrNotFound):
			writeErr(w, http.StatusNotFound, "song not found")
		case errors.Is(err, storage.ErrFileNotFound):
			c.log.Error("audio file missing on disk", "song_id", id, "err", err)
			writeErr(w, http.StatusNotFound, "audio unavailable")
		default:
			c.log.Error("stream open", "song_id", id, "err", err)
			writeErr(w, http.StatusInternalServerError, "could not stream")
		}
		return
	}
	defer obj.Reader.Close()

	// ---- HTTP cache headers ----
	// Tell clients they can cache this audio for a while.
	// The bytes for a given song id never change (audio_file_id is immutable
	// per song; if it ever changes, bump the ETag by re-deriving).
	contentType := obj.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")

	// ---- Stream with Range support ----
	// ServeContent handles:
	//   - Range: bytes=START-END  (seek)
	//   - If-Range / If-None-Match / If-Modified-Since
	//   - 206 Partial Content
	//   - 416 Range Not Satisfiable
	// The name parameter is only used for MIME sniffing when Content-Type
	// is unset — we set it explicitly, so a simple filename hint is enough.
	name := "song-" + strconv.FormatInt(song.ID, 10) + "." + song.Format
	http.ServeContent(w, r, name, obj.ModTime, obj.Reader)
}

// Unused helper — kept for future when you want to enforce a "download vs stream" mode.
func isDownload(r *http.Request) bool {
	return strings.Contains(r.URL.Query().Get("download"), "1") ||
		strings.Contains(r.URL.Query().Get("download"), "true")
}
