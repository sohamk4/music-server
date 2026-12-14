package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"time"

	"github.com/hibiken/asynq"
	"github.com/sohamk4/music-server/internal/jobs"
	"github.com/sohamk4/music-server/internal/mail"
	"github.com/sohamk4/music-server/internal/musicprovider"
	"github.com/sohamk4/music-server/internal/song/dto"
	"github.com/sohamk4/music-server/internal/song/models"
	"github.com/sohamk4/music-server/internal/storage"
)

type SongService interface {
	Create(ctx context.Context, userID int64, in dto.CreateSongInput, file dto.Fileinput, coverfile dto.CoverFileinput, clientIP net.IP) (*models.Song, error)
}
type DownloadHandler struct {
	provider *musicprovider.Provider
	storage  *storage.Local
	songSvc  SongService
	mailer   mail.Config
	log      *slog.Logger
}

const (
	maxUploadBytes    = 50 << 20
	maxCoverBytes     = 10 << 20
	coverFetchTimeout = 15 * time.Second
)

func NewDownloadHandler(
	p *musicprovider.Provider,
	st *storage.Local,
	svc SongService,
	m mail.Config,
	log *slog.Logger,
) *DownloadHandler {
	return &DownloadHandler{provider: p, storage: st, songSvc: svc, mailer: m, log: log}
}

func (h *DownloadHandler) ProcessTask(ctx context.Context, t *asynq.Task) error {
	var p jobs.DownloadPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("unmarshal payload: %w: %w", err, asynq.SkipRetry)
	}

	h.log.Info("download job started", "video_id", p.VideoID, "user_id", p.UserID)

	// gRPC download ----
	body, meta, err := h.provider.DownloadAudio(ctx, p.VideoID)
	if err != nil {
		if isPermanentRPC(err) {
			_ = h.notifyFailure(ctx, p, err)
			return fmt.Errorf("%w: %w", err, asynq.SkipRetry)
		}
		h.log.Warn("download rpc failed; will retry", "err", err, "video_id", p.VideoID)
		return err
	}
	defer body.Close()
	file, size, tmpPath, err := spoolToTempFile(body, "ytdl-*.mp3")
	if err != nil {
		return err
	}
	defer os.Remove(tmpPath)
	defer file.Close()
	if size > maxUploadBytes {
		err := fmt.Errorf("download exceeds size limit: %d bytes > %d bytes", size, maxUploadBytes)
		h.log.Warn("rejecting oversized download",
			"video_id", p.VideoID,
			"user_id", p.UserID,
			"size", size,
			"limit", maxUploadBytes,
		)
		_ = h.notifyFailure(ctx, p, err)
		return fmt.Errorf("%w: %w", err, asynq.SkipRetry)
	}
	var (
		coverext string
		coverIn  dto.CoverFileinput
		coverOK  bool
	)
	if p.Thumbnail != "" {
		coverFile, coverExt, cerr := fetchCover(ctx, p.Thumbnail)
		if cerr != nil {
			h.log.Warn("cover fetch failed, continuing without cover",
				"err", cerr, "video_id", p.VideoID, "thumbnail", p.Thumbnail)
		} else if coverFile != nil {
			defer coverFile.Close()
			if coverExt == "" {
				coverExt = ".jpg"
			}
			coverext = coverExt
			coverOK = true
			coverIn = dto.CoverFileinput{
				Fileinput: dto.Fileinput{
					File: coverFile,
					Ext:  coverExt,
				},
			}
		}
	}

	title := firstNonEmpty(p.Title, meta.Title, "song")
	artist := firstNonEmpty(p.Artist, "Unknown Artist")
	album := p.AlbumName

	// ---- create DB row ----
	clientIP := net.ParseIP(p.ClientIP)
	if clientIP == nil {
		clientIP = net.IPv4(127, 0, 0, 1)
	}

	in := dto.CreateSongInput{
		Title:   title,
		Artist:  artist,
		Album:   album,
		Format:  "mp3",
		VideoID: p.VideoID,
	}

	song, createErr := h.songSvc.Create(
		ctx,
		p.UserID,
		in,
		dto.Fileinput{
			File: file,
			Ext:  ".mp3",
		},
		coverIn,
		clientIP,
	)

	if createErr != nil {
		h.log.Error("create song failed",
			"err", createErr, "video_id", p.VideoID)

		audioRel, pathErr := storage.BuildRelPath(
			"audio", in.Album, in.Artist, in.Title, ".mp3",
		)
		if pathErr != nil {
			h.log.Error("build audio rollback path failed",
				"err", pathErr, "video_id", p.VideoID)
		} else {
			if delErr := h.storage.Delete(ctx, nil, audioRel); delErr != nil {
				h.log.Error("rollback audio delete failed",
					"path", audioRel, "err", delErr)
			}
		}

		if coverOK {
			coverRel, pathErr := storage.BuildRelPath(
				"artwork", in.Album, in.Artist, "cover", coverext,
			)
			if pathErr != nil {
				h.log.Error("build cover rollback path failed",
					"err", pathErr, "video_id", p.VideoID)
			} else {
				if delErr := h.storage.Delete(ctx, nil, coverRel); delErr != nil {
					h.log.Error("rollback cover delete failed",
						"path", coverRel, "err", delErr)
				}
			}
		}

		if nerr := h.notifyFailure(ctx, p, createErr); nerr != nil {
			h.log.Warn("failure notification failed",
				"err", nerr, "email", p.Email)
		}

		return createErr
	}

	if err := mail.SendSongReadyEmail(h.mailer, p.Email, song.Title, song.ID); err != nil {
		h.log.Warn("email send failed", "err", err, "email", p.Email, "song_id", song.ID)
	}

	h.log.Info("download job complete", "video_id", p.VideoID, "song_id", song.ID, "path", song.AudioFileID)
	return nil
}

func (h *DownloadHandler) notifyFailure(ctx context.Context, p jobs.DownloadPayload, cause error) error {
	return mail.SendDownloadFailureEmail(h.mailer, p.Email, p.Title, cause.Error())
}
