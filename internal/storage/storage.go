package storage

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	audioinfo "github.com/sohamk4/music-server/internal/audioinfo"
	"github.com/sohamk4/music-server/internal/filestorage/models"
	fsmodels "github.com/sohamk4/music-server/internal/filestorage/models"
	fsrepo "github.com/sohamk4/music-server/internal/filestorage/repository"
)

type Local struct {
	root   string // e.g. "data/music"
	fsRepo fsrepo.FileStorageRepository
}

func NewLocal(root string) (*Local, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir storage root: %w", err)
	}
	return &Local{root: root}, nil
}

func (l *Local) SetFilestorageRepo(p fsrepo.FileStorageRepository) {
	if p == nil {
		panic("SetFilestorage: nil")
	}
	if l.fsRepo != nil {
		panic("SetPlaybackService: already set")
	}
	l.fsRepo = p
}

type SaveResult struct {
	FileStorageID int64
	RelPath       string
	Size          int64
	Checksum      string
	Duration      time.Duration
}

type Object struct {
	Reader      io.ReadSeekCloser
	Size        int64
	ModTime     time.Time
	ContentType string
}

var (
	ErrPathExists      = errors.New("file already exists at this path")
	ErrEmptyFile       = errors.New("uploaded file is empty")
	ErrUnsupportedType = errors.New("unsupported file type")
	ErrFileNotFound    = errors.New("file not found in storage")
)

func extAllowed(kind, ext string) bool {
	m, ok := allowedExt[kind]
	if !ok {
		return false
	}
	return m[strings.ToLower(ext)]
}

// sniffHead reads up to 512 bytes without consuming them from r

func sniffHead(r io.Reader) (head []byte, rest io.Reader, err error) {
	br := bufio.NewReader(r)
	head, err = br.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return nil, nil, err
	}
	return head, br, nil // br replays the peeked bytes on Read
}

func contentAllowed(kind string, head []byte, ext string) bool {
	detected := http.DetectContentType(head)

	switch kind {
	case "audio":
		// Browsers/Go report audio as audio/* for mp3, ogg, wav; but
		// m4a/aac/flac often come back as application/octet-stream or
		// video/mp4. So: accept audio/*, and for the octet-stream /
		// mp4 cases, trust the (already allow-listed) extension.
		if strings.HasPrefix(detected, "audio/") {
			return true
		}
		if detected == "application/octet-stream" || detected == "video/mp4" {
			return extAllowed(kind, ext)
		}
		return false

	case "artwork":
		return strings.HasPrefix(detected, "image/")

	case "lyrics":
		// .lrc/.srt/.vtt/.txt are plain text; DetectContentType returns
		// text/plain for these (or text/* variants). Reject anything
		// that looks binary.
		return strings.HasPrefix(detected, "text/")
	}
	return false
}

func (l *Local) Open(ctx context.Context, relPath string) (*Object, error) {
	full, err := l.resolve(relPath)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrFileNotFound
		}
		return nil, fmt.Errorf("open %s: %w", relPath, err)
	}

	stat, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("stat %s: %w", relPath, err)
	}
	if stat.IsDir() {
		_ = f.Close()
		return nil, fmt.Errorf("%s is a directory", relPath)
	}

	return &Object{
		Reader:      f,
		Size:        stat.Size(),
		ModTime:     stat.ModTime(),
		ContentType: "",
	}, nil
}

