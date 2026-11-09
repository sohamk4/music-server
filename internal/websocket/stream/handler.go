// ws/stream/handler.go
package stream

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/sohamk4/music-server/internal/song/models"
	"github.com/sohamk4/music-server/internal/storage"

	sv "github.com/sohamk4/music-server/internal/song/services"
)

const (
	chunkSize    = 64 * 1024 // 64 KiB per binary frame — good for most clients
	writeWait    = 10 * time.Second
	pongWait     = 60 * time.Second
	pingPeriod   = (pongWait * 9) / 10
	maxMsgSize   = 4 * 1024 // JSON control frames are tiny
	readBufSize  = 1024
	writeBufSize = 4096
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  readBufSize,
	WriteBufferSize: writeBufSize,
	CheckOrigin:     func(r *http.Request) bool { return true }, // tighten in prod
}

type Service interface {
	OpenAudioAt(ctx context.Context, songID, offset int64) (*storage.Object, *models.Song, error)
}

type Handler struct {
	svc Service
	log *slog.Logger
}

func NewHandler(svc Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/stream", h.stream)
}

func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	// Parse ?id= (optional if the client sends "open" with song_id).
	var initialID int64
	if q := r.URL.Query().Get("id"); q != "" {
		id, err := strconv.ParseInt(q, 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "invalid song id", http.StatusBadRequest)
			return
		}
		initialID = id
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.log.Error("ws upgrade", "err", err)
		return
	}
	defer conn.Close()

	conn.SetReadLimit(maxMsgSize)
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	// Ping ticker in a separate goroutine? Simpler: drive pings from the
	// write path below, since this handler is sequential (read → write).
	// We'll fold the ping into the send loop's select.

	// If the client supplied ?id=N, start streaming immediately.
	if initialID > 0 {
		if err := h.pumpAudio(r.Context(), conn, initialID, 0); err != nil {
			h.log.Info("stream ended", "song_id", initialID, "err", err)
		}
	}

	// Control loop: read JSON frames until the client closes or errors.
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err,
				websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				h.log.Info("ws read", "err", err)
			}
			return
		}

		var msg ClientMsg
		if err := json.Unmarshal(data, &msg); err != nil {
			_ = writeJSON(conn, ServerMsg{Type: "error", Error: "bad json"})
			continue
		}

		switch msg.Type {
		case "open":
			if msg.SongID <= 0 {
				_ = writeJSON(conn, ServerMsg{Type: "error", Error: "song_id required"})
				continue
			}
			if err := h.pumpAudio(r.Context(), conn, msg.SongID, 0); err != nil {
				h.log.Info("stream ended", "song_id", msg.SongID, "err", err)
			}

		case "seek":
			if msg.SongID <= 0 || msg.Offset < 0 {
				_ = writeJSON(conn, ServerMsg{Type: "error", Error: "song_id and offset required"})
				continue
			}
			if err := writeJSON(conn, ServerMsg{Type: "seeked", Offset: msg.Offset}); err != nil {
				return
			}
			if err := h.pumpAudio(r.Context(), conn, msg.SongID, msg.Offset); err != nil {
				h.log.Info("stream ended", "song_id", msg.SongID, "err", err)
			}

		case "close":
			_ = conn.WriteMessage(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
			return

		default:
			_ = writeJSON(conn, ServerMsg{Type: "error", Error: "unknown type"})
		}
	}
}

// pumpAudio sends meta, then binary frames until EOF or error.
func (h *Handler) pumpAudio(ctx context.Context, conn *websocket.Conn, songID, offset int64) error {
	obj, song, err := h.svc.OpenAudioAt(ctx, songID, offset)
	if err != nil {
		switch {
		case errors.Is(err, sv.ErrNotFound):
			_ = writeJSON(conn, ServerMsg{Type: "error", Error: "song not found"})
			return nil
		case errors.Is(err, storage.ErrFileNotFound):
			_ = writeJSON(conn, ServerMsg{Type: "error", Error: "audio unavailable"})
			return nil
		default:
			h.log.Error("open audio", "song_id", songID, "err", err)
			_ = writeJSON(conn, ServerMsg{Type: "error", Error: "could not stream"})
			return nil
		}
	}
	defer obj.Reader.Close()

	ct := obj.ContentType
	if ct == "" {
		ct = mimeForAudioFormat(song.Format)
	}

	// 1. Meta frame so the client knows what's coming.
	if err := writeJSON(conn, ServerMsg{
		Type:        "meta",
		ContentType: ct,
		Size:        obj.Size, // include if storage.Object exposes it
		Format:      song.Format,
		Offset:      offset,
	}); err != nil {
		return err
	}

	// 2. Binary chunk loop.
	buf := make([]byte, chunkSize)
	for {
		// Respect client disconnect and server shutdown.
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		n, rerr := obj.Reader.Read(buf)
		if n > 0 {
			_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := conn.WriteMessage(websocket.BinaryMessage, buf[:n]); err != nil {
				return err
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				_ = writeJSON(conn, ServerMsg{Type: "end"})
				return nil
			}
			return rerr
		}
	}
}

func writeJSON(conn *websocket.Conn, v ServerMsg) error {
	_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
	return conn.WriteMessage(websocket.TextMessage, v.Bytes())
}

func mimeForAudioFormat(format string) string {
	switch strings.ToLower(format) {
	case "mp3":
		return "audio/mpeg"
	case "flac":
		return "audio/flac"
	case "ogg":
		return "audio/ogg"
	case "m4a":
		return "audio/mp4"
	case "wav":
		return "audio/wav"
	default:
		return "application/octet-stream"
	}
}
