package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strings"

	fsmodels "github.com/sohamk4/music-server/internal/filestorage/models" // fsmodels
	fsrepo "github.com/sohamk4/music-server/internal/filestorage/repository"
	"github.com/sohamk4/music-server/internal/mail"
	"github.com/sohamk4/music-server/internal/musicprovider"
	musicpbdto "github.com/sohamk4/music-server/internal/musicprovider/dto"
	"github.com/sohamk4/music-server/internal/platform"
	dto "github.com/sohamk4/music-server/internal/song/dto"
	"github.com/sohamk4/music-server/internal/song/models"
	"github.com/sohamk4/music-server/internal/song/repository"
	"github.com/sohamk4/music-server/internal/storage"
	store "github.com/sohamk4/music-server/internal/storage"
)

var (
	ErrInvalidInput     = errors.New("invalid input")
	ErrDuplicateSong    = errors.New("duplicate song")
	ErrNotFound         = repository.ErrNotFound
	ErrInvalidAudioFile = repository.ErrInvalidAudioFile
	ErrLimitReached     = errors.New("upload limit reached")
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

type SongService interface {
	Create(ctx context.Context, userID int64, in dto.CreateSongInput, file dto.Fileinput, coverfile dto.CoverFileinput, clientIP net.IP) (*models.Song, error)
	Get(ctx context.Context, id int64) (*models.Song, error)
	GetWithAudio(ctx context.Context, id int64) (*models.Song, *fsmodels.FileStorage, error)
	OpenAudio(ctx context.Context, songID int64) (*storage.Object, *models.Song, error)
	OpenAudioAt(ctx context.Context, songID, offset int64) (*storage.Object, *models.Song, error)
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context, in dto.ListSongsInput) ([]models.Song, int, error)
	SearchRemote(ctx context.Context, query string, limit int32) ([]musicpbdto.Song, error)
	GetRemoteSong(ctx context.Context, videoID string) (*musicpbdto.Song, error)
	SearchLyrics(ctx context.Context, query string) ([]musicpbdto.LyricsSearchResult, error)
	GetLyric(ctx context.Context, id int64) (*musicpbdto.Lyrics, error)
}

type songService struct {
	db           *platform.DB
	songRepo     repository.SongRepository
	usersongRepo repository.UserSongRepo
	fsRepo       fsrepo.FileStorageRepository
	storage      *storage.Local
	provider     *musicprovider.Provider
	mail         mail.Config
}

func NewSongService(
	db *platform.DB,
	songRepo repository.SongRepository,
	usersongRepo repository.UserSongRepo,
	fsRepo fsrepo.FileStorageRepository,
	storage *storage.Local,
	mail mail.Config,
	provider *musicprovider.Provider,
) SongService {
	return &songService{
		db:           db,
		songRepo:     songRepo,
		usersongRepo: usersongRepo,
		fsRepo:       fsRepo,
		storage:      storage,
		provider:     provider,
		mail:         mail,
	}
}

const maxUploadsPerUser = 4

func (s *songService) Create(ctx context.Context, userID int64, in dto.CreateSongInput, file dto.Fileinput, coverfile dto.CoverFileinput, clientIP net.IP) (*models.Song, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: title required", ErrInvalidInput)
	}

	// ---- 2. Save audio ----
	relPath, err := store.BuildRelPath("audio", in.Album, in.Artist, in.Title, file.Ext)
	if err != nil {
		return nil, fmt.Errorf(err.Error())
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	saved, err := s.storage.Save(ctx, "audio", tx, file.File, relPath, mimeForAudioFormat(file.Ext))
	if err != nil {
		if errors.Is(err, storage.ErrPathExists) {
			return nil, fmt.Errorf("a file already exists for this album/title")
		}
		return nil, fmt.Errorf(err.Error())
	}

	var (
		savedCoverPath string
		coverFileID    *int64
	)

	if coverfile.File != nil {
		coverRel, err := storage.BuildRelPath("artwork", in.Album, in.Artist, "cover", coverfile.Ext)
		if err != nil {
			return nil, err
		}

		savedCover, err := s.storage.Save(ctx, "artwork", tx, coverfile.File, coverRel, mimeForImageExt(coverfile.Ext))
		if err != nil {
			if errors.Is(err, storage.ErrPathExists) {
				return nil, fmt.Errorf("a cover already exists for this album/title")
			}
			return nil, fmt.Errorf("could not save cover: %w", err)
		}
		v := savedCover.FileStorageID
		coverFileID = &v
	}

	total, _, err := s.usersongRepo.CountByUser(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("count user uploads: %w", err)
	}
	if total >= maxUploadsPerUser {
		return nil, fmt.Errorf("%w: upload limit reached (max %d)", ErrLimitReached, maxUploadsPerUser)
	}

	// 3. song
	song, err := s.songRepo.CreateTx(ctx, tx, &models.Song{
		Title:       title,
		Artist:      strings.TrimSpace(in.Artist),
		Album:       strings.TrimSpace(in.Album),
		AudioFileID: saved.FileStorageID,
		CoverFileID: coverFileID,
		Duration:    int(saved.Duration.Seconds()),
		Format:      strings.ToLower(strings.TrimSpace(in.Format)),
	})
	if err != nil {
		return nil, fmt.Errorf("insert song: %w", err)
	}

	if err := s.usersongRepo.Add(ctx, tx, userID, song.ID); err != nil {
		return nil, fmt.Errorf("attach song to user: %w", err)
	}

	if err := tx.Commit(); err != nil {
		// Roll back BOTH files. DB is clean (tx rolled back).
		if delErr := s.storage.Delete(ctx, tx, saved.RelPath); delErr != nil {
			fmt.Errorf("rollback audio delete failed", "path", saved.RelPath, "err", delErr)
		}
		if savedCoverPath != "" {
			if delErr := s.storage.Delete(ctx, tx, savedCoverPath); delErr != nil {
				fmt.Errorf("rollback cover delete failed", "path", savedCoverPath, "err", delErr)
			}
		}
		return nil, fmt.Errorf("commit: %w", err)
	}
	err = mail.NotifyDeveloperSongCreated(s.mail, song.ID, userID, ipString(clientIP))

	if err != nil {
		fmt.Printf("Failed to send email: %v\n", err)
	}

	return song, nil
}

