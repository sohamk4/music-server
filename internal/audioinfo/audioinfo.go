package audioinfo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	once        sync.Once
	ffprobePath string
	initErr     error
)

// Init resolves the ffprobe binary once. Call from main for fail-fast.
// Safe to call multiple times; later calls are no-ops.
func Init() error {
	once.Do(func() {
		p, err := exec.LookPath("ffprobe")
		if err != nil {
			initErr = fmt.Errorf("ffprobe not found on PATH: %w", err)
			return
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			initErr = fmt.Errorf("ffprobe abs path: %w", err)
			return
		}
		ffprobePath = abs
	})
	return initErr
}

// Path returns the resolved ffprobe path (resolving lazily if needed).
func Path() string {
	_ = Init()
	return ffprobePath
}

// Duration returns the duration of the audio file at absPath by reading its
// container header via ffprobe. absPath MUST be absolute (defense against
// argument injection); callers with a storage key should resolve it first.
func Duration(ctx context.Context, absPath string) (time.Duration, error) {
	if !filepath.IsAbs(absPath) {
		return 0, errors.New("audioinfo: path must be absolute")
	}
	if err := Init(); err != nil {
		return 0, err
	}

	cmd := exec.CommandContext(ctx, ffprobePath,
		"-v", "error",
		"-protocol_whitelist", "file",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		"--", absPath,
	)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return 0, fmt.Errorf("ffprobe: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	secs, err := strconv.ParseFloat(strings.TrimSpace(out.String()), 64)
	if err != nil {
		return 0, fmt.Errorf("ffprobe parse %q: %w", out.String(), err)
	}
	if secs <= 0 || math.IsNaN(secs) || math.IsInf(secs, 0) {
		return 0, fmt.Errorf("ffprobe: invalid duration %q", out.String())
	}
	return time.Duration(secs * float64(time.Second)), nil
}
