package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	fsmodels "github.com/sohamk4/music-server/internal/filestorage/models" // fsmodels
	fsrepo "github.com/sohamk4/music-server/internal/filestorage/repository"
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
)

type SongService interface {
	Create(ctx context.Context, in dto.CreateSongInput) (*models.Song, error)
	Get(ctx context.Context, id int64) (*models.Song, error)
	GetWithAudio(ctx context.Context, id int64) (*models.Song, *fsmodels.FileStorage, error)
	OpenAudio(ctx context.Context, songID int64) (*storage.Object, *models.Song, error)
	OpenAudioAt(ctx context.Context, songID, offset int64) (*storage.Object, *models.Song, error)
	Delete(ctx context.Context, id int64) error
}

type songService struct {
	db       *platform.DB
	songRepo repository.SongRepository
	fsRepo   fsrepo.FileStorageRepository
	storage  *storage.Local
}

func NewSongService(
	db *platform.DB,
	songRepo repository.SongRepository,
	fsRepo fsrepo.FileStorageRepository,
	storage *storage.Local,
) SongService {
	return &songService{
		db:       db,
		songRepo: songRepo,
		fsRepo:   fsRepo,
		storage:  storage,
	}
}

func (s *songService) Create(ctx context.Context, in dto.CreateSongInput) (*models.Song, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: title required", ErrInvalidInput)
	}
	if in.StorageKey == "" {
		return nil, fmt.Errorf("%w: storage_key required", ErrInvalidInput)
	}
	if in.SizeBytes <= 0 {
		return nil, fmt.Errorf("%w: size_bytes must be > 0", ErrInvalidInput)
	}
	if in.Cover != nil {
		if in.Cover.StorageKey == "" || in.Cover.SizeBytes <= 0 {
			return nil, fmt.Errorf("%w: cover storage_key/size required", ErrInvalidInput)
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// 1. audio file_storage
	audioFS, err := s.fsRepo.CreateTx(ctx, tx, &fsmodels.FileStorage{
		StorageKey: in.StorageKey,
		Kind:       "audio",
		MimeType:   in.MimeType,
		SizeBytes:  in.SizeBytes,
		Checksum:   in.Checksum,
		Backend:    in.Backend,
	})
	if err != nil {
		return nil, fmt.Errorf("insert audio file_storage: %w", err)
	}

	// 2. optional cover file_storage
	var coverFileID *int64
	if in.Cover != nil {
		coverFS, err := s.fsRepo.CreateTx(ctx, tx, &fsmodels.FileStorage{
			StorageKey: in.Cover.StorageKey,
			Kind:       "artwork",
			MimeType:   in.Cover.MimeType,
			SizeBytes:  in.Cover.SizeBytes,
			Checksum:   in.Cover.Checksum,
			Backend:    in.Cover.Backend,
		})
		if err != nil {
			return nil, fmt.Errorf("insert cover file_storage: %w", err)
		}
		coverFileID = &coverFS.ID
	}

	// 3. song (references both audio + optional cover)
	song, err := s.songRepo.CreateTx(ctx, tx, &models.Song{
		Title:       title,
		Artist:      strings.TrimSpace(in.Artist),
		Album:       strings.TrimSpace(in.Album),
		AudioFileID: audioFS.ID,
		CoverFileID: coverFileID, // nil when no cover
		Duration:    max(in.Duration, 0),
		Format:      strings.ToLower(strings.TrimSpace(in.Format)),
	})
	if err != nil {
		return nil, fmt.Errorf("insert song: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return song, nil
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
