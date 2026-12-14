package worker

import (
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func isPermanentRPC(err error) bool {
	switch status.Code(err) {
	case codes.NotFound,
		codes.InvalidArgument,
		codes.PermissionDenied,
		codes.Unauthenticated,
		codes.FailedPrecondition:
		return true
	default:
		return false
	}
}

func spoolToTempFile(rc io.ReadCloser, pattern string) (multipart.File, int64, string, error) {
	defer rc.Close()

	f, err := os.CreateTemp("", pattern) // e.g. "download-*.mp3"
	if err != nil {
		return nil, 0, "", err
	}
	tmpPath := f.Name()

	n, err := io.Copy(f, rc)
	if err != nil {
		f.Close()
		os.Remove(tmpPath)
		return nil, 0, "", err
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return nil, 0, "", err
	}

	return f, n, tmpPath, nil
}

func buildAudioPath(videoID, title string) string {
	clean := sanitize(title)
	if clean == "" {
		clean = "song"
	}
	if len(clean) > 120 {
		clean = clean[:120]
	}
	return filepath.Join("audio", "youtube", videoID, clean+".mp3")
}

func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '/' || r == '\\' || r == '"' || r == ':' || r == '*' || r == '?' || r == '<' || r == '>' || r == '|':
			return '_'
		case r < 0x20:
			return -1
		}
		return r
	}, strings.TrimSpace(s))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