func ipString(ip net.IP) string {
	if ip == nil {
		return ""
	}
	return ip.String()
}
func (s *songService) List(
	ctx context.Context,
	in dto.ListSongsInput,
) ([]models.Song, int, error) {

	limit := in.Limit
	switch {
	case limit <= 0:
		limit = defaultLimit
	case limit > maxLimit:
		limit = maxLimit
	}

	offset := in.Offset
	if offset < 0 {
		offset = 0
	}

	songs, total, err := s.songRepo.List(
		ctx,
		in.Artist,
		in.Album,
		in.Search,
		limit,
		offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list songs: %w", err)
	}

	return songs, total, nil
}

func intPtr(v int) *int { return &v }

func (s *songService) Get(ctx context.Context, id int64) (*models.Song, error) {
	return s.songRepo.FindByID(ctx, id)
}

func (s *songService) GetWithAudio(ctx context.Context, id int64) (*models.Song, *fsmodels.FileStorage, error) {
	return s.songRepo.FindWithAudio(ctx, id)
}

func (s *songService) OpenAudio(ctx context.Context, songID int64) (*storage.Object, *models.Song, error) {
	song, fs, err := s.songRepo.FindWithAudio(ctx, songID)
	if err != nil {
		return nil, nil, err
	}

	obj, err := s.storage.Open(ctx, fs.StorageKey)
	if err != nil {
		if errors.Is(err, storage.ErrFileNotFound) {
			// DB row exists but file is gone — data inconsistency.
			return nil, nil, fmt.Errorf("audio file missing for song %d: %w", songID, err)
		}
		return nil, nil, fmt.Errorf("open audio: %w", err)
	}

	obj.ContentType = fs.MimeType
	if obj.ContentType == "" {
		obj.ContentType = mimeForAudioFormat(song.Format)
	}
	return obj, song, nil
}

func (s *songService) OpenAudioAt(ctx context.Context, songID, offset int64) (*storage.Object, *models.Song, error) {
	obj, song, err := s.OpenAudio(ctx, songID)
	if err != nil {
		return nil, nil, err
	}
	if offset > 0 {
		if _, err := obj.Reader.Seek(offset, io.SeekStart); err != nil {
			obj.Reader.Close()
			return nil, nil, fmt.Errorf("seek to %d: %w", offset, err)
		}
	}
	return obj, song, nil
}

func (s *songService) Delete(ctx context.Context, id int64) error {
	// Delete song; file_storage row is left for GC (another song may share it).
	return s.songRepo.Delete(ctx, id)
}

// sanitizePath forces a clean, relative, forward-slash path under data/music.
func sanitizePath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New("file_path required")
	}
	p = filepath.ToSlash(p)
	p = strings.TrimPrefix(p, "/")
	p = filepath.ToSlash(filepath.Clean(p))
	if p == "." || strings.HasPrefix(p, "..") || strings.Contains(p, "/../") {
		return "", errors.New("file_path must be relative and cannot escape the music directory")
	}
	return p, nil
}

func (s *songService) BuildFilePath(kind, album, artist, title, ext string) (string, error) {
	return store.BuildRelPath(kind, album, artist, title, ext)
}

func (s *songService) SearchRemote(ctx context.Context, query string, limit int32) ([]musicpbdto.Song, error) {
	if s.provider == nil {
		return nil, errors.New("music provider not configured")
	}
	return s.provider.ScrapeSongs(ctx, query, limit)
}

func (s *songService) GetRemoteSong(ctx context.Context, videoID string) (*musicpbdto.Song, error) {
	return s.provider.GetSongByID(ctx, videoID)
}

func (s *songService) SearchLyrics(ctx context.Context, query string) ([]musicpbdto.LyricsSearchResult, error) {
	if s.provider == nil {
		return nil, errors.New("music provider not configured")
	}

	raw, err := s.provider.SearchLyrics(ctx, query) // returns []*musicpb.SearchResult
	if err != nil {
		return nil, err
	}

	out := make([]musicpbdto.LyricsSearchResult, 0, len(raw))
	for _, r := range raw {
		if r == nil {
			continue
		}
		out = append(out, musicpbdto.LyricsSearchResult{
			ID:         r.Id,
			Name:       r.Name,
			Artist:     r.Artist,
			AlbumName:  r.AlbumName,
			MatchScore: r.MatchScore,
		})
	}
	return out, nil
}

func (s *songService) GetLyric(ctx context.Context, id int64) (*musicpbdto.Lyrics, error) {
	return s.provider.GetLyricByID(ctx, id)
}
