package storage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Local struct {
	root string // e.g. "data/music"
}

func NewLocal(root string) (*Local, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir storage root: %w", err)
	}
	return &Local{root: root}, nil
}

// SaveResult is what the controller needs to persist in the DB.
type SaveResult struct {
	RelPath  string
	Size     int64
	Checksum string // sha256 hex of file contents
}

type Object struct {
	Reader      io.ReadSeekCloser
	Size        int64
	ModTime     time.Time
	ContentType string
}

var (
	ErrPathExists   = errors.New("file already exists at this path")
	ErrEmptyFile    = errors.New("uploaded file is empty")
	ErrFileNotFound = errors.New("file not found in storage")
)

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
		ContentType: "", // caller sets from file_storage.mime_type
	}, nil
}

// Save writes r to a content-addressed-ish file under root.
// The extension is derived from ext (e.g. ".flac"). Returns a relative path.
func (l *Local) Save(ctx context.Context, r io.Reader, relPath string) (SaveResult, error) {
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

	// Wrap the reader to hash while copying.
	h := sha256.New()
	mw := io.MultiWriter(f, h)

	size, copyErr := io.Copy(mw, r)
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

	return SaveResult{
		RelPath:  relPath,
		Size:     size,
		Checksum: hex.EncodeToString(h.Sum(nil)),
	}, nil
}

// Delete removes a file. Used if the DB insert fails after save.
func (l *Local) Delete(relPath string) error {
	full, err := l.resolve(relPath)
	if err != nil {
		return err
	}
	return os.Remove(full)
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