func (l *Local) Save(ctx context.Context, kind string, tx *sql.Tx, r io.Reader, relPath string, MimeType string) (SaveResult, error) {
	// extension allow-list
	ext := strings.ToLower(filepath.Ext(relPath))
	if ext == "" || !extAllowed(kind, ext) {
		return SaveResult{}, fmt.Errorf("%w: extension %q not allowed for kind %q", ErrUnsupportedType, ext, kind)
	}

	// peek head (no consumption)
	head, body, err := sniffHead(r)
	if err != nil {
		return SaveResult{}, fmt.Errorf("read head: %w", err)
	}

	// content check
	if !contentAllowed(kind, head, ext) {
		return SaveResult{}, fmt.Errorf("%w: content does not match %s", ErrUnsupportedType, kind)
	}

	//  resolve + write to disk
	full, err := l.resolve(relPath)
	if err != nil {
		return SaveResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return SaveResult{}, fmt.Errorf("mkdir %s: %w", filepath.Dir(full), err)
	}

	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return SaveResult{}, ErrPathExists
		}
		return SaveResult{}, fmt.Errorf("create file: %w", err)
	}

	h := sha256.New()
	mw := io.MultiWriter(f, h)
	size, copyErr := io.Copy(mw, body)
	closeErr := f.Close()

	if copyErr != nil {
		_ = os.Remove(full)
		return SaveResult{}, fmt.Errorf("write file: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(full)
		return SaveResult{}, fmt.Errorf("close file: %w", closeErr)
	}
	if size == 0 {
		_ = os.Remove(full)
		return SaveResult{}, ErrEmptyFile
	}

	checksum := hex.EncodeToString(h.Sum(nil))

	// Dedupe against existing file_storage rows.
	existing, err := l.fsRepo.FindByChecksum(ctx, tx, checksum, fsmodels.FileStorageFilter{
		Kind:    kind,
		Backend: "local",
	})
	if err != nil {
		_ = os.Remove(full)
		return SaveResult{}, fmt.Errorf("find existing by checksum: %w", err)
	}

	if existing != nil {
		// Duplicate bytes: delete the copy we just wrote, reuse the existing row.
		if rmErr := os.Remove(full); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			fmt.Errorf("dedupe: failed to remove duplicate file", "path", full, "err", rmErr)
		}

		// Re-probe duration from the existing file (best-effort) so the caller
		var dur time.Duration
		if kind == "audio" {
			if ef, rerr := l.resolve(existing.StorageKey); rerr == nil {
				if d, derr := audioinfo.Duration(ctx, ef); derr == nil {
					dur = d
				} else {
					fmt.Errorf("dedupe: duration probe", "key", existing.StorageKey, "err", derr)
				}
			}
		}

		return SaveResult{
			FileStorageID: existing.ID,
			RelPath:       existing.StorageKey,
			Size:          existing.SizeBytes,
			Checksum:      existing.Checksum,
			Duration:      dur,
		}, nil
	}

	// New bytes: probe duration, then create the file_storage row.
	var dur time.Duration
	if kind == "audio" {
		d, derr := audioinfo.Duration(ctx, full)
		if derr != nil {
			fmt.Errorf("audio duration", "path", relPath, "err", derr)
		} else {
			dur = d
		}
	}

	row, err := l.fsRepo.CreateTx(ctx, tx, &models.FileStorage{
		StorageKey: relPath,
		Kind:       kind,
		MimeType:   MimeType,
		SizeBytes:  size,
		Checksum:   checksum,
		Backend:    "local",
	})
	if err != nil {
		_ = os.Remove(full)
		return SaveResult{}, fmt.Errorf("create file_storage: %w", err)
	}

	return SaveResult{
		FileStorageID: row.ID,
		RelPath:       row.StorageKey,
		Size:          row.SizeBytes,
		Checksum:      row.Checksum,
		Duration:      dur,
	}, nil
}

// Delete removes a file.
func (l *Local) Delete(ctx context.Context, tx fsrepo.Querier, relPath string) error {
	full, err := l.resolve(relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete %s: %w", relPath, err)
	}
	return l.DeleteByKey(ctx, tx, relPath)
}

func (l *Local) DeleteByKey(ctx context.Context, tx fsrepo.Querier, storageKey string) error {
	f, err := l.fsRepo.FindByStorageKey(ctx, tx, storageKey)
	if err != nil {
		return fmt.Errorf("find file_storage by key %q: %w", storageKey, err)
	}

	if err := l.fsRepo.Delete(ctx, tx, f.ID); err != nil {
		return fmt.Errorf("delete file_storage row %d: %w", f.ID, err)
	}
	return nil
}

// Resolve validates that relPath is safe and returns the absolute path.
func (l *Local) Resolve(relPath string) (string, error) { return l.resolve(relPath) }

func (l *Local) resolve(relPath string) (string, error) {
	clean := filepath.ToSlash(filepath.Clean("/" + relPath))
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || strings.HasPrefix(clean, "..") {
		return "", errors.New("invalid path")
	}
	return filepath.Join(l.root, filepath.FromSlash(clean)), nil
}

func rootFor(kind string) (string, error) {
	switch kind {
	case "audio":
		return "music", nil
	case "artwork":
		return "artwork", nil
	case "lyrics":
		return "lyrics", nil
	default:
		return "", fmt.Errorf("unknown file kind %q", kind)
	}
}

// allowedExt maps each file kind to its permitted extensions (lowercase, dotted).
var allowedExt = map[string]map[string]bool{
	"audio": {
		".mp3": true, ".flac": true, ".m4a": true,
		".aac": true, ".ogg": true, ".opus": true, ".wav": true,
	},
	"artwork": {
		".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true,
	},
	"lyrics": {
		".lrc": true, ".txt": true, ".srt": true, ".vtt": true,
	},
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
