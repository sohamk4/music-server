package worker

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/sohamk4/music-server/internal/song/dto"
)

var coverHTTPClient = &http.Client{
	Timeout: coverFetchTimeout,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return fmt.Errorf("too many redirects")
		}
		return nil
	},
}

// fetchCover downloads a thumbnail into memory and returns a dto.File + extension.
func fetchCover(ctx context.Context, url string) (dto.File, string, error) {
	if strings.TrimSpace(url) == "" {
		return nil, "", nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", fmt.Errorf("build cover request: %w", err)
	}
	req.Header.Set("User-Agent", "music-server/1.0")

	resp, err := coverHTTPClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("fetch cover: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("cover http %d", resp.StatusCode)
	}

	// Read with a hard cap so a malicious/misconfigured URL can't blow memory
	limited := io.LimitReader(resp.Body, maxCoverBytes+1)
	var buf bytes.Buffer
	n, err := io.Copy(&buf, limited)
	if err != nil {
		return nil, "", fmt.Errorf("read cover: %w", err)
	}
	if n > maxCoverBytes {
		return nil, "", fmt.Errorf("cover exceeds %d bytes", maxCoverBytes)
	}
	if n == 0 {
		return nil, "", fmt.Errorf("cover is empty")
	}

	ext := extFromContentType(resp.Header.Get("Content-Type"), buf.Bytes())
	if ext == "" {
		return nil, "", fmt.Errorf("unsupported cover content type %q", resp.Header.Get("Content-Type"))
	}

	return newMemFile(buf.Bytes()), ext, nil
}

func extFromContentType(ct string, data []byte) string {
	ct = strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	switch ct {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	}
	return extFromMagic(data)
}

func extFromMagic(b []byte) string {
	if len(b) < 12 {
		return ""
	}
	switch {
	case b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return ".jpg"
	case b[0] == 0x89 && b[1] == 'P' && b[2] == 'N' && b[3] == 'G':
		return ".png"
	case string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return ".webp"
	case string(b[0:6]) == "GIF87a" || string(b[0:6]) == "GIF89a":
		return ".gif"
	}
	return ""
}
